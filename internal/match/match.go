// Package match runs one match for the players connected to it: it steps
// the World, takes their orders and sends each what their team sees.
//
// Nothing a team doesn't see leaves this package. A changed client can
// draw what it likes, but it was never told where a hidden enemy is.
package match

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"gatepath/internal/bot"
	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/script"
	"gatepath/internal/sim"
	"gatepath/internal/stats"
	"gatepath/internal/transport"
)

// SeatConfig is one of the match's players.
type SeatConfig struct {
	Team  int    `json:"team"`
	Hero  string `json:"hero"`
	Name  string `json:"name"`
	Token string `json:"token,omitempty"` // what the player shows to take the seat; none for a bot
}

// Config is a match to run.
type Config struct {
	ID    string       `json:"id"`
	Map   string       `json:"map"`
	Seed  uint64       `json:"seed"`
	Seats []SeatConfig `json:"seats"`
	// Wait is how long to hold the start for players still connecting, and
	// Linger how long to stay after the end, both in seconds.
	Wait   float64 `json:"wait,omitempty"`
	Linger float64 `json:"linger,omitempty"`
}

// Result is how a match went.
type Result struct {
	ID      string        `json:"id"`
	Winner  int           `json:"winner"` // -1 if it was abandoned
	Seconds float64       `json:"seconds"`
	Seats   []proto.Score `json:"seats"`
	Stats   *stats.Match  `json:"stats,omitempty"` // for balancing, if somebody won
}

type seat struct {
	SeatConfig
	conn    transport.Conn // nil while nobody is connected
	brain   bot.Brain
	orders  []proto.SeqOrder // waiting, by Seq
	ack     uint32
	kit     proto.Kit // as last sent
	told    int       // the death whose recap was last sent, counted from 1
	welcome bool
}

type incoming struct {
	seat int
	conn transport.Conn
	msg  []byte // nil: conn joined, or with gone, left
	gone bool
}

// Match is a match being run.
type Match struct {
	cfg    Config
	set    *data.Set
	patch  string // see stats.Patch
	w      *sim.World
	script *script.Engine
	seats  []*seat
	in     chan incoming
	done   chan struct{}
	log    func(string)
	wave   int
	nextW  float64
}

// New sets a match up. Maps come from mapFS.
func New(cfg Config, set *data.Set, mapFS fs.FS, log func(string)) (*Match, error) {
	if cfg.Map == "" {
		return nil, errors.New("no map given")
	}
	if len(cfg.Seats) == 0 || len(cfg.Seats) > 2*set.Rules.TeamSize {
		return nil, fmt.Errorf("%d seats", len(cfg.Seats))
	}
	if cfg.Wait == 0 {
		cfg.Wait = 12
	}
	if cfg.Linger == 0 {
		cfg.Linger = 10
	}
	mp, src, err := mapfile.Load(mapFS, cfg.Map)
	if err != nil {
		return nil, err
	}
	patch, err := stats.PatchOf(set, mapFS)
	if err != nil {
		return nil, err
	}
	m := &Match{cfg: cfg, set: set, patch: patch.ID, in: make(chan incoming, 1024), done: make(chan struct{}), log: log, nextW: set.Rules.WaveFirst}
	var ss []sim.Seat
	for i, c := range cfg.Seats {
		h := set.Hero(c.Hero)
		if h < 0 {
			return nil, fmt.Errorf("seat %d: no hero %q", i, c.Hero)
		}
		ss = append(ss, sim.Seat{Team: c.Team, Hero: h})
		m.seats = append(m.seats, &seat{SeatConfig: c, brain: bot.Brain{Seat: i}})
	}
	if m.w, err = sim.New(set, mp, ss, cfg.Seed); err != nil {
		return nil, err
	}
	if src != "" {
		// A broken script must not stop people playing: the map then runs
		// with the usual waves.
		if m.script, err = script.New(m.w, mp.ID+"/"+mp.Script, src, func(s string) { log("map: " + s) }); err != nil {
			log(err.Error())
			m.script = nil
		}
	}
	return m, nil
}

