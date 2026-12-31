package lobby

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/match"
	"gatepath/internal/stats"
)

// Before every match its players meet to pick their heroes. The match starts
// when the time for that is up, or as soon as all of them are ready.

// patience is how long someone whose connection broke may be gone before the
// others stop waiting.
const patience = 8 * time.Second

type draft struct {
	members []*member
	host    host.Host
	counts  bool  // it came from the queue: its result moves ratings
	room    *room // it came from a room
	ends    time.Time
	timer   *time.Timer
	begun   bool // the match is being started
	seed    uint64
	where   string // the map
}

type member struct {
	key, name string
	team      int
	hero      string
	ready     bool
	p         *player   // the connection they were last heard on
	gone      time.Time // since when they have had none; zero if they have
	since     time.Time // when they joined the queue,
	anyone    bool      // and whom they would meet there
}

// gather brings players together to pick heroes for a match on a map, or on
// any if where is empty. l.mu is held.
func (l *Lobby) gather(ps []*player, teams []int, h host.Host, counts bool, r *room, where string) {
	own := 0
	for d := range l.drafts {
		if d.host == l.cfg.Host {
			own++
		}
	}
	if h == l.cfg.Host && len(l.matches)+own >= l.cfg.MaxMatches {
		for _, p := range ps {
			p.err = "The servers are full. Try again in a few minutes."
			l.update(p)
		}
		return
	}
	d := &draft{host: h, counts: counts, room: r, ends: time.Now().Add(l.cfg.PickFor), seed: rand.Uint64(), where: where}
	if where == "" {
		d.where = l.maps[rand.IntN(len(l.maps))]
	}
	for i, p := range ps {
		if l.picking[p.key] != nil {
			continue // the same player in two windows of one room
		}
		l.picking[p.key] = d
		d.members = append(d.members, &member{key: p.key, name: p.name, team: teams[i], hero: p.hero, p: p, since: p.since, anyone: p.anyone})
	}
	if len(d.members) == 0 {
		return
	}
	l.drafts[d] = true
	// They may be looking for a match in another window.
	l.queue = slices.DeleteFunc(l.queue, func(p *player) bool { return l.picking[p.key] == d })
	if r != nil {
		r.busy = true
	}
	d.timer = time.AfterFunc(l.cfg.PickFor, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.drafts[d] {
			l.launch(d)
		}
	})
	l.updateAll(d)
	l.tellTheirFriends(d)
}

// tellTheirFriends lets the friends of a draft's members know that these are
// playing now, or no longer.
func (l *Lobby) tellTheirFriends(d *draft) {
	for _, m := range d.members {
		l.tellFriends(m.key)
	}
}

func (d *draft) member(key string) *member {
	i := slices.IndexFunc(d.members, func(m *member) bool { return m.key == key })
	return d.members[i]
}

// drafting does what somebody picking asks, and says whether that was it.
func (l *Lobby) drafting(p *player, q Request) bool {
	d := l.picking[p.key]
	if d == nil || q.Type == "hello" {
		return false
	}
	if d.begun {
		return true
	}
	m := d.member(p.key)
	m.p = p
	switch q.Type {
	case "hero":
		if m.hero != p.hero {
			m.hero, m.ready = p.hero, false
		}
	case "ready":
		m.ready = q.Ready
		if !slices.ContainsFunc(d.members, func(m *member) bool { return !m.ready }) {
			l.launch(d)
			return true
		}
	case "leave":
		l.cancel(d, m)
		return true
	default:
		return true
	}
	l.updateAll(d)
	return true
}

// cancel calls a match off because somebody left. Those from the queue go
// back to it with the time they have already waited, except a party that has
// lost somebody; those from a room go to the room.
func (l *Lobby) cancel(d *draft, left *member) {
	l.scatter(d)
	for _, m := range d.members {
		p := l.reached(m)
		if p == nil {
			continue
		}
		if m != left {
			switch {
			case d.room != nil:
				p.err = left.name + " went back to the room."
			case !d.counts || !l.together(d, m.key, left):
				p.err = left.name + " left."
			default:
				p.err = left.name + " left. Looking for others."
				if p.room == nil && !slices.Contains(l.queue, p) {
					p.since, p.anyone = m.since, m.anyone
					l.queue = append(l.queue, p)
				}
			}
		}
	}
	slices.SortStableFunc(l.queue, func(a, b *player) int { return a.since.Compare(b.since) })
	l.updateAll(d)
	l.tellTheirFriends(d)
}

// updateAll updates everyone a draft was about.
func (l *Lobby) updateAll(d *draft) {
	for p := range l.players {
		if slices.ContainsFunc(d.members, func(m *member) bool { return m.key == p.key }) {
			l.update(p)
		}
	}
}

// scatter forgets a draft, called off or grown into a match.
func (l *Lobby) scatter(d *draft) {
	d.timer.Stop()
	delete(l.drafts, d)
	for _, m := range d.members {
		delete(l.picking, m.key)
	}
	if d.room != nil {
		d.room.busy = false
	}
}

// reached is a connection of a member's, the one they last used if it is
// still there; nil if they have none.
func (l *Lobby) reached(m *member) *player {
	if l.players[m.p] && m.p.key == m.key {
		return m.p
	}
	for p := range l.players {
		if p.key == m.key {
			m.p = p
			return p
		}
	}
	return nil
}

