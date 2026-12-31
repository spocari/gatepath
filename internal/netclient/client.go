// Package netclient is the client's half of a match without any drawing: it
// keeps what the server said, predicts the player's own hero and smooths
// the rest. The game client, the headless test client and the tests share
// it.
package netclient

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/replay"
	"gatepath/internal/transport"
)

// Delay is how far behind the newest snapshot others are drawn, so that
// there is nearly always one on either side to move between.
const Delay = 0.12

// Client is a player's connection to a match.
type Client struct {
	conn transport.Conn
	msgs chan []byte
	end  chan error
	raw  []byte           // the welcome as it came
	rec  *replay.Recorder // takes down what the server says, or nil
	film *film            // where that comes from instead of a server, or nil

	Welcome *proto.Welcome
	Set     *data.Set
	Grid    *nav.Grid
	Team    int
	Hero    *data.Hero
	Kit     proto.Kit
	Abil    *data.Kit // the hero as improved so far
	Scores  proto.Scores
	Recap   *proto.Recap // of the player's last death, nil before the first
	Refused string       // why the last cast was turned down, until read

	snaps  []*proto.Snapshot // oldest first
	join   proto.Joiner
	clock  float64 // server time being drawn, in ticks
	events []proto.Events

	seq     uint32
	pending []proto.SeqOrder
	mover   nav.Mover
	order   nav.Order
	off     nav.Vec // what is left of the last correction, fading out
	was     nav.Vec // Me one tick ago
	alpha   float64 // how far drawing is between the last tick and the next
	facing  float64
	walking bool

	started time.Time
	Rtt     float64 // seconds, smoothed
	Err     error   // set once the connection is over
	Moved   bool    // it is over because the player joined from somewhere else
}

// Join says hello on a connection and waits to be let in.
func Join(ctx context.Context, conn transport.Conn, token string) (*Client, error) {
	c := &Client{conn: conn, msgs: make(chan []byte, 2048), end: make(chan error, 1), started: time.Now()}
	if err := conn.Send(proto.EncodeJSON(proto.MsgHello, proto.Hello{Version: proto.Version, Token: token})); err != nil {
		return nil, err
	}
	for c.Welcome == nil {
		b, err := conn.Recv(ctx)
		if err != nil {
			conn.Close("")
			return nil, err
		}
		if len(b) == 0 {
			continue
		}
		switch b[0] {
		case proto.MsgRefuse:
			conn.Close("")
			return nil, errors.New(string(b[1:]))
		case proto.MsgWelcome:
			if err := c.welcome(b); err != nil {
				conn.Close("bad welcome")
				return nil, err
			}
		}
	}
	go func() {
		for {
			b, err := conn.Recv(context.Background())
			if err != nil {
				c.end <- err
				return
			}
			c.msgs <- b
		}
	}()
	return c, nil
}

// welcome checks what a server says before anything uses it: the server may
// be another player's.
func (c *Client) welcome(b []byte) error {
	w, err := proto.DecodeWelcome(b)
	if err != nil {
		return err
	}
	if w.Version != proto.Version {
		return errors.New("the server is of another version: reload the page")
	}
	if w.Set == nil || w.Map == nil || w.Seat < 0 || w.Seat >= len(w.Seats) || len(w.Seats) > 32 {
		return errors.New("the server's welcome makes no sense")
	}
	if err := w.Set.Check(); err != nil {
		return fmt.Errorf("the server's rules: %w", err)
	}
	if err := w.Map.Check(); err != nil {
		return fmt.Errorf("the server's map: %w", err)
	}
	for _, s := range w.Seats {
		if s.Hero < 0 || s.Hero >= len(w.Set.Heroes) || s.Team < 0 || s.Team > 1 {
			return errors.New("the server's seats make no sense")
		}
	}
	if c.Grid, err = w.Map.Grid(); err != nil {
		return err
	}
	c.Welcome, c.Set, c.raw = w, w.Set, b
	me := w.Seats[w.Seat]
	c.Team, c.Hero = me.Team, &w.Set.Heroes[me.Hero]
	c.Kit.Ult = -1
	c.rebuild()
	c.mover.Place(c.spawn())
	return nil
}

func (c *Client) spawn() nav.Vec {
	if c.Team == 1 {
		return c.Welcome.Map.Spawn1.Vec()
	}
	return c.Welcome.Map.Spawn.Vec()
}

// Kind names the transport in use.
func (c *Client) Kind() string { return c.conn.Kind() }

// Close leaves the match.
func (c *Client) Close() { c.conn.Close("left") }