// Serve talks to one connection until it ends. Call it in a goroutine.
func (m *Match) Serve(ctx context.Context, c transport.Conn) {
	hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	b, err := c.Recv(hctx)
	cancel()
	refuse := func(why string) {
		_ = c.Send(append([]byte{proto.MsgRefuse}, why...))
		c.Close(why)
	}
	var h proto.Hello
	if err != nil || len(b) == 0 || b[0] != proto.MsgHello || proto.DecodeJSON(b, &h) != nil {
		refuse("expected a hello")
		return
	}
	if h.Version != proto.Version {
		refuse("this client is out of date: reload the page")
		return
	}
	s := -1
	for i, x := range m.seats {
		if x.Token != "" && subtle.ConstantTimeCompare([]byte(x.Token), []byte(h.Token)) == 1 {
			s = i
		}
	}
	if s < 0 {
		refuse("no seat for you in this match")
		return
	}
	if !m.push(ctx, incoming{seat: s, conn: c}) {
		refuse("the match is over")
		return
	}
	// More than a client ever needs to send; a flood is cut off.
	const rate, burst = 120.0, 240.0
	tokens, last := burst, time.Now()
	for {
		b, err := c.Recv(ctx)
		if err != nil {
			break
		}
		now := time.Now()
		tokens = min(burst, tokens+now.Sub(last).Seconds()*rate) - 1
		last = now
		if tokens < 0 {
			c.Close("too many messages")
			break
		}
		if len(b) == 0 || len(b) > 512 {
			continue
		}
		if b[0] == proto.MsgPing { // answered here, so it measures the network and not the tick
			b = append([]byte(nil), b...)
			b[0] = proto.MsgPong
			_ = c.SendDatagram(b)
			continue
		}
		if !m.push(ctx, incoming{seat: s, conn: c, msg: b}) {
			break
		}
	}
	m.push(ctx, incoming{seat: s, conn: c, gone: true})
}

func (m *Match) push(ctx context.Context, i incoming) bool {
	select {
	case m.in <- i:
		return true
	case <-m.done:
		return false
	case <-ctx.Done():
		return false
	}
}

// Run plays the match to its end.
func (m *Match) Run(ctx context.Context) Result {
	defer close(m.done)
	defer func() {
		for _, s := range m.seats {
			if s.conn != nil {
				s.conn.Close("the match is over")
			}
		}
	}()
	step := time.Duration(float64(time.Second) * m.w.Dt)
	tick := time.NewTicker(step)
	defer tick.Stop()
	began := time.Now()
	empty := time.Now()
	started := false
	var over time.Time
	var res Result
	for {
		select {
		case <-ctx.Done():
			return m.result()
		case i := <-m.in:
			m.take(i)
			continue
		case <-tick.C:
		}
		if m.anyone() {
			empty = time.Now()
		} else if m.people() && time.Since(empty) > 60*time.Second {
			m.log("everyone left")
			return m.result()
		}
		if !started {
			if !m.everyone() && time.Since(began).Seconds() < m.cfg.Wait {
				continue
			}
			started = true
		}
		if m.w.Winner >= 0 {
			if over.IsZero() {
				over = time.Now()
				res = m.result() // now, while those who saw it out are here
				m.sendScores()
			}
			if time.Since(over).Seconds() > m.cfg.Linger {
				return res
			}
			m.w.Tick++ // keep snapshots coming, so clients see the connection is fine
			m.w.Events = m.w.Events[:0]
			m.send()
			continue
		}
		m.Step()
		m.send()
	}
}

// people reports whether any seat is a person's.
func (m *Match) people() bool {
	for _, s := range m.seats {
		if s.Token != "" {
			return true
		}
	}
	return false
}

func (m *Match) anyone() bool {
	for _, s := range m.seats {
		if s.conn != nil {
			return true
		}
	}
	return false
}

