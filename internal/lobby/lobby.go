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
	"gatepath/internal/mapfile"
	"gatepath/internal/match"
	"gatepath/internal/proto"
	"gatepath/internal/rating"
	"gatepath/internal/stats"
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
	BotsAfter  time.Duration // when the queue stops waiting for people and fills up with bots; zero takes the Ladder's
	PickFor    time.Duration // how long players have to pick heroes; zero takes the rules'
	Ladder     *rating.Ladder
	Book       *rating.Book   // everyone's ratings; nil keeps them in memory
	Accounts   *account.Store // nil keeps them in memory
	Stats      *stats.Store   // how matches went; nil keeps it in memory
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
	drafts  map[*draft]bool
	picking map[string]*draft // drafts people are in, by player.key
	matches map[string]*running
	byKey   map[string]*ticket // matches people are in, by player.key
	remotes map[*host.Remote]bool
	here    map[string][]*player // connections by player.key, the latest last
	parties map[string]*party    // by each member's player.key
	invited map[string][]*invite // by the player.key of who is invited

	limits limits
	maps   []string // ids of those there are
	arams  []string // and of those among them for ARAM
	patch  *stats.Patch
}

type player struct {
	conn    transport.Conn
	session string // the browser's secret
	key     string // who they are, to ratings and matches; see keyOf
	called  string // the name they gave
	name    string // the name others see
	account bool   // signed in
	hero    string // the last they picked
	via     string // host name of the lobby as the player knows it
	since   time.Time
	anyone  bool // doesn't mind who they meet in the queue
	aram    bool // it is the queue for ARAM
	room    *room
	team    int
	err     string // to tell it once
}

type room struct {
	code    string
	remote  *host.Remote // nil: Config.Host runs it
	members []*player    // the first is the leader
	busy    bool         // picking heroes
	where   string       // the map, empty for any
}

