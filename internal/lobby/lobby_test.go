package lobby

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/match"
	"gatepath/internal/nav"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/transport"
	"gatepath/maps"
)

type user struct {
	t    *testing.T
	base string
	c    transport.Conn
	last Status
}

func serve(t *testing.T, cfg Config) (*Lobby, string) {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Set = set
	if cfg.Host == nil {
		cfg.Host = &host.Local{Set: set, Maps: maps.FS, Log: func(string) {}}
	}
	l := New(cfg)
	mux := http.NewServeMux()
	l.Routes(mux)
	s := httptest.NewServer(mux)
	t.Cleanup(func() { l.Close(); s.Close() })
	return l, "ws" + strings.TrimPrefix(s.URL, "http")
}

func connect(t *testing.T, base, session string) *user {
	t.Helper()
	c, err := transport.DialWS(context.Background(), base+"/lobby")
	if err != nil {
		t.Fatal(err)
	}
	u := &user{t: t, base: base, c: c}
	u.ask(Request{Type: "hello", Session: session, Name: "N" + session[:3], Version: proto.Version})
	return u
}

func (u *user) ask(q Request) {
	b, _ := json.Marshal(q)
	if err := u.c.Send(b); err != nil {
		u.t.Error(err)
	}
}

// until reads statuses until one passes.
func (u *user) until(what string, ok func(Status) bool) Status {
	u.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	for {
		b, err := u.c.Recv(ctx)
		if err != nil {
			u.t.Fatalf("waiting for %s: %v; last %+v", what, err, u.last)
		}
		u.last = Status{}
		if err := json.Unmarshal(b, &u.last); err != nil {
			u.t.Fatal(err)
		}
		if ok(u.last) {
			return u.last
		}
	}
}

func inMatch(s Status) bool { return s.State == "match" }
func picking(s Status) bool { return s.State == "pick" }

// ready waits to pick a hero, picks one and is ready with it.
func (u *user) ready(hero string) {
	u.t.Helper()
	u.until("picking heroes", picking)
	u.ask(Request{Type: "hero", Hero: hero})
	u.ask(Request{Type: "ready", Ready: true})
}

// play joins the match a status leads to and walks a little.
func (u *user) play() *netclient.Client {
	u.t.Helper()
	tk := u.last.Ticket
	o := tk.Offer
	o.WebSocket = u.base + o.WebSocket
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := transport.Dial(ctx, o)
	if err != nil {
		u.t.Fatal(err)
	}
	c, err := netclient.Join(ctx, conn, tk.Token)
	if err != nil {
		u.t.Fatal(err)
	}
	return c
}

func walk(t *testing.T, cs ...*netclient.Client) {
	t.Helper()
	start := make([]nav.Vec, len(cs))
	for i, c := range cs {
		start[i] = c.Me()
	}
	for range 60 {
		for _, c := range cs {
			c.Update(nav.Order{Kind: nav.Point, At: nav.Vec{X: 16, Y: 40}})
		}
		time.Sleep(time.Second / 30)
	}
	for i, c := range cs {
		if c.Err != nil {
			t.Errorf("client %d: %v", i, c.Err)
		}
		if c.Me().Dist(start[i]) < 2 {
			t.Errorf("client %d stayed at %v", i, c.Me())
		}
	}
}

const sess = "0123456789abcdef"

func TestBotsAndComingBack(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	u := connect(t, base, "abc"+sess)
	u.ask(Request{Type: "bots"})
	u.ready("wick")
	first := u.until("a match", inMatch).Ticket
	c := u.play()
	if c.Hero.ID != "wick" || len(c.Welcome.Seats) != 6 {
		t.Errorf("playing %s among %d", c.Hero.ID, len(c.Welcome.Seats))
	}
	walk(t, c)
	// The page reloads: same session, same match.
	u.c.Close("")
	u = connect(t, base, "abc"+sess)
	if again := u.until("the same match", inMatch).Ticket; again.Match != first.Match || again.Token != first.Token {
		t.Errorf("came back to %+v, not %+v", again, first)
	}
	walk(t, u.play())
	u.ask(Request{Type: "leave"})
	u.until("having left", func(s Status) bool { return s.State == "idle" })
}

func TestQueueMakesTeams(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	heroes := []string{"cinder", "cinder", "wick", "basalt", "wick", "basalt"}
	var us []*user
	for i := range heroes {
		u := connect(t, base, string(rune('a'+i))+"xx"+sess)
		u.ask(Request{Type: "queue"})
		us = append(us, u)
	}
	for i, u := range us {
		u.ready(heroes[i])
	}
	id := ""
	for _, u := range us {
		m := u.until("a match", inMatch).Ticket.Match
		if id == "" {
			id = m
		}
		if m != id {
			t.Error("six players in more than one match")
		}
	}
	c := us[0].play()
	got := map[string]int{}
	for _, s := range c.Welcome.Seats {
		if s.Bot {
			t.Error("a bot among six people")
		}
		got[c.Set.Heroes[s.Hero].ID]++
	}
	for _, h := range heroes {
		if got[h] != 2 {
			t.Errorf("heroes %v", got)
			break
		}
	}
}