// Update takes in what has arrived and moves on by one client tick, which
// must run at the server's tick rate. order is what the player wants now.
func (c *Client) Update(order nav.Order) {
	if c.film != nil {
		c.play()
		return
	}
	for more := true; more; {
		select {
		case b := <-c.msgs:
			c.take(b)
		case err := <-c.end:
			// What arrived before the end still counts.
			for len(c.msgs) > 0 {
				c.take(<-c.msgs)
			}
			c.Err = err
			more = false
		default:
			more = false
		}
	}
	if c.Err != nil || len(c.snaps) == 0 {
		return
	}
	c.alpha = 0
	c.was = c.Me()
	c.advance()
	c.predict(order)
	if c.was.Dist(c.Me()) > 2 {
		c.was = c.Me()
	}
	if c.seq%30 == 1 {
		_ = c.conn.SendDatagram(proto.Encode(&proto.Ping{Sent: uint32(time.Since(c.started).Milliseconds())}))
	}
}

func (c *Client) take(b []byte) {
	if len(b) == 0 {
		return
	}
	if c.rec != nil {
		c.rec.Add(b)
	}
	switch b[0] {
	case proto.MsgSnapshot:
		if s, err := c.join.Add(b); err == nil && s != nil {
			c.snapshot(s)
		}
	case proto.MsgEvents:
		var e proto.Events
		if proto.Decode(b, &e) == nil && len(c.events) < 300 {
			c.events = append(c.events, e)
		}
	case proto.MsgKit:
		k := proto.Kit{}
		if proto.DecodeJSON(b, &k) == nil {
			c.Kit = k
			c.rebuild()
		}
	case proto.MsgScores:
		var s proto.Scores
		if proto.DecodeJSON(b, &s) == nil && len(s.Seats) == len(c.Welcome.Seats) {
			c.Scores = s
		}
	case proto.MsgRecap:
		var r proto.Recap
		if proto.DecodeJSON(b, &r) == nil && r.Fits(len(c.Welcome.Seats), len(c.Set.Units)) {
			c.Recap = &r
		}
	case proto.MsgRefuse: // once we were in, the only reason there is
		c.Moved = true
	case proto.MsgNo:
		c.Refused = string(b[1:])
	case proto.MsgPong:
		var p proto.Ping
		if proto.Decode(b, &p) == nil {
			r := time.Since(c.started).Seconds() - float64(p.Sent)/1000
			if c.Rtt == 0 {
				c.Rtt = r
			}
			c.Rtt += (r - c.Rtt) * 0.2
		}
	}
}

// rebuild works the hero's abilities out from what the Kit says was taken.
func (c *Client) rebuild() {
	h := c.Hero
	k := data.NewKit(h)
	if c.Kit.Ult >= 0 && c.Kit.Ult < len(h.Ultimates) {
		k.Abilities[3] = h.Ultimates[c.Kit.Ult].Ability.Clone()
	}
	done := map[string]bool{}
	for _, q := range c.Kit.Quests {
		done[q.ID] = q.Done
	}
	for _, id := range c.Kit.Taken {
		u := c.Upgrade(id)
		if u == nil {
			continue
		}
		mods := u.Mods
		if u.Quest != nil && done[id] {
			mods = append(append([]data.Mod{}, mods...), u.Quest.Mods...)
		}
		for _, m := range mods {
			_ = k.Apply(m)
		}
	}
	c.Abil = k
}

// Upgrade finds one of the hero's upgrades by id, or nil.
func (c *Client) Upgrade(id string) *data.Upgrade {
	h := c.Hero
	for _, t := range h.Tiers {
		for i := range t {
			if t[i].ID == id {
				return &t[i]
			}
		}
	}
	for i := range h.Ultimates {
		if h.Ultimates[i].Final.ID == id {
			return &h.Ultimates[i].Final
		}
	}
	if h.Feature.ID == id {
		return &h.Feature
	}
	return nil
}

// Pick takes an option of the oldest choice waiting; see data.Set.Talents.
func (c *Client) Pick(i int) {
	_ = c.conn.Send(proto.Encode(&proto.PickMsg{Option: uint8(i), Have: uint8(len(c.Kit.Taken))}))
}

// Cast asks for an ability.
func (c *Client) Cast(slot int, aim nav.Vec, target uint16) {
	_ = c.conn.Send(proto.Encode(&proto.Cast{Slot: uint8(slot), Aim: aim, Target: target}))
}

// Call marks a place, or a unit if on isn't 0, for the player's team.
func (c *Client) Call(kind uint8, at nav.Vec, on uint16) {
	_ = c.conn.Send(proto.Encode(&proto.Call{Kind: kind, Pos: at, On: on}))
}

// Jeer shows everybody a taunt.
func (c *Client) Jeer(kind uint8) { _ = c.conn.Send(proto.Encode(&proto.Jeer{Kind: kind})) }