func (m *Match) everyone() bool {
	for _, s := range m.seats {
		if s.Token != "" && s.conn == nil {
			return false
		}
	}
	return true
}

func (m *Match) result() Result {
	r := Result{ID: m.cfg.ID, Winner: m.w.Winner, Seconds: m.w.Clock(), Seats: m.scores().Seats}
	if m.w.Winner >= 0 {
		x := stats.Of(m.w, m.patch)
		x.ID = m.cfg.ID
		for i, s := range m.seats {
			x.Seats[i].Bot, x.Seats[i].Left = s.Token == "", r.Seats[i].Gone
		}
		r.Stats = &x
	}
	return r
}

func (m *Match) take(i incoming) {
	s := m.seats[i.seat]
	switch {
	case i.gone:
		if s.conn == i.conn { // not one replaced by a newer connection
			s.conn = nil
			m.w.Order(i.seat, nav.Order{})
			m.log(s.Name + " left")
		}
		return
	case i.msg == nil:
		if s.conn != nil {
			const why = "you joined from somewhere else"
			_ = s.conn.Send(append([]byte{proto.MsgRefuse}, why...)) // so that it doesn't come back
			s.conn.Close(why)
		}
		s.conn = i.conn
		s.orders, s.ack, s.told = nil, 0, 0
		s.kit = proto.Kit{Ult: -2} // unlike any real one: sent at once
		_ = s.conn.Send(proto.EncodeWelcome(m.welcome(i.seat)))
		_ = s.conn.Send(proto.EncodeJSON(proto.MsgScores, m.scores()))
		m.log(s.Name + " joined over " + s.conn.Kind())
		return
	case s.conn != i.conn:
		return
	}
	switch i.msg[0] {
	case proto.MsgInput:
		var in proto.Input
		if proto.Decode(i.msg, &in) != nil {
			return
		}
		for _, o := range in.Orders {
			last := s.ack
			if n := len(s.orders); n > 0 {
				last = s.orders[n-1].Seq
			}
			if o.Seq > last && o.Valid() && len(s.orders) < 32 {
				s.orders = append(s.orders, o)
			}
		}
	case proto.MsgCast:
		var c proto.Cast
		if proto.Decode(i.msg, &c) != nil {
			return
		}
		u := m.w.Heroes[i.seat]
		if t := m.w.Unit(c.Target); t != nil && !t.Seen[u.Team] {
			c.Target = 0 // says no more than for a unit that isn't there
		}
		if r := m.w.Cast(i.seat, int(c.Slot), c.Aim, c.Target); r != sim.OK {
			_ = s.conn.Send(append([]byte{proto.MsgNo}, r...))
		}
	case proto.MsgCall:
		var c proto.Call
		if proto.Decode(i.msg, &c) != nil {
			return
		}
		if r := m.w.Call(i.seat, sim.CallKind(c.Kind), c.Pos, c.On); r != sim.OK {
			_ = s.conn.Send(append([]byte{proto.MsgNo}, r...))
		}
	case proto.MsgJeer:
		var j proto.Jeer
		if proto.Decode(i.msg, &j) != nil {
			return
		}
		if r := m.w.Jeer(i.seat, sim.JeerKind(j.Kind)); r != sim.OK {
			_ = s.conn.Send(append([]byte{proto.MsgNo}, r...))
		}
	case proto.MsgPick:
		var p proto.PickMsg
		if proto.Decode(i.msg, &p) != nil {
			return
		}
		if int(p.Have) == len(m.w.Heroes[i.seat].Hero.Taken) {
			m.w.Choose(i.seat, int(p.Option))
		}
	}
}

