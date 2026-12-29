package lobby

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"gatepath/internal/account"
	"gatepath/internal/proto"
	"gatepath/internal/rating"
)

// Accounts are reached over plain requests rather than the lobby's
// WebSocket, from a form in the page itself: a password never passes
// through the game, and password managers know what to do.

// buckets lets each key do something so often: burst times at once, then
// one more every so often.
type buckets struct {
	burst float64
	every time.Duration

	mu  sync.Mutex
	all map[string]bucket
}

type bucket struct {
	left float64
	at   time.Time
}

func (b *buckets) look(key string, now time.Time) float64 {
	x, ok := b.all[key]
	if !ok {
		return b.burst
	}
	return min(b.burst, x.left+now.Sub(x.at).Seconds()/b.every.Seconds())
}

// some reports whether a key has any left.
func (b *buckets) some(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.look(key, time.Now()) >= 1
}

// take uses one up, and reports whether there was one.
func (b *buckets) take(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	left := b.look(key, now)
	if left < 1 {
		return false
	}
	if b.all == nil {
		b.all = map[string]bucket{}
	}
	if len(b.all) > 10000 { // forget those that are full again
		for k := range b.all {
			if b.look(k, now) >= b.burst {
				delete(b.all, k)
			}
		}
	}
	b.all[key] = bucket{left - 1, now}
	return true
}

type limits struct {
	tries buckets // sign-ins and recoveries from an address
	wrong buckets // wrong passwords and codes for a name, wherever from
	made  buckets // new accounts from an address

	friends buckets // requests and answers of a player's; also stops trying names
	invites buckets // to a player's party
}

func newLimits() limits {
	return limits{
		tries: buckets{burst: 20, every: 15 * time.Second},
		wrong: buckets{burst: 10, every: time.Minute},
		made:  buckets{burst: 5, every: 10 * time.Minute},

		friends: buckets{burst: 60, every: 20 * time.Second},
		invites: buckets{burst: 10, every: 10 * time.Second},
	}
}

// from is the address a request came from. An IPv6 user has a whole /64.
func (l *Lobby) from(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if l.cfg.Proxy {
		// The last entry is what our own proxy saw; those before it are the
		// client's word.
		f := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if x := strings.TrimSpace(f[len(f)-1]); net.ParseIP(x) != nil {
			host = x
		}
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return host
}

func (l *Lobby) serveAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	answer := func(code int, a proto.AccountAnswer) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(a)
	}
	refuse := func(code int, why string) { answer(code, proto.AccountAnswer{Error: why}) }

	// Asking for JSON keeps other sites' forms out.
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		refuse(http.StatusUnsupportedMediaType, "Send JSON.")
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	var q proto.AccountRequest
	if err != nil || json.Unmarshal(b, &q) != nil || len(q.Session) < 16 || len(q.Session) > 64 {
		refuse(http.StatusBadRequest, "That request made no sense.")
		return
	}
	what, from, name := r.PathValue("what"), l.from(r), strings.ToLower(q.Name)
	const slow = "Too many tries. Wait a few minutes."
	if what == "login" || what == "reset" {
		if !l.limits.wrong.some(name) || !l.limits.tries.take(from) {
			refuse(http.StatusTooManyRequests, slow)
			return
		}
	}

	l.mu.Lock()
	key := l.keyOf(q.Session)
	busy := l.byKey[key] != nil || l.picking[key] != nil
	l.mu.Unlock()
	if busy {
		refuse(http.StatusConflict, "Finish or leave your match first.")
		return
	}

	ac, code := l.cfg.Accounts, ""
	guest := rating.Key(q.Session)
	switch what {
	case "register":
		if _, _, ok := ac.Who(q.Session); ok {
			refuse(http.StatusConflict, "Sign out first.")
			return
		}
		if !l.limits.made.some(from) {
			refuse(http.StatusTooManyRequests, slow)
			return
		}
		var id string
		if id, code, err = ac.Register(r.Context(), q.Session, q.Name, q.Password); err == nil {
			l.limits.made.take(from)
			l.inherit(guest, id)
		}
	case "login":
		err = ac.Login(r.Context(), q.Session, q.Name, q.Password)
	case "reset":
		code, err = ac.Reset(r.Context(), q.Session, q.Name, q.Code, q.Password)
	case "logout":
		err = ac.Logout(q.Session)
	default:
		http.NotFound(w, r)
		return
	}
	var said account.Error
	switch {
	case errors.As(err, &said):
		if said.Wrong() {
			l.limits.wrong.take(name)
		}
		refuse(http.StatusUnprocessableEntity, string(said))
		return
	case err != nil:
		l.cfg.Log("accounts: " + err.Error())
		refuse(http.StatusInternalServerError, "The server couldn't save that. Try again later.")
		return
	}
	l.changed(q.Session)
	_, now, _ := ac.Who(q.Session)
	answer(http.StatusOK, proto.AccountAnswer{Name: now, Recovery: code})
}

// inherit gives a new account the rating its player had as a guest, and the
// results still to come from matches they were in.
func (l *Lobby) inherit(guest, id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg.Book.Move(guest, id)
	for _, m := range l.matches {
		for i := range m.rated {
			if m.rated[i].key == guest {
				m.rated[i].key = id
			}
		}
	}
	if d := l.picking[guest]; d != nil {
		d.member(guest).key = id
		delete(l.picking, guest)
		l.picking[id] = d
	}
	if err := l.cfg.Book.Save(); err != nil {
		l.cfg.Log("ratings not saved: " + err.Error())
	}
}

// keyOf is what a session's player goes by for ratings and matches: their
// account, or for a guest the browser.
func (l *Lobby) keyOf(session string) string {
	if id, _, ok := l.cfg.Accounts.Who(session); ok {
		return id
	}
	return rating.Key(session)
}

// identify settles who a player is and what they are called. l.mu is held.
func (l *Lobby) identify(p *player) {
	was := p.key
	l.whoIs(p)
	if p.key != was {
		l.gone(p, was)
		if l.here[p.key] = append(l.here[p.key], p); len(l.here[p.key]) == 1 && p.account {
			l.tellFriends(p.key)
			if pt := l.parties[p.key]; pt != nil {
				l.updateParty(pt)
			}
		}
	}
}

// gone takes a connection off those of a player.
func (l *Lobby) gone(p *player, key string) {
	i := slices.Index(l.here[key], p)
	if i < 0 {
		return
	}
	if l.here[key] = slices.Delete(l.here[key], i, i+1); len(l.here[key]) == 0 {
		delete(l.here, key)
		l.tellFriends(key)
	}
}

func (l *Lobby) whoIs(p *player) {
	id, name, ok := l.cfg.Accounts.Who(p.session)
	if ok {
		p.key, p.name, p.account = id, name, true
		return
	}
	p.key, p.name, p.account = rating.Key(p.session), p.called, false
	if l.cfg.Accounts.Taken(p.name) {
		p.name += " (guest)" // nobody passes for somebody else
	}
}

// changed looks a session's players up again after it signed in or out.
// They leave the queue, which knew them as somebody else.
func (l *Lobby) changed(session string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for p := range l.players {
		// Those signed out elsewhere, by a recovery, find out here too.
		if key := l.keyOf(p.session); p.session == session || key != p.key {
			if slices.Contains(l.queue, p) {
				l.leave(p)
			}
			was := p.key
			l.identify(p)
			if p.key != was && len(l.here[was]) == 0 {
				l.quit(was, "") // signed out for good, not just away
			}
			if p.room != nil {
				l.updateRoom(p.room)
			} else {
				l.update(p)
			}
		}
	}
}
