package lobby

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gatepath/internal/match"
	"gatepath/internal/proto"
	"gatepath/internal/rating"
)

func post(t *testing.T, base, what string, q proto.AccountRequest) (int, proto.AccountAnswer) {
	t.Helper()
	b, _ := json.Marshal(q)
	r, err := http.Post("http"+strings.TrimPrefix(base, "ws")+"/account/"+what, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var a proto.AccountAnswer
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	return r.StatusCode, a
}

// A guest makes an account and finds it again on another device, rating and
// running match included.
func TestAccountFollowsPlayer(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: 200 * time.Millisecond})
	const phone, desk = "phone-" + sess, "desk--" + sess
	l.cfg.Book.Record([]rating.Seat{{Key: rating.Key(phone)}, {Key: "someone", Team: 1}}, 0, 1)
	won := int(l.cfg.Book.Get(rating.Key(phone)).Rating)

	a := connect(t, base, phone)
	a.until("a rating", func(s Status) bool { return s.Rating == won && s.Account == "" })
	code, ans := post(t, base, "register", proto.AccountRequest{Session: phone, Name: "Kay", Password: "correct horse"})
	if code != 200 || ans.Name != "Kay" || len(ans.Recovery) != 23 {
		t.Fatalf("register: %d %+v", code, ans)
	}
	a.until("the account with the guest's rating", func(s Status) bool { return s.Account == "Kay" && s.Rating == won })
	if g := l.cfg.Book.Get(rating.Key(phone)); g.Games != 0 {
		t.Error("the guest's rating was copied, not moved")
	}

	b := connect(t, base, desk)
	b.until("a guest", func(s Status) bool { return s.State == "idle" && s.Rating == 1000 })
	if code, ans := post(t, base, "login", proto.AccountRequest{Session: desk, Name: "kay", Password: "wrong"}); code != 422 || ans.Error == "" {
		t.Errorf("a wrong password: %d %+v", code, ans)
	}
	if code, ans := post(t, base, "login", proto.AccountRequest{Session: desk, Name: "kay", Password: "correct horse"}); code != 200 {
		t.Fatalf("login: %d %+v", code, ans)
	}
	b.until("the account", func(s Status) bool { return s.Account == "Kay" && s.Rating == won })

	// One player, however many devices: never against themselves.
	a.ask(Request{Type: "queue"})
	a.until("the queue", func(s Status) bool { return s.State == "queue" })
	b.ask(Request{Type: "queue"})
	a.until("picking on both devices", picking)
	if code, _ := post(t, base, "logout", proto.AccountRequest{Session: phone}); code != 409 {
		t.Errorf("signed out while picking: %d", code)
	}
	b.ready("wick")
	b.until("a match", inMatch)
	a.ask(Request{Type: "hello", Version: proto.Version})
	if a.until("the same match", inMatch).Ticket.Match != b.last.Ticket.Match {
		t.Error("two devices of one player in different matches")
	}
	if !a.last.Ticket.Elsewhere || b.last.Ticket.Elsewhere {
		t.Error("the idle device would push the playing one out")
	}
	a.ask(Request{Type: "here"})
	a.until("the match here", func(s Status) bool { return inMatch(s) && !s.Ticket.Elsewhere })
	if code, _ := post(t, base, "logout", proto.AccountRequest{Session: phone}); code != 409 {
		t.Errorf("signed out in the middle of a match: %d", code)
	}
	b.ask(Request{Type: "leave"})
	b.until("leaving", func(s Status) bool { return s.State == "idle" })
	if code, _ := post(t, base, "logout", proto.AccountRequest{Session: desk}); code != 200 {
		t.Errorf("logout: %d", code)
	}
	b.until("a guest again", func(s Status) bool { return s.Account == "" && s.Rating == 1000 })
}

// Making an account must not shake off a match that is still to be lost.
func TestNoDodgingByAccount(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	s := "dodge-" + sess
	m := &running{rated: []rated{{rating.Key(s), 0}, {"other", 3}}}
	l.mu.Lock()
	l.matches["x"] = m
	l.mu.Unlock()
	if code, a := post(t, base, "register", proto.AccountRequest{Session: s, Name: "Dodger", Password: "correct horse"}); code != 200 {
		t.Fatalf("%d %+v", code, a)
	}
	l.rate(m, match.Result{Winner: 1, Seats: make([]proto.Score, 6)})
	id, _, _ := l.cfg.Accounts.Who(s)
	if p := l.cfg.Book.Get(id); p.Games != 1 || p.Last >= 0 {
		t.Errorf("after losing: %+v", p)
	}
	l.mu.Lock()
	delete(l.matches, "x")
	l.mu.Unlock()
}

func TestGuestsCantPassForPlayers(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	post(t, base, "register", proto.AccountRequest{Session: "kay---" + sess, Name: "Kay", Password: "correct horse"})
	u := connect(t, base, "guest-"+sess)
	u.ask(Request{Type: "hello", Name: "KAY", Version: proto.Version})
	u.ask(Request{Type: "create"})
	if n := u.until("a room", func(s Status) bool { return s.Room != nil }).Room.Members[0].Name; n != "KAY (guest)" {
		t.Errorf("a guest goes by %q", n)
	}
}

func TestAccountLimits(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	l.limits.wrong.burst, l.limits.made.burst = 2, 1
	q := proto.AccountRequest{Session: "aaaaaa" + sess, Name: "Kay", Password: "correct horse"}
	post(t, base, "register", q)
	other := proto.AccountRequest{Session: "bbbbbb" + sess, Name: "Kim", Password: "correct horse"}
	if code, _ := post(t, base, "register", other); code != 429 {
		t.Errorf("one account too many: %d", code)
	}
	bad := proto.AccountRequest{Session: "cccccc" + sess, Name: "Kay", Password: "guess"}
	for i, want := range []int{422, 422, 429} {
		if code, _ := post(t, base, "login", bad); code != want {
			t.Errorf("guess %d: %d, not %d", i, code, want)
		}
	}
	// Other sites' forms can't send this.
	r, err := http.Post("http"+strings.TrimPrefix(base, "ws")+"/account/logout", "text/plain", strings.NewReader("{}"))
	if err != nil || r.StatusCode != 415 {
		t.Errorf("a form's request: %v %v", r.StatusCode, err)
	}
}

func TestFrom(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "[2001:db8:1:2:3:4:5:6]:99"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")
	l := &Lobby{}
	if a := l.from(r); a != "2001:db8:1:2::" {
		t.Error(a)
	}
	l.cfg.Proxy = true
	if a := l.from(r); a != "1.2.3.4" {
		t.Error(a)
	}
}