// watchDrafts calls off those somebody has been gone from for too long.
func (l *Lobby) watchDrafts() {
	for d := range l.drafts {
		if d.begun {
			continue
		}
		for _, m := range d.members {
			if l.reached(m) != nil {
				m.gone = time.Time{}
			} else if m.gone.IsZero() {
				m.gone = time.Now()
			} else if time.Since(m.gone) > patience {
				l.cancel(d, m)
				break
			}
		}
	}
}

// seats lays the match out as it would start now. A person's Token is their
// place among the members, "" is a bot's.
func (l *Lobby) seats(d *draft) []match.SeatConfig {
	var people []match.SeatConfig
	for i, m := range d.members {
		people = append(people, match.SeatConfig{Team: m.team, Hero: m.hero, Name: m.name, Token: strconv.Itoa(i)})
	}
	return Seats(l.cfg.Set, people, d.seed)
}

// view is a draft as one of its members may see it: what the other team
// picks stays hidden until the match.
func (l *Lobby) view(d *draft, key string) *Pick {
	me := d.member(key)
	v := &Pick{Team: me.team, Left: int(max(0, time.Until(d.ends)).Milliseconds()), Begun: d.begun, Map: d.where}
	for _, s := range l.seats(d) {
		x := Seat{Name: s.Name, Team: s.Team, Hero: s.Hero, Bot: s.Token == ""}
		if i, err := strconv.Atoi(s.Token); err == nil {
			x.Ready, x.You = d.members[i].ready, d.members[i] == me
		}
		if s.Team != me.team {
			x.Hero = ""
		}
		v.Seats = append(v.Seats, x)
	}
	return v
}

// Seats lays a match's seats out: team 0's then team 1's, bots where nobody
// sits. Bots take the roles their team lacks, with a hero it doesn't have yet
// if there is one. The same seed gives them the same taste.
func Seats(set *data.Set, people []match.SeatConfig, seed uint64) []match.SeatConfig {
	var out []match.SeatConfig
	names := []string{"Alder", "Briar", "Clove", "Dune", "Elm", "Fern"}
	liked := rand.New(rand.NewPCG(seed, 1)).Perm(len(set.Heroes))
	for team := range 2 {
		roles, heroes := map[string]bool{}, map[string]bool{}
		n := 0
		for _, p := range people {
			if p.Team == team {
				out = append(out, p)
				heroes[p.Hero], roles[set.Heroes[set.Hero(p.Hero)].Role] = true, true
				n++
			}
		}
		for ; n < set.Rules.TeamSize; n++ {
			best, most := 0, -1
			for k := range liked {
				i := liked[(k+3*team)%len(liked)] // the teams don't like the same
				worth := 0
				if h := &set.Heroes[i]; !roles[h.Role] {
					worth = 2
				} else if !heroes[h.ID] {
					worth = 1
				}
				if worth > most {
					best, most = i, worth
				}
			}
			h := &set.Heroes[best]
			heroes[h.ID], roles[h.Role] = true, true
			out = append(out, match.SeatConfig{Team: team, Hero: h.ID, Name: names[len(out)%len(names)]})
		}
	}
	return out
}

// launch starts a draft's match and passes its players on once it runs.
// l.mu is held; the starting itself goes on without it.
func (l *Lobby) launch(d *draft) {
	if d.begun {
		return
	}
	d.begun = true
	d.timer.Stop()
	cfg := match.Config{ID: host.Ticket(), Map: d.where, Seed: d.seed, Seats: l.seats(d)}
	tokens, seats := make([]string, len(d.members)), make([]int, len(d.members))
	for i := range cfg.Seats {
		if n, err := strconv.Atoi(cfg.Seats[i].Token); err == nil {
			tokens[n], seats[n] = host.Ticket(), i
			cfg.Seats[i].Token = tokens[n]
		}
	}
	l.updateAll(d)
	go func() {
		run, err := d.host.Start(l.ctx, cfg)
		l.mu.Lock()
		defer l.mu.Unlock()
		l.scatter(d)
		if err != nil {
			l.cfg.Log("match not started: " + err.Error())
			for _, m := range d.members {
				if p := l.reached(m); p != nil {
					p.err = "The match didn't start: " + err.Error()
				}
			}
			l.updateAll(d)
			l.tellTheirFriends(d)
			return
		}
		mode := stats.Practice
		if d.room != nil {
			mode = stats.Custom
		} else if d.counts {
			mode = stats.Queue
		}
		m := &running{id: cfg.ID, run: run, custom: d.room != nil, mode: mode, began: time.Now()}
		l.matches[m.id] = m
		l.cfg.Log(fmt.Sprintf("match %.8s: %d people, custom %v", m.id, len(d.members), m.custom))
		for i, x := range d.members {
			if d.counts {
				m.rated = append(m.rated, rated{x.key, seats[i]})
			}
			l.reached(x) // or whoever comes back first
			name := l.cfg.PublicName
			if name == "" {
				name = x.p.via
			}
			o := run.Direct(name)
			o.WebSocket = "/m/" + m.id
			l.byKey[x.key] = &ticket{Ticket: Ticket{Match: m.id, Token: tokens[i], Offer: o, Custom: m.custom}, holder: x.p, run: m}
		}
		l.updateAll(d)
		go l.watch(m)
	}()
}