func (c *Client) snapshot(s *proto.Snapshot) {
	if n := len(c.snaps); n > 0 && s.Tick <= c.snaps[n-1].Tick {
		return
	}
	c.snaps = append(c.snaps, s)
	if len(c.snaps) > 40 {
		c.snaps = c.snaps[len(c.snaps)-40:]
	}
	c.Grid.Shut = s.Wait > 0
	for i := range c.Grid.Gates {
		c.Grid.Gates[i].Open = s.Gates>>i&1 != 0
	}
	if c.film == nil {
		c.reconcile(s)
	}
}

// Last is the newest snapshot, or nil before the first.
func (c *Client) Last() *proto.Snapshot {
	if len(c.snaps) == 0 {
		return nil
	}
	return c.snaps[len(c.snaps)-1]
}

// advance runs the clock others are drawn by, nudging it towards Delay
// behind the newest snapshot.
func (c *Client) advance() {
	want := float64(c.Last().Tick) - Delay*float64(c.Set.Rules.TickRate)
	c.clock++
	d := want - c.clock
	if math.Abs(d) > 15 {
		c.clock = want
	} else {
		c.clock += d * 0.05
	}
	c.forget()
}

// forget drops the snapshots that are behind, but for the one just before.
func (c *Client) forget() {
	for len(c.snaps) > 2 && float64(c.snaps[1].Tick) <= c.clock-1 {
		c.snaps = c.snaps[1:]
	}
}

// Events are the events whose time has come since the last call.
func (c *Client) Events() []proto.Event {
	var out []proto.Event
	keep := c.events[:0]
	for _, e := range c.events {
		if float64(e.Tick) <= c.clock || c.Err != nil {
			out = append(out, e.List...)
		} else {
			keep = append(keep, e)
		}
	}
	c.events = keep
	return out
}

// predict runs the player's order at once instead of waiting for the server
// to do it, and sends it.
func (c *Client) predict(o nav.Order) {
	c.seq++
	so := proto.SeqOrder{Seq: c.seq, Order: o}
	c.pending = append(c.pending, so)
	if len(c.pending) > 90 {
		c.pending = c.pending[len(c.pending)-90:]
	}
	last := c.pending[max(0, len(c.pending)-3):]
	_ = c.conn.SendDatagram(proto.Encode(&proto.Input{Orders: append([]proto.SeqOrder(nil), last...)}))

	s := &c.Last().Self
	from := c.mover.Pos
	c.run(&c.mover, so.Order, s, len(c.pending)-1)
	c.off = c.off.Mul(0.8)
	d := c.mover.Pos.Sub(from)
	c.walking = d.Len() > 0.004
	if c.walking {
		c.facing = d.Angle()
	}
}

// run moves m as the server would for one order. age is how many ticks
// after the snapshot this is, since a hold ends in time.
func (c *Client) run(m *nav.Mover, o nav.Order, s *proto.Self, age int) {
	dt := 1 / float64(c.Set.Rules.TickRate)
	if !s.Alive || s.Hold < 0 || s.Hold > float64(age)*dt {
		return
	}
	step := s.Speed * dt
	switch o.Kind {
	case nav.Dir:
		m.Dir(c.Grid, c.Team, o.At, step)
	case nav.Point:
		m.To(c.Grid, c.Team, o.At, step, 0.05)
	case nav.AttackMove:
		if c.inReach(m.Pos) == 0 {
			m.To(c.Grid, c.Team, o.At, step, 0.05)
		}
	case nav.Attack:
		u := c.find(o.Target)
		if u != nil && u.Pos.Dist(m.Pos)-c.size(u) > c.reach(u) {
			m.To(c.Grid, c.Team, u.Pos, step, 0.5)
		}
	default:
		m.Clear()
	}
}

// reconcile starts again from where the server says the hero was and runs
// the orders it hadn't seen yet. When that ends somewhere other than where
// the hero is drawn, the difference fades out.
func (c *Client) reconcile(s *proto.Snapshot) {
	for len(c.pending) > 0 && c.pending[0].Seq <= s.Self.Ack {
		c.pending = c.pending[1:]
	}
	was := c.mover.Pos.Add(c.off)
	m := c.mover
	if m.Pos.Dist(s.Self.Pos) > 1e-3 || len(c.pending) > 0 {
		m.Pos = s.Self.Pos // keeping the path saves finding it again
		for i, o := range c.pending {
			c.run(&m, o.Order, &s.Self, i)
		}
	}
	if m.Pos.Dist(c.mover.Pos) > 0.3 {
		m.Clear() // too far off for the old path
	}
	c.mover = m
	c.off = was.Sub(m.Pos)
	if c.off.Len() > 3 || !s.Self.Alive {
		c.off = nav.Vec{} // a dash or a respawn: be there
	}
}

