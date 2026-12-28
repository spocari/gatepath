// Package lobby brings players together: it keeps the matchmaking queue and
// the rooms for custom games, has matches started, and passes players on to
// them.
package lobby

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"gatepath/internal/account"
	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/match"
	"gatepath/internal/proto"
	"gatepath/internal/rating"
	"gatepath/internal/transport"
	"gatepath/maps"
)

// Config sets a lobby up. What is left at zero gets defaults.
type Config struct {
	Set  *data.Set
	Host host.Host // runs matchmade games, and rooms nobody else hosts
	// PublicName is the host name players reach match servers by over UDP.
	// Empty uses the name they reached the lobby by.
	PublicName string
	// RolesFor is how long the queue holds out for one tank, one support and
	// one damage on each team; BotsAfter is when it stops waiting for people
	// and fills up with bots. Zero takes the Ladder's.
	RolesFor   time.Duration
	BotsAfter  time.Duration
	Ladder     *rating.Ladder
	Book       *rating.Book   // everyone's ratings; nil keeps them in memory
	Accounts   *account.Store // nil keeps them in memory
	Proxy      bool           // the lobby is behind a proxy: X-Forwarded-For says who asks
	MaxMatches int            // running at once on Host
	NoRemote   bool           // don't let players host rooms on their own machines
	Log        func(string)
}

// Lobby is a running lobby.
type Lobby struct {
	cfg  Config
	ctx  context.Context
	stop context.CancelFunc

	mu      sync.Mutex
	players map[*player]bool
	queue   []*player // longest waiting first
	rooms   map[string]*room
	matches map[string]*running
	byKey   map[string]*ticket // matches people are in, by player.key
	remotes map[*host.Remote]bool

	limits limits
}

type player struct {
	conn    transport.Conn
	session string // the browser's secret
	key     string // who they are, to ratings and matches; see keyOf
	called  string // the name they gave
	name    string // the name others see
	account bool   // signed in
	hero    string
	via     string // host name of the lobby as the player knows it
	since   time.Time
	anyone  bool // doesn't mind who they meet in the queue
	room    *room
	team    int
	err     string // to tell it once
}

type room struct {
	code    string
	remote  *host.Remote // nil: Config.Host runs it
	members []*player    // the first is the leader
	busy    bool
}

type running struct {
	id     string
	run    host.Running
	custom bool
	began  time.Time
	rated  []rated // whose ratings its result moves
}

type rated struct {
	key  string
	seat int
}

type ticket struct {
	Ticket
	holder *player // the connection that plays it
	run    *running
	name   string
	hero   string
}

// New makes a lobby and starts its clock.
func New(cfg Config) *Lobby {
	if cfg.Ladder == nil {
		var err error
		if cfg.Ladder, err = rating.Load(); err != nil {
			panic(err) // it is built in, and a test reads it
		}
	}
	if cfg.Book == nil {
		cfg.Book, _ = rating.Open(cfg.Ladder, "")
	}
	if cfg.Accounts == nil {
		cfg.Accounts, _ = account.Open("")
	}
	if cfg.RolesFor == 0 {
		cfg.RolesFor = time.Duration(cfg.Ladder.RolesFor * float64(time.Second))
	}
	if cfg.BotsAfter == 0 {
		cfg.BotsAfter = time.Duration(cfg.Ladder.BotsAfter * float64(time.Second))
	}
	if cfg.MaxMatches == 0 {
		cfg.MaxMatches = 50
	}
	if cfg.Log == nil {
		cfg.Log = func(string) {}
	}
	l := &Lobby{cfg: cfg, players: map[*player]bool{}, rooms: map[string]*room{}, matches: map[string]*running{},
		byKey: map[string]*ticket{}, remotes: map[*host.Remote]bool{}, limits: newLimits()}
	l.ctx, l.stop = context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				l.mu.Lock()
				l.matchUp()
				l.mu.Unlock()
			case <-l.ctx.Done():
				return
			}
		}
	}()
	return l
}