func TestQueueFillsWithBots(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{BotsAfter: 200 * time.Millisecond})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	a.ask(Request{Type: "queue"})
	b.ask(Request{Type: "queue"})
	a.ready("cinder")
	b.ready("cinder")
	a.until("a match", inMatch)
	b.until("a match", inMatch)
	ca, cb := a.play(), b.play()
	if ca.Team == cb.Team {
		t.Error("both people on one team")
	}
}

func TestRoom(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	b.ask(Request{Type: "join", Code: "ZZZZZ"})
	b.until("a refusal", func(s Status) bool { return s.Error != "" })
	a.ask(Request{Type: "create"})
	code := a.until("a room", func(s Status) bool { return s.Room != nil }).Room.Code
	b.ask(Request{Type: "join", Code: strings.ToLower(code)})
	b.until("the room", func(s Status) bool { return s.Room != nil && len(s.Room.Members) == 2 })
	b.ask(Request{Type: "team", Team: 0})
	b.until("the other team", func(s Status) bool { return s.Room != nil && s.Room.Members[1].Team == 0 })
	b.ask(Request{Type: "start"}) // not the leader: nothing happens
	a.until("both there", func(s Status) bool { return s.Room != nil && len(s.Room.Members) == 2 && s.Room.Members[1].Team == 0 })
	a.ask(Request{Type: "start"})
	a.ready("wick")
	b.ready("wick")
	if !a.until("the match", inMatch).Ticket.Custom {
		t.Error("not marked as a custom game")
	}
	b.until("the match", inMatch)
	ca, cb := a.play(), b.play()
	if ca.Team != 0 || cb.Team != 0 {
		t.Errorf("teams %d and %d", ca.Team, cb.Team)
	}
	walk(t, ca, cb)
}

// A player hosts on their own machine; everyone plays through the lobby.
func TestSelfHosted(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	set := l.cfg.Set
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	codes := make(chan string, 1)
	off := make(chan error, 1)
	go func() {
		off <- host.Offer(ctx, "http"+strings.TrimPrefix(base, "ws"), "Kay", &host.Local{Set: set, Maps: maps.FS, Log: func(string) {}},
			func(c string) { codes <- c })
	}()
	var code string
	select {
	case code = <-codes:
	case err := <-off:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("no code")
	}
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	a.ask(Request{Type: "join", Code: code})
	if r := a.until("the room", func(s Status) bool { return s.Room != nil }).Room; r.Host != "Kay" {
		t.Errorf("hosted by %q", r.Host)
	}
	b.ask(Request{Type: "join", Code: code})
	a.until("both", func(s Status) bool { return s.Room != nil && len(s.Room.Members) == 2 })
	a.ask(Request{Type: "start"})
	a.ready("cinder")
	b.ready("wick")
	a.until("the match", inMatch)
	b.until("the match", inMatch)
	if o := a.last.Ticket.Offer; o.WebTransport != "" {
		t.Errorf("gave away the host's address: %+v", o)
	}
	ca, cb := a.play(), b.play()
	walk(t, ca, cb)
	// Another may not get in with a made-up ticket.
	x, err := transport.DialWS(ctx, base+"/host/relay?ticket=nope")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Recv(ctx); err == nil {
		t.Error("a bad ticket was taken")
	}
	// The host closes: players are told and the match is gone.
	cancel()
	a.until("the end", func(s Status) bool { return s.State != "match" })
}

func TestSeats(t *testing.T) {
	set, _ := data.Load()
	s := Seats(set, []match.SeatConfig{{Team: 1, Hero: "wick", Name: "W", Token: "x"}}, 7, nil)
	if len(s) != 6 {
		t.Fatal(len(s))
	}
	for team := range 2 {
		roles := map[string]bool{}
		for i, x := range s {
			if x.Team != i/3 {
				t.Errorf("seat %d is on team %d", i, x.Team)
			}
			if x.Team == team {
				roles[set.Heroes[set.Hero(x.Hero)].Role] = true
			}
		}
		if len(roles) != 3 {
			t.Errorf("team %d has roles %v", team, roles)
		}
	}
}

// Bots don't all play the same heroes.
func TestBotsVary(t *testing.T) {
	set, _ := data.Load()
	seen := map[string]bool{}
	for seed := range uint64(40) {
		team := map[string]bool{}
		for i, x := range Seats(set, []match.SeatConfig{{Team: 0, Hero: "wick", Name: "W", Token: "x"}, {Team: 0, Hero: "wick", Name: "V", Token: "y"}}, seed, nil) {
			if i < 3 && x.Token == "" && set.Heroes[set.Hero(x.Hero)].Role == "support" {
				t.Errorf("seed %d: a third support", seed)
			}
			if i >= 3 && team[x.Hero] {
				t.Errorf("seed %d: %s twice", seed, x.Hero)
			}
			if i >= 3 {
				team[x.Hero] = true
				seen[x.Hero] = true
			}
		}
	}
	if len(seen) != len(set.Heroes) {
		t.Errorf("bots only ever play %v", seen)
	}
}