func (c *Client) find(id uint16) *proto.Unit {
	s := c.Last()
	for i := range s.Units {
		if s.Units[i].ID == id {
			return &s.Units[i]
		}
	}
	return nil
}

// size is the radius of a unit.
func (c *Client) size(u *proto.Unit) float64 {
	if u.Kind == 0 {
		return c.Set.Heroes[int(u.Type)%len(c.Set.Heroes)].Size
	}
	return c.Set.Units[int(u.Type)%len(c.Set.Units)].Size
}

// Size is the radius of a unit.
func (c *Client) Size(u *proto.Unit) float64 { return c.size(u) }

func (c *Client) reach(u *proto.Unit) float64 {
	r := c.Range()
	if u.Kind >= 2 {
		r += c.Set.Rules.AttackBuildingsGap
	}
	return r
}

// Range is how far the hero's basic attack goes.
func (c *Client) Range() float64 { return c.Abil.Base.Range }

// inReach is an enemy the hero would attack from p, or 0.
func (c *Client) inReach(p nav.Vec) uint16 {
	s := c.Last()
	for i := range s.Units {
		u := &s.Units[i]
		if int(u.Team) != c.Team && c.CanHurt(u) && u.Pos.Dist(p)-c.size(u) <= c.reach(u) {
			return u.ID
		}
	}
	return 0
}

// CanHurt reports whether a unit can be hurt: a core can't until it is
// exposed.
func (c *Client) CanHurt(u *proto.Unit) bool {
	return u.Kind != 4 || c.Last().Exposed>>u.Team&1 != 0
}

// Me is where the player's own hero is.
func (c *Client) Me() nav.Vec { return c.mover.Pos.Add(c.off) }

// Between says how far, 0 to 1, the time of drawing is from the last Update
// to the next, for screens faster than the tick rate.
func (c *Client) Between(a float64) { c.alpha = a }

// MeDrawn is where to draw the player's own hero.
func (c *Client) MeDrawn() nav.Vec { return c.was.Lerp(c.Me(), c.alpha) }

// Units are the units to draw now, between snapshots, the player's own hero
// where it is predicted to be.
func (c *Client) Units() []proto.Unit {
	if len(c.snaps) == 0 {
		return nil
	}
	a, b, t := c.around()
	out := make([]proto.Unit, 0, len(b.Units))
	old := make(map[uint16]*proto.Unit, len(a.Units))
	for i := range a.Units {
		old[a.Units[i].ID] = &a.Units[i]
	}
	me := c.Welcome.Seats[c.Welcome.Seat].Unit
	for _, u := range b.Units {
		if o := old[u.ID]; o != nil && o.Pos.Dist(u.Pos) < 3 {
			u.Pos = o.Pos.Lerp(u.Pos, t)
			u.Face = turn(o.Face, u.Face, t)
		}
		if u.ID == me && c.film != nil {
			u.Pos = c.MeDrawn()
		} else if u.ID == me {
			// Its health and state from the newest snapshot, too.
			if n := c.find(me); n != nil {
				u = *n
			}
			u.Pos = c.MeDrawn()
			u.Bits &^= proto.BitWalk
			if c.walking {
				u.Bits |= proto.BitWalk
				u.Face = c.facing
			}
		}
		out = append(out, u)
	}
	return out
}

// Shots are the projectiles to draw now.
func (c *Client) Shots() []proto.Shot {
	if len(c.snaps) == 0 {
		return nil
	}
	a, b, t := c.around()
	var out []proto.Shot
	for _, s := range b.Shots {
		for i := range a.Shots {
			if a.Shots[i].ID == s.ID {
				s.Pos = a.Shots[i].Pos.Lerp(s.Pos, t)
			}
		}
		out = append(out, s)
	}
	return out
}

// Fields are the areas to draw now.
func (c *Client) Fields() []proto.Field {
	if len(c.snaps) == 0 {
		return nil
	}
	_, b, _ := c.around()
	return b.Fields
}

// around finds the snapshots before and after the drawing clock and how far
// it is between them.
func (c *Client) around() (a, b *proto.Snapshot, t float64) {
	a, b = c.snaps[0], c.snaps[0]
	now := c.clock - 1 + c.alpha
	for _, s := range c.snaps {
		b = s
		if float64(s.Tick) > now {
			break
		}
		a = s
	}
	if b.Tick <= a.Tick {
		return a, b, 1
	}
	return a, b, max(0, min(1, (now-float64(a.Tick))/float64(b.Tick-a.Tick)))
}

func turn(a, b, t float64) float64 {
	d := math.Remainder(b-a, 2*math.Pi)
	return a + d*t
}