type running struct {
	id     string
	run    host.Running
	custom bool
	mode   string // to stats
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
	if cfg.Stats == nil {
		cfg.Stats, _ = stats.Open("")
	}
	patch, err := stats.PatchOf(cfg.Set, maps.FS)
	if err != nil {
		panic(err) // they are built in, and a test reads them
	}
	if cfg.PickFor == 0 {
		cfg.PickFor = time.Duration(cfg.Set.Rules.PickTime * float64(time.Second))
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
	l := &Lobby{cfg: cfg, players: map[*player]bool{}, rooms: map[string]*room{}, drafts: map[*draft]bool{}, picking: map[string]*draft{}, matches: map[string]*running{},
		byKey: map[string]*ticket{}, remotes: map[*host.Remote]bool{}, here: map[string][]*player{}, parties: map[string]*party{}, invited: map[string][]*invite{}, limits: newLimits(), maps: mapfile.List(maps.FS), patch: patch}
	for _, id := range l.maps {
		m, _, err := mapfile.Load(maps.FS, id)
		if err != nil {
			panic(err) // as above
		}
		if m.Mode == mapfile.ARAM {
			l.arams = append(l.arams, id)
		}
	}
	l.ctx, l.stop = context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				l.mu.Lock()
				l.watchDrafts()
				l.watchParties()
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
	l.cfg.Stats.Routes(mux)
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
		l.gone(p, p.key)
		if pt := l.parties[p.key]; pt != nil {
			l.updateParty(pt) // they show as away
		}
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
				l.tell(p, Status{State: "idle", Error: "This client is out of date. Reload the page, or update the app."})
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
	if d := l.picking[p.key]; q.Hero != "" && l.cfg.Set.Hero(q.Hero) >= 0 && (d == nil || d.offers == nil) { // what chance dealt isn't what they like
		p.hero = q.Hero
	}
	if l.drafting(p, q) || l.befriend(p, q) {
		return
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
		if w := l.waiting(p); w != nil && !l.follows(p.key) {
			for _, o := range l.queue {
				if pt := l.parties[p.key]; o == w || pt != nil && pt.mate(o.key) >= 0 {
					o.anyone = q.Anyone
				}
			}
			return
		}
		if l.byKey[p.key] != nil {
			return // still in a match
		}
		ps, now := l.bring(p), time.Now()
		for _, p := range ps { // all of them first: one who goes takes the party out
			l.free(p)
		}
		for _, p := range ps {
			// The same player in another tab or browser gives way, or they could meet
			// themselves.
			for _, o := range slices.Clone(l.queue) {
				if o.key == p.key {
					l.leave(o)
					o.err = "You are looking for a match in another window."
					l.update(o)
				}
			}
			p.since, p.anyone, p.aram = now, q.Anyone, q.ARAM
			l.queue = append(l.queue, p) // the clock sees to the rest
			l.update(p)
		}
	case "bots":
		if l.byKey[p.key] != nil {
			l.leave(p)
			return
		}
		if ps := l.bring(p); ps != nil {
			for _, o := range ps {
				l.free(o)
			}
			l.gather(ps, make([]int, len(ps)), l.cfg.Host, false, nil, l.known(q.Map))
		}
	case "create":
		if len(l.rooms) >= 1000 {
			p.err = "Too many rooms are open. Try again later."
			return
		}
		ps := l.bring(p)
		if ps == nil {
			return
		}
		r := &room{code: l.code(), where: l.known(q.Map)}
		l.rooms[r.code] = r
		for _, o := range ps {
			l.free(o)
			l.enter(o, r, 0)
		}
	case "join":
		r := l.rooms[strings.ToUpper(strings.TrimSpace(q.Code))]
		switch {
		case r == nil:
			p.err = "No room has that code."
		case r.busy:
			p.err = "That room's match is about to start."
		default:
			l.join(p, r)
		}
	case "team":
		if r := p.room; r != nil && (q.Team == 0 || q.Team == 1) && r.count(q.Team) < l.cfg.Set.Rules.TeamSize {
			p.team = q.Team
			l.updateRoom(r)
		}
	case "map":
		if r := p.room; r != nil && r.members[0] == p && !r.busy {
			r.where = l.known(q.Map)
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
		l.gather(slices.Clone(r.members), teams, h, false, r, r.where)
	case "here":
		if t := l.byKey[p.key]; t != nil {
			t.holder = p
		}
	case "leave":
		if l.byKey[p.key] != nil {
			l.leave(p)
			delete(l.byKey, p.key)
			l.tellFriends(p.key)
			return
		}
		r, pt := p.room, l.parties[p.key]
		l.free(p)
		if r != nil && !r.busy && pt != nil && !l.follows(p.key) { // the rest of the party comes along
			for _, m := range slices.Clone(r.members) {
				if pt.mate(m.key) >= 0 {
					l.leave(m)
					m.err = p.name + " left the room."
					l.update(m)
				}
			}
		}
	}
}

// join puts a player in a room, and the party they lead with them: on one
// team if either has places for all of it. Others of a party can go on their
// own, to follow the rest.
func (l *Lobby) join(p *player, r *room) {
	ps := []*player{p}
	if !l.follows(p.key) {
		if ps = l.bring(p); ps == nil {
			return
		}
	}
	// Those who are there already stay where they are.
	ps = slices.DeleteFunc(ps, func(o *player) bool {
		return slices.ContainsFunc(r.members, func(m *player) bool { return m == o || l.parties[o.key] != nil && m.key == o.key })
	})
	size := l.cfg.Set.Rules.TeamSize
	if len(r.members)+len(ps) > 2*size {
		p.err = "That room is full."
		if len(ps) > 1 && len(r.members) < 2*size {
			p.err = "That room hasn't got places for your party."
		}
		return
	}
	team := r.smaller()
	if r.count(team)+len(ps) > size { // then neither has places for all
		team = -1
	}
	for _, o := range ps {
		l.free(o)
		if team < 0 {
			l.enter(o, r, r.smaller())
		} else {
			l.enter(o, r, team)
		}
	}
}

// known is a map's id if there is such a map, else empty: any will do.
func (l *Lobby) known(id string) string {
	if slices.Contains(l.maps, id) {
		return id
	}
	return ""
}

// any is a map by chance, for ARAM or for the usual game.
func (l *Lobby) any(aram bool) string {
	ids := l.arams
	if !aram {
		ids = slices.DeleteFunc(slices.Clone(l.maps), func(id string) bool { return slices.Contains(l.arams, id) })
	}
	return ids[rand.IntN(len(ids))]
}

func (r *room) count(team int) (n int) {
	for _, m := range r.members {
		if m.team == team {
			n++
		}
	}
	return n
}

// smaller is the team with fewer people on it.
func (r *room) smaller() int {
	if r.count(1) < r.count(0) {
		return 1
	}
	return 0
}

// enter puts a player in a room, on a team with a place left.
func (l *Lobby) enter(p *player, r *room, team int) {
	p.team = team
	p.room = r
	r.members = append(r.members, p)
	l.updateRoom(r)
}

// leave takes a player out of the queue, with their party, or out of the
// room it is in.
func (l *Lobby) leave(p *player) {
	if slices.Contains(l.queue, p) {
		l.stopLooking(p.key, p.name+" left. The party stopped looking for a match.")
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
			s.Friends, s.Party = l.friends(p.key), l.partyOf(p.key)
			for _, v := range l.invited[p.key] {
				s.Invites = append(s.Invites, v.byName)
			}
		}
		x := l.rating(p)
		s.Rating, s.Rank = int(math.Round(x.Rating)), l.cfg.Ladder.Rank(x.Rating)
		s.Games, s.Change = x.Games, int(math.Round(x.Last))
	}
	if r := p.room; r != nil {
		s.State = "room"
		s.Room = &Room{Code: r.code, Map: r.where}
		if r.remote != nil {
			s.Room.Host = r.remote.Name
		}
		for i, m := range r.members {
			s.Room.Members = append(s.Room.Members, Member{Name: m.name, Team: m.team, Leader: i == 0, You: m == p})
		}
	}
	if w := l.waiting(p); w != nil {
		waited := time.Since(w.since)
		s.State, s.ARAM, s.Queued, s.Waited = "queue", w.aram, l.queued(w.aram), int(waited.Seconds())
		s.BotsIn = int(math.Ceil(max(0, (l.cfg.BotsAfter - waited).Seconds())))
		if !w.anyone {
			s.Reach, s.Around = int(l.reach(w)), int(math.Round(l.strongest(w.key)))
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
	if d := l.picking[p.key]; d != nil {
		s.State, s.Pick = "pick", l.view(d, p.key)
	}
	l.tell(p, s)
}

// matchUp brings people in the queue together. l.mu is held.
func (l *Lobby) matchUp() {
	for _, aram := range []bool{false, true} {
		for {
			ps, teams := l.choose(aram)
			if ps == nil {
				break
			}
			for _, p := range ps {
				i := slices.Index(l.queue, p)
				l.queue = slices.Delete(l.queue, i, i+1)
			}
			l.gather(ps, teams, l.cfg.Host, true, nil, l.any(aram))
		}
	}
	for _, p := range slices.Clone(l.queue) {
		if l.parties[p.key] != nil {
			l.updateKey(p.key)
		} else {
			l.update(p)
		}
	}
}

// watch waits for a match to end and clears up after it.
func (l *Lobby) watch(m *running) {
	res := <-m.run.Done()
	l.cfg.Log(fmt.Sprintf("match %.8s: over after %.0f s, winner %d, custom %v", m.id, res.Seconds, res.Winner, m.custom))
	l.rate(m, res)
	l.note(m, res)
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.matches, m.id)
	for k, t := range l.byKey {
		if t.run == m {
			delete(l.byKey, k)
			l.tellFriends(k)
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

// note keeps how a match went for the balance page. Those on players' own
// machines come without: nobody could tell whether it is true.
func (l *Lobby) note(m *running, res match.Result) {
	s := res.Stats
	if s == nil {
		return
	}
	if s.Patch != l.patch.ID {
		l.cfg.Log("match not kept for the balance page: its server is of patch " + s.Patch + ", the lobby of " + l.patch.ID + ". Restart the lobby")
		return
	}
	s.Mode, s.When = m.mode, time.Now().Unix()
	if err := l.cfg.Stats.Add(l.patch, *s); err != nil {
		l.cfg.Log("match not kept for the balance page: " + err.Error())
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
	for d := range l.drafts {
		if d.room == rm && !d.begun {
			l.scatter(d)
		}
	}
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