// Close ends the lobby and the matches on its own servers.
func (l *Lobby) Close() {
	l.stop()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, m := range l.matches {
		m.run.Stop()
	}
}

// Routes adds the lobby's addresses to a server.
func (l *Lobby) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /lobby", l.serveClient)
	mux.HandleFunc("POST /account/{what}", l.serveAccount)
	mux.HandleFunc("GET /m/{id}", l.serveMatch)
	mux.HandleFunc("GET /status", l.serveStatus)
	mux.HandleFunc("GET /host", l.serveHost)
	mux.HandleFunc("GET /host/relay", l.serveRelay)
}

func (l *Lobby) serveStatus(w http.ResponseWriter, _ *http.Request) {
	l.mu.Lock()
	s := map[string]int{"online": len(l.players), "queued": len(l.queue), "matches": len(l.matches), "rooms": len(l.rooms), "hosts": len(l.remotes)}
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

func (l *Lobby) serveClient(w http.ResponseWriter, r *http.Request) {
	c, err := transport.AcceptWS(w, r, false)
	if err != nil {
		return
	}
	via, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		via = r.Host
	}
	p := &player{conn: c, via: strings.Trim(via, "[]"), hero: l.cfg.Set.Heroes[0].ID, name: "Player"}
	first := true
	defer func() {
		l.mu.Lock()
		l.leave(p)
		delete(l.players, p)
		l.mu.Unlock()
		c.Close("")
	}()
	tokens, last := 20.0, time.Now()
	for {
		b, err := c.Recv(l.ctx)
		if err != nil {
			return
		}
		now := time.Now()
		tokens = min(20, tokens+now.Sub(last).Seconds()*5) - 1
		last = now
		var q Request
		if tokens < 0 || len(b) > 2048 || json.Unmarshal(b, &q) != nil {
			c.Close("too much, or not understood")
			return
		}
		if first {
			if q.Type != "hello" || q.Version != proto.Version {
				l.tell(p, Status{State: "idle", Error: "This page is out of date. Reload it."})
				c.Close("out of date")
				return
			}
			first = false
			l.mu.Lock()
			l.players[p] = true
			l.mu.Unlock()
		}
		l.mu.Lock()
		l.request(p, q)
		l.update(p)
		l.mu.Unlock()
	}
}

func (l *Lobby) tell(p *player, s Status) {
	b, _ := json.Marshal(s)
	_ = p.conn.Send(b)
}

// request does what a client asks. l.mu is held.
func (l *Lobby) request(p *player, q Request) {
	if q.Hero != "" && l.cfg.Set.Hero(q.Hero) >= 0 {
		p.hero = q.Hero
	}
	switch q.Type {
	case "hello":
		p.called = match.CleanName(q.Name)
		if p.session == "" { // for good: ratings go by it
			p.session = host.Ticket()
			if len(q.Session) >= 16 && len(q.Session) <= 64 {
				p.session = q.Session
			}
		}
		l.identify(p)
		if p.room != nil {
			l.updateRoom(p.room)
		}
	case "queue":
		p.anyone = q.Anyone
		if l.byKey[p.key] != nil {
			return // still in a match
		}
		if !slices.Contains(l.queue, p) {
			l.leave(p)
			// The same player in another tab or browser gives way, or they could meet
			// themselves.
			for _, o := range slices.Clone(l.queue) {
				if o.key == p.key {
					l.leave(o)
					o.err = "You are looking for a match in another window."
					l.update(o)
				}
			}
			p.since = time.Now()
			l.queue = append(l.queue, p) // the clock sees to the rest
		}
	case "bots":
		l.leave(p)
		l.launch([]*player{p}, []int{0}, l.cfg.Host, false, false, "")
	case "create":
		l.leave(p)
		if len(l.rooms) >= 1000 {
			p.err = "Too many rooms are open. Try again later."
			return
		}
		r := &room{code: l.code()}
		l.rooms[r.code] = r
		l.enter(p, r)
	case "join":
		r := l.rooms[strings.ToUpper(strings.TrimSpace(q.Code))]
		switch {
		case r == nil:
			p.err = "No room has that code."
		case len(r.members) >= 2*l.cfg.Set.Rules.TeamSize:
			p.err = "That room is full."
		default:
			l.leave(p)
			l.enter(p, r)
		}
	case "hero":
		if p.room != nil {
			l.updateRoom(p.room)
		}
	case "team":
		if r := p.room; r != nil && (q.Team == 0 || q.Team == 1) && r.count(q.Team) < l.cfg.Set.Rules.TeamSize {
			p.team = q.Team
			l.updateRoom(r)
		}
	case "start":
		r := p.room
		if r == nil || r.members[0] != p || r.busy {
			return
		}
		var teams []int
		for _, m := range r.members {
			teams = append(teams, m.team)
		}
		var h host.Host = l.cfg.Host
		if r.remote != nil {
			h = r.remote
		}
		l.launch(slices.Clone(r.members), teams, h, true, false, r.code)
	case "here":
		if t := l.byKey[p.key]; t != nil {
			t.holder = p
		}
	case "leave":
		l.leave(p)
		delete(l.byKey, p.key)
	}
}