// Step plays one tick: orders, script, world.
func (m *Match) Step() {
	last := append([]sim.Event(nil), m.w.Events...)
	m.w.BeginStep()
	if m.script != nil {
		if err := m.script.Tick(last); err != nil {
			m.log(err.Error())
			if m.script.Dead() {
				m.script = nil
				m.nextW = m.w.Time + 1
			}
		}
	}
	if m.script == nil && m.w.Time >= m.nextW {
		m.wave++
		m.w.SpawnWave(m.wave)
		m.nextW = m.w.Time + m.set.Rules.WaveEvery
	}
	for i, s := range m.seats {
		if s.conn == nil {
			s.brain.Think(m.w)
			continue
		}
		// One order a tick, as the client made them. When more have piled up
		// than jitter explains, catch up, or the hero would lag for good.
		n := 1
		if len(s.orders) > 5 {
			n = len(s.orders) - 3
		}
		for ; n > 0 && len(s.orders) > 0; n-- {
			s.ack = s.orders[0].Seq
			m.w.Order(i, s.orders[0].Order)
			s.orders = s.orders[1:]
		}
	}
	m.w.Step()
}

func (m *Match) welcome(i int) *proto.Welcome {
	w := &proto.Welcome{Version: proto.Version, Seat: i, Tick: m.w.Tick, Map: m.w.Map, Set: m.set}
	for j, s := range m.seats {
		u := m.w.Heroes[j]
		w.Seats = append(w.Seats, proto.Seat{Team: s.Team, Hero: u.Type, Name: s.Name, Bot: s.Token == "", Unit: u.ID})
	}
	return w
}

func (m *Match) send() {
	every := m.set.Rules.TickRate / m.set.Rules.SnapshotRate
	if m.w.Tick%(m.set.Rules.TickRate) == 0 {
		m.sendScores()
	}
	var views [2]*proto.Snapshot
	var heard [2][]proto.Event
	var made [2]bool
	for i, s := range m.seats {
		if s.conn == nil {
			continue
		}
		t := s.Team
		if !made[t] {
			made[t] = true
			heard[t] = m.heard(t)
			if m.w.Tick%every == 0 {
				views[t] = m.see(t)
			}
		}
		if len(heard[t]) > 0 {
			_ = s.conn.Send(proto.Encode(&proto.Events{Tick: uint32(m.w.Tick), List: heard[t]}))
		}
		m.sendKit(i)
		m.sendRecap(i)
		if views[t] != nil {
			views[t].Self = m.self(i)
			for _, b := range proto.EncodeSnapshot(views[t]) {
				_ = s.conn.SendDatagram(b)
			}
		}
	}
}

// see is what a team sees now.
func (m *Match) see(team int) *proto.Snapshot {
	w := m.w
	s := &proto.Snapshot{Tick: uint32(w.Tick), Wait: w.Wait()}
	for i, g := range w.Grid.Gates {
		if g.Open {
			s.Gates |= 1 << i
		}
	}
	for t, x := range w.Exposed {
		if x {
			s.Exposed |= 1 << t
		}
	}
	for _, u := range w.Units {
		if !u.Alive || !u.Seen[team] {
			continue
		}
		p := proto.Unit{ID: u.ID, Kind: uint8(u.Kind), Type: uint8(u.Type), Team: uint8(u.Team), Pos: u.Pos(), Face: u.Face,
			HP: u.HP, Max: u.Stats.Health, Flags: u.Flags()}
		if u.Walking {
			p.Bits |= proto.BitWalk
		}
		if u.Swing > 0 {
			p.Bits |= proto.BitSwing
		}
		if u.Hero != nil {
			p.Shield, p.Level = u.Shield(), uint8(min(u.Hero.Level, 255))
			if u.Casting() {
				p.Bits |= proto.BitCast
			}
			if u.Hold() < 0 {
				p.Bits |= proto.BitDash
			}
			if t := w.Mounting(u); t == 1 {
				p.Bits |= proto.BitMounted
			} else if t > 0 {
				p.Bits |= proto.BitMounting
			}
		}
		s.Units = append(s.Units, p)
	}
	hero := func(id uint16) uint8 {
		if u := w.Unit(id); u != nil && u.Hero != nil {
			return uint8(u.Type)
		}
		return 255
	}
	for _, p := range w.Shots {
		if p.Team == team || p.Look == sim.ShellLook || w.TeamSees(team, p.Pos) {
			s.Shots = append(s.Shots, proto.Shot{ID: p.ID, Look: p.Look, Team: uint8(p.Team), Hero: hero(p.Src), Pos: p.Pos, Dir: p.Dir.Angle()})
		}
	}
	for _, f := range w.Fields {
		if f.Team == team || !f.Trap() && w.TeamSees(team, f.Pos) {
			slot := f.Slot
			if u := w.Unit(f.Src); slot == 3 && u != nil && u.Hero != nil {
				slot += uint8(max(u.Hero.Ult, 0)) // which of the two
			}
			s.Fields = append(s.Fields, proto.Field{ID: f.ID, Team: uint8(f.Team), Hero: hero(f.Src), Slot: slot, Pos: f.Pos, Radius: f.Radius()})
		}
	}
	for i := range w.Points {
		p := &w.Points[i]
		x := proto.Point{Team: noTeam(p.Team), By: proto.NoTeam, Opens: uint16(min(math.Ceil(p.Opens), math.MaxUint16))}
		// Whose it is everyone knows; that somebody is at it, only who sees it.
		if p.By == team || p.By >= 0 && w.TeamSees(team, p.Pos) {
			x.By, x.Share = uint8(p.By), p.Share
		}
		s.Points = append(s.Points, x)
	}
	for i := range w.Orbs {
		if o := &w.Orbs[i]; w.TeamSees(team, o.Pos) {
			s.Orbs = append(s.Orbs, proto.Orb{Team: noTeam(o.Team), Left: w.OrbLeft(o), Pos: o.Pos})
		}
	}
	for i := range w.Spots {
		// Not what lies there, but what the team knows of it.
		s.Spots = append(s.Spots, pickup(w.Spots[i].Known[team]))
	}
	return s
}

func pickup(k int) uint8 {
	if k < 0 {
		return proto.NoPickup
	}
	return uint8(k)
}

func noTeam(t int) uint8 {
	if t < 0 {
		return proto.NoTeam
	}
	return uint8(t)
}

func (m *Match) self(i int) proto.Self {
	u := m.w.Heroes[i]
	h := u.Hero
	return proto.Self{Ack: m.seats[i].ack, Pos: u.Pos(), Speed: u.Speed(), Hold: u.Hold(), Alive: u.Alive, Respawn: h.Respawn,
		Level: uint8(min(h.Level, 255)), XP: h.XP / m.w.Need(h.Level), Home: m.w.Returning(u), Take: m.w.Taking(u),
		Mount: m.w.Mounting(u), Fray: m.w.Fray(u), Held: pickup(h.Held), Ready: h.Ready}
}

// heard is what a team is told of the last step's events.
func (m *Match) heard(team int) []proto.Event {
	w := m.w
	var out []proto.Event
	for i := range w.Events {
		e := &w.Events[i]
		u, src := w.Unit(e.Unit), w.Unit(e.Src)
		x := proto.Event{Kind: uint8(e.Kind), Unit: e.Unit, Src: e.Src, Arg: e.Arg, Value: e.Value, Pos: e.Pos, Text: e.Text}
		isHero := func(u *sim.Unit) bool { return u != nil && u.Hero != nil }
		seen := e.Global() || u != nil && u.Team == team || w.TeamSees(team, e.Pos)
		switch e.Kind {
		case sim.EvHit, sim.EvSwing:
			if !isHero(u) && !isHero(src) && !(u != nil && u.Kind.Structure()) {
				continue // creeps scuffling: the snapshot shows enough
			}
		case sim.EvQuest, sim.EvCall, sim.EvAnswer: // between team mates
			if u == nil || u.Team != team {
				continue
			}
		case sim.EvDeath:
			if !seen && isHero(u) { // everyone hears of a hero's death, not of where
				seen, x.Pos = true, nav.Vec{}
			}
		case sim.EvLevel, sim.EvRespawn:
			seen = u != nil && (u.Team == team || u.Seen[team])
		}
		if u != nil && u.Team != team && u.Hidden() && !u.Seen[team] && e.Kind != sim.EvDeath && e.Kind != sim.EvJeer {
			seen = false // or its healing and the like would give it away
		}
		if !seen {
			continue
		}
		if src != nil && src.Team != team && !src.Seen[team] && e.Kind != sim.EvDeath {
			x.Src = 0 // hurt by someone unseen
		}
		out = append(out, x)
	}
	return out
}