func (r *room) count(team int) (n int) {
	for _, m := range r.members {
		if m.team == team {
			n++
		}
	}
	return n
}

// enter puts a player in a room, on the smaller team.
func (l *Lobby) enter(p *player, r *room) {
	p.team = 0
	if r.count(1) < r.count(0) {
		p.team = 1
	}
	p.room = r
	r.members = append(r.members, p)
	l.updateRoom(r)
}

// leave takes a player out of the queue or room it is in.
func (l *Lobby) leave(p *player) {
	if i := slices.Index(l.queue, p); i >= 0 {
		l.queue = slices.Delete(l.queue, i, i+1)
	}
	r := p.room
	if r == nil {
		return
	}
	p.room = nil
	r.members = slices.DeleteFunc(r.members, func(m *player) bool { return m == p })
	if len(r.members) == 0 && r.remote == nil {
		delete(l.rooms, r.code)
	}
	l.updateRoom(r)
}

// code makes a room code that is easy to read out: no letters that look or
// sound like another.
func (l *Lobby) code() string {
	const letters = "ACDEFHJKMNPRTWXY"
	for {
		b := make([]byte, 5)
		for i := range b {
			b[i] = letters[rand.IntN(len(letters))]
		}
		if l.rooms[string(b)] == nil {
			return string(b)
		}
	}
}

func (l *Lobby) updateRoom(r *room) {
	for _, m := range r.members {
		l.update(m)
	}
}

// update tells a client where it stands.
func (l *Lobby) update(p *player) {
	s := Status{State: "idle", Online: len(l.players), Error: p.err}
	p.err = ""
	if p.key != "" {
		if p.account {
			s.Account = p.name
		}
		x := l.rating(p)
		s.Rating, s.Rank = int(math.Round(x.Rating)), l.cfg.Ladder.Rank(x.Rating)
		s.Games, s.Change = x.Games, int(math.Round(x.Last))
	}
	if r := p.room; r != nil {
		s.State = "room"
		s.Room = &Room{Code: r.code}
		if r.remote != nil {
			s.Room.Host = r.remote.Name
		}
		for i, m := range r.members {
			s.Room.Members = append(s.Room.Members, Member{Name: m.name, Team: m.team, Hero: m.hero, Leader: i == 0, You: m == p})
		}
	}
	if slices.Contains(l.queue, p) {
		waited := time.Since(p.since)
		s.State, s.Queued, s.Waited = "queue", len(l.queue), int(waited.Seconds())
		s.BotsIn = int(math.Ceil(max(0, (l.cfg.BotsAfter - waited).Seconds())))
		if !p.anyone {
			s.Reach = int(l.reach(p))
		}
	}
	if t := l.byKey[p.key]; t != nil {
		if !l.players[t.holder] {
			t.holder = p
		}
		tk := t.Ticket
		tk.Elsewhere = t.holder != p
		s.State, s.Ticket = "match", &tk
	}
	l.tell(p, s)
}