func (m *Match) sendKit(i int) {
	s := m.seats[i]
	h := m.w.Heroes[i].Hero
	k := proto.Kit{Ult: h.Ult, Taken: append([]string(nil), h.Taken...)}
	for _, p := range h.Picks {
		k.Picks = append(k.Picks, proto.Pick{Kind: int(p.Kind), Tier: p.Tier})
	}
	for _, q := range h.Quests {
		// In whole steps of a hundredth, so that it isn't sent every tick.
		have := math.Floor(q.Have/q.Quest.Goal*100) / 100 * q.Quest.Goal
		if q.Quest.Goal <= 100 {
			have = q.Have
		}
		k.Quests = append(k.Quests, proto.Quest{ID: q.ID, Have: math.Floor(have + 1e-9), Goal: q.Quest.Goal, Done: q.Done})
	}
	if reflect.DeepEqual(k, s.kit) {
		return
	}
	s.kit = k
	_ = s.conn.Send(proto.EncodeJSON(proto.MsgKit, k))
}

// sendRecap tells a player, and nobody else, what their hero just died of.
func (m *Match) sendRecap(i int) {
	s, h := m.seats[i], m.w.Heroes[i].Hero
	if h.Score.Deaths == s.told {
		return
	}
	s.told = h.Score.Deaths
	r := proto.Recap{Span: h.Recap.Span}
	for _, b := range h.Recap.Blows {
		r.Blows = append(r.Blows, proto.Blow{Seat: b.Seat, Unit: b.Unit, How: b.How, Damage: int(max(1, math.Round(b.Amount)))})
	}
	_ = s.conn.Send(proto.EncodeJSON(proto.MsgRecap, r))
}

func (m *Match) scores() *proto.Scores {
	s := &proto.Scores{Time: m.w.Clock(), Fallen: m.w.Fallen}
	for i, u := range m.w.Heroes {
		h := u.Hero
		s.Seats = append(s.Seats, proto.Score{Level: h.Level, Kills: h.Score.Kills, Deaths: h.Score.Deaths, Assists: h.Score.Assists,
			Creeps: h.Score.Creeps, Damage: int(h.Score.Damage), Healing: int(h.Score.Healing), Respawn: int(math.Ceil(h.Respawn)),
			Gone: m.seats[i].Token != "" && m.seats[i].conn == nil, Talents: m.talents(u)})
	}
	return s
}

// talents says which options a hero has taken, one for each level it chose at.
func (m *Match) talents(u *sim.Unit) []int {
	var out []int
	ts := m.set.Talents(&m.set.Heroes[u.Type], u.Hero.Ult)
	for i, id := range u.Hero.Taken {
		out = append(out, slices.IndexFunc(ts[i].Options, func(x data.Upgrade) bool { return x.ID == id }))
	}
	return out
}

func (m *Match) sendScores() {
	b := proto.EncodeJSON(proto.MsgScores, m.scores())
	for _, s := range m.seats {
		if s.conn != nil {
			_ = s.conn.Send(b)
		}
	}
}

// World is the match's world, for tests.
func (m *Match) World() *sim.World { return m.w }

// CleanName makes a player's name fit to show others.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2060 && r <= 0x206f || r == 0xfeff || r == '<' || r == '>' {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.TrimSpace(s))
	if len(r) > 16 {
		r = r[:16]
	}
	if len(r) == 0 {
		return "Player"
	}
	return strings.TrimSpace(string(r))
}