// matchUp starts matches from the queue. l.mu is held.
func (l *Lobby) matchUp() {
	for len(l.queue) > 0 {
		ps, teams := l.pick()
		if ps == nil {
			break
		}
		for _, p := range ps {
			i := slices.Index(l.queue, p)
			l.queue = slices.Delete(l.queue, i, i+1)
		}
		l.launch(ps, teams, l.cfg.Host, false, true, "")
	}
	for _, p := range l.queue {
		l.update(p)
	}
}

// Seats lays a match's seats out: team 0's then team 1's, bots where nobody
// sits, with the roles their team lacks.
func Seats(set *data.Set, people []match.SeatConfig) []match.SeatConfig {
	var out []match.SeatConfig
	names := []string{"Alder", "Briar", "Clove", "Dune", "Elm", "Fern"}
	for team := range 2 {
		has := map[string]bool{}
		n := 0
		for _, p := range people {
			if p.Team == team {
				out = append(out, p)
				has[set.Heroes[set.Hero(p.Hero)].Role] = true
				n++
			}
		}
		for ; n < set.Rules.TeamSize; n++ {
			h := set.Heroes[n%len(set.Heroes)]
			for _, x := range set.Heroes {
				if !has[x.Role] {
					h = x
					break
				}
			}
			has[h.Role] = true
			out = append(out, match.SeatConfig{Team: team, Hero: h.ID, Name: names[len(out)%len(names)]})
		}
	}
	return out
}

// launch starts a match for some players and passes them on once it runs.
// counts says whether its result moves their ratings.
// l.mu is held; the starting itself goes on without it.
func (l *Lobby) launch(ps []*player, teams []int, h host.Host, custom, counts bool, code string) {
	refuse := func(why string) {
		for _, p := range ps {
			p.err = why
			l.update(p)
		}
	}
	if h == l.cfg.Host && len(l.matches) >= l.cfg.MaxMatches {
		refuse("The servers are full. Try again in a few minutes.")
		return
	}
	cfg := match.Config{ID: host.Ticket(), Map: maps.Default, Seed: rand.Uint64()}
	var people []match.SeatConfig
	tokens := make([]string, len(ps))
	for i, p := range ps {
		tokens[i] = host.Ticket()
		people = append(people, match.SeatConfig{Team: teams[i], Hero: p.hero, Name: p.name, Token: tokens[i]})
	}
	cfg.Seats = Seats(l.cfg.Set, people)
	if r := l.rooms[code]; r != nil {
		r.busy = true
	}
	go func() {
		run, err := h.Start(l.ctx, cfg)
		l.mu.Lock()
		defer l.mu.Unlock()
		if r := l.rooms[code]; r != nil {
			r.busy = false
		}
		if err != nil {
			l.cfg.Log("match not started: " + err.Error())
			refuse("The match didn't start: " + err.Error())
			return
		}
		m := &running{id: cfg.ID, run: run, custom: custom, began: time.Now()}
		if counts {
			for i, p := range ps {
				seat := slices.IndexFunc(cfg.Seats, func(s match.SeatConfig) bool { return s.Token == tokens[i] })
				m.rated = append(m.rated, rated{p.key, seat})
			}
		}
		l.matches[m.id] = m
		l.cfg.Log(fmt.Sprintf("match %.8s: %d people, custom %v", m.id, len(ps), custom))
		for i, p := range ps {
			name := l.cfg.PublicName
			if name == "" {
				name = p.via
			}
			o := run.Direct(name)
			o.WebSocket = "/m/" + m.id
			t := &ticket{Ticket: Ticket{Match: m.id, Token: tokens[i], Offer: o, Custom: custom}, holder: p, run: m}
			l.byKey[p.key] = t
			l.update(p)
		}
		go l.watch(m)
	}()
}

// watch waits for a match to end and clears up after it.
func (l *Lobby) watch(m *running) {
	res := <-m.run.Done()
	l.cfg.Log(fmt.Sprintf("match %.8s: over after %.0f s, winner %d, custom %v", m.id, res.Seconds, res.Winner, m.custom))
	l.rate(m, res)
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.matches, m.id)
	for k, t := range l.byKey {
		if t.run == m {
			delete(l.byKey, k)
		}
	}
	for p := range l.players {
		if p.room == nil || m.custom {
			l.update(p)
		}
	}
}

// rate moves the ratings of the people in a match that is over.
func (l *Lobby) rate(m *running, res match.Result) {
	var seats []rating.Seat
	size := l.cfg.Set.Rules.TeamSize
	l.mu.Lock() // a guest among them may be making an account; see inherit
	for _, r := range m.rated {
		if r.seat < len(res.Seats) {
			seats = append(seats, rating.Seat{Key: r.key, Team: r.seat / size, Left: res.Seats[r.seat].Gone})
		}
	}
	counts := len(seats) == len(m.rated) && l.cfg.Book.Record(seats, res.Winner, size)
	l.mu.Unlock()
	if counts {
		if err := l.cfg.Book.Save(); err != nil {
			l.cfg.Log("ratings not saved: " + err.Error())
		}
	}
}

// serveMatch joins a client to its match over a WebSocket, for clients that
// can't reach the match any other way.
func (l *Lobby) serveMatch(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	m := l.matches[r.PathValue("id")]
	l.mu.Unlock()
	if m == nil {
		http.Error(w, "no such match", http.StatusNotFound)
		return
	}
	c, err := transport.AcceptWS(w, r, false)
	if err != nil {
		return
	}
	to, err := m.run.Dial(l.ctx)
	if err != nil {
		c.Close("can't reach the match")
		return
	}
	transport.Relay(l.ctx, c, to, relayLimit())
}

// relayLimit stops a relay being used to carry anything much bigger than a
// match, counting both directions.
func relayLimit() func() bool {
	const rate, burst = 200.0, 600.0
	var mu sync.Mutex
	tokens, last := burst, time.Now()
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		tokens = min(burst, tokens+now.Sub(last).Seconds()*rate) - 1
		last = now
		return tokens >= 0
	}
}

// serveHost is a player's machine offering to run a room.
func (l *Lobby) serveHost(w http.ResponseWriter, r *http.Request) {
	if l.cfg.NoRemote {
		http.Error(w, "this lobby takes no hosts", http.StatusForbidden)
		return
	}
	c, err := transport.AcceptWS(w, r, false)
	if err != nil {
		return
	}
	var rm *room
	h, err := host.AcceptRemote(l.ctx, c, func(string) string {
		l.mu.Lock()
		defer l.mu.Unlock()
		rm = &room{code: l.code()}
		l.rooms[rm.code] = rm
		return rm.code
	})
	if h == nil {
		return
	}
	l.mu.Lock()
	rm.remote = h
	l.remotes[h] = true
	l.mu.Unlock()
	l.cfg.Log("room " + rm.code + " hosted by " + h.Name)
	if err == nil {
		h.Run(l.ctx)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.remotes, h)
	delete(l.rooms, rm.code)
	for _, m := range rm.members {
		m.room, m.err = nil, "The room's host left."
		l.update(m)
	}
	rm.members = nil
}

// serveRelay is a host's connection for one player.
func (l *Lobby) serveRelay(w http.ResponseWriter, r *http.Request) {
	c, err := transport.AcceptWS(w, r, false)
	if err != nil {
		return
	}
	t := r.URL.Query().Get("ticket")
	l.mu.Lock()
	hs := make([]*host.Remote, 0, len(l.remotes))
	for h := range l.remotes {
		hs = append(hs, h)
	}
	l.mu.Unlock()
	for _, h := range hs {
		if h.Arrived(t, c) {
			return // serveMatch has it now
		}
	}
	c.Close("bad ticket")
}
