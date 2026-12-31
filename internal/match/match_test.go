package match

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
	"gatepath/internal/transport"
	"gatepath/maps"
)

func seats() []SeatConfig {
	return []SeatConfig{
		{Team: 0, Hero: "cinder", Name: "Ann", Token: "a"}, {Team: 0, Hero: "wick"}, {Team: 0, Hero: "basalt"},
		{Team: 1, Hero: "cinder", Name: "Bo", Token: "b"}, {Team: 1, Hero: "wick"}, {Team: 1, Hero: "basalt"}}
}

func start(t *testing.T) (*Match, context.Context) { return startOn(t, maps.Default) }

func startOn(t *testing.T, id string) (*Match, context.Context) {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Config{ID: "t", Map: id, Seed: 3, Seats: seats()}, set, maps.FS, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	m.World().Begin()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return m, ctx
}

func join(t *testing.T, m *Match, ctx context.Context, token string, drop func() bool) *netclient.Client {
	t.Helper()
	a, b := transport.Pipe(drop)
	go m.Serve(ctx, b)
	jctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c, err := netclient.Join(jctx, a, token)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// tick runs clients at the match's rate for a while.
func tick(d time.Duration, f func()) {
	tk := time.NewTicker(time.Second / 30)
	defer tk.Stop()
	for end := time.Now().Add(d); time.Now().Before(end); {
		<-tk.C
		f()
	}
}

func TestRefusals(t *testing.T) {
	m, ctx := start(t)
	go m.Run(ctx)
	for _, h := range []proto.Hello{{Version: proto.Version, Token: "wrong"}, {Version: proto.Version}, {Version: 0, Token: "a"}} {
		a, b := transport.Pipe(nil)
		go m.Serve(ctx, b)
		_ = a.Send(proto.EncodeJSON(proto.MsgHello, h))
		r, err := a.Recv(ctx)
		if err != nil || r[0] != proto.MsgRefuse {
			t.Errorf("%+v got %v, %v", h, r, err)
		}
	}
}

// The client's guess at where its own hero is must agree with the server,
// also over a network that loses datagrams.
func TestPrediction(t *testing.T) {
	t.Parallel()
	for name, loss := range map[string]float64{"clean": 0, "lossy": 0.2, "hills": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m, ctx := start(t)
			to := nav.Vec{X: 8, Y: 60}
			if name == "hills" { // down a ramp
				m, ctx = startOn(t, "highmoor")
				m.World().Heroes[0].Move.Place(nav.Vec{X: 22, Y: 95})
				to = nav.Vec{X: 14, Y: 85}
			}
			a := join0(t, m, ctx, "a", func() bool { return loss > 0 && rand.Float64() < loss })
			b := join0(t, m, ctx, "b", nil)
			go m.Run(ctx)
			n := 0
			worst := 0.0
			var prev nav.Vec
			tick(4*time.Second, func() {
				n++
				o := nav.Order{Kind: nav.Point, At: to}
				if n > 60 {
					o = nav.Order{Kind: nav.Dir, At: nav.Vec{X: math.Sin(float64(n) / 20), Y: math.Cos(float64(n) / 20)}}
				}
				a.Update(o)
				b.Update(nav.Order{})
				p := a.Me()
				if n > 25 {
					worst = max(worst, p.Dist(prev))
				}
				prev = p
			})
			if a.Err != nil {
				t.Fatal(a.Err)
			}
			// Walking is 0.127 a tick; a visible jump is much more.
			if worst > 0.4 {
				t.Errorf("the hero jumped %.2f tiles in one tick", worst)
			}
			if a.Me().Dist(m.World().Map.Spawn.Vec()) < 2 {
				t.Errorf("the hero never left: %v", a.Me())
			}
			// Stand still: both must agree on the spot.
			tick(700*time.Millisecond, func() { a.Update(nav.Order{Kind: nav.Stop}); b.Update(nav.Order{}) })
			if d := a.Me().Dist(a.Last().Self.Pos); d > 0.02 {
				t.Errorf("client and server %.3f tiles apart at rest", d)
			}
		})
	}
}

func join0(t *testing.T, m *Match, ctx context.Context, token string, drop func() bool) *netclient.Client {
	ch := make(chan *netclient.Client, 1)
	go func() { ch <- join(t, m, ctx, token, drop) }()
	// Before Run starts, messages for the match have to be taken by hand.
	for {
		select {
		case c := <-ch:
			return c
		case i := <-m.in:
			m.take(i)
		case <-time.After(3 * time.Second):
			t.Fatal("nobody let in")
		}
	}
}

// What a team doesn't see must not be in what is sent to it.
func TestNoLeaks(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	foe := w.Heroes[3]
	ids := func(s *proto.Snapshot) map[uint16]bool {
		r := map[uint16]bool{}
		for _, u := range s.Units {
			r[u.ID] = true
		}
		return r
	}
	m.Step()
	if ids(m.see(0))[foe.ID] {
		t.Fatal("told team 0 where an enemy at home is")
	}
	if !ids(m.see(1))[foe.ID] {
		t.Fatal("didn't tell a team about its own hero")
	}
	// A cast and a bolt out of sight stay out of sight.
	foe.Hero.Ready[0] = 0
	if r := w.Cast(3, 0, foe.Pos().Add(nav.Vec{Y: 3}), 0); r != sim.OK {
		t.Fatal(r)
	}
	for range 15 {
		m.Step()
		for _, e := range m.heard(0) {
			if e.Unit == foe.ID || e.Src == foe.ID {
				t.Errorf("team 0 heard %+v", e)
			}
		}
		if n := len(m.see(0).Shots); n != 0 {
			t.Errorf("team 0 sees %d shots", n)
		}
	}
	// So does an orb, even one the team may take.
	w.Orbs = append(w.Orbs, sim.Orb{Pos: foe.Pos().Add(nav.Vec{Y: 3}), Team: 0})
	if n := len(m.see(0).Orbs); n != 0 {
		t.Errorf("team 0 sees %d orbs", n)
	}
	if n := len(m.see(1).Orbs); n != 1 {
		t.Errorf("team 1 sees %d orbs, not the one beside its hero", n)
	}
	// In sight, both see it all.
	w.Heroes[0].Move.Place(nav.Vec{X: 8, Y: 44})
	foe.Move.Place(nav.Vec{X: 8, Y: 40})
	for range 4 {
		m.Step()
	}
	if !ids(m.see(0))[foe.ID] {
		t.Error("an enemy in plain sight is missing")
	}
}

func TestBotTakesOver(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a := join0(t, m, ctx, "a", nil)
	b := join0(t, m, ctx, "b", nil)
	go m.Run(ctx)
	tick(500*time.Millisecond, func() { a.Update(nav.Order{Kind: nav.Stop}); b.Update(nav.Order{}) })
	home := a.Me()
	a.Close()
	tick(2500*time.Millisecond, func() { b.Update(nav.Order{}) })
	a = join(t, m, ctx, "a", nil)
	tick(300*time.Millisecond, func() { a.Update(nav.Order{Kind: nav.Stop}); b.Update(nav.Order{}) })
	if a.Me().Dist(home) < 2 {
		t.Errorf("the hero stood at %v while its player was gone", a.Me())
	}
}

// Two devices of one player: the newer has the hero, and the older is told
// not to fight over it.
func TestMovedElsewhere(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a := join0(t, m, ctx, "a", nil)
	b := join0(t, m, ctx, "b", nil)
	go m.Run(ctx)
	both := func() { a.Update(nav.Order{}); b.Update(nav.Order{}) }
	tick(300*time.Millisecond, both)
	again := join(t, m, ctx, "a", nil)
	tick(500*time.Millisecond, func() { both(); again.Update(nav.Order{}) })
	if a.Err == nil || !a.Moved {
		t.Errorf("the older one: %v, moved %v", a.Err, a.Moved)
	}
	if again.Err != nil || again.Moved || b.Moved {
		t.Errorf("the newer one: %v, moved %v", again.Err, again.Moved)
	}
}

// Everyone is told what everyone has chosen.
func TestTalentsAreShown(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	for seat, u := range w.Heroes {
		u.Hero.Picks = nil
		for i := range m.set.Rules.ImproveLevels[:2] {
			u.Hero.Picks = append(u.Hero.Picks, sim.Pick{Kind: sim.PickImprove, Tier: i})
		}
		u.Hero.Picks = append(u.Hero.Picks, sim.Pick{Kind: sim.PickUltimate}, sim.Pick{Kind: sim.PickImprove, Tier: 2},
			sim.Pick{Kind: sim.PickImprove, Tier: 3}, sim.Pick{Kind: sim.PickFinal})
		for _, i := range []int{seat % 3, 2, 1, 0, 1, 1} {
			if !w.Choose(seat, i) {
				t.Fatal("couldn't choose")
			}
		}
	}
	for seat, s := range m.scores().Seats {
		if want := []int{seat % 3, 2, 1, 0, 1, 1}; !slices.Equal(s.Talents, want) {
			t.Errorf("seat %d is shown with %v, not %v", seat, s.Talents, want)
		}
	}
}

// A ping goes to the player's own team and nobody else.
func TestPingsStayInTheTeam(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a, b := join0(t, m, ctx, "a", nil), join0(t, m, ctx, "b", nil)
	go m.Run(ctx)
	at := nav.Vec{X: 8, Y: 50}
	pinged, answered, asked := 0, 0, 0
	tick(3*time.Second, func() {
		a.Update(nav.Order{})
		b.Update(nav.Order{})
		for _, e := range a.Events() {
			switch sim.EventKind(e.Kind) {
			case sim.EvCall:
				if pinged++; sim.CallKind(e.Arg) != sim.Defend || e.Pos != at || e.Unit != a.Welcome.Seats[0].Unit {
					t.Errorf("heard %+v", e)
				}
			case sim.EvAnswer:
				answered++
			}
		}
		for _, e := range b.Events() {
			if k := sim.EventKind(e.Kind); k == sim.EvCall || k == sim.EvAnswer {
				t.Errorf("the other team heard %+v", e)
			}
		}
		if a.Last() != nil && asked == 0 {
			asked++
			a.Call(uint8(sim.Defend), at, 0)
		}
	})
	if pinged != 1 || answered != 2 {
		t.Errorf("%d pings and %d answers", pinged, answered)
	}
}

// A taunt goes to everybody, but tells nobody where a hero is.
func TestTauntsReachEverybody(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a, b := join0(t, m, ctx, "a", nil), join0(t, m, ctx, "b", nil)
	go m.Run(ctx)
	asked := false
	var heard [2]int
	tick(2*time.Second, func() {
		a.Update(nav.Order{})
		b.Update(nav.Order{})
		for i, c := range []*netclient.Client{a, b} {
			for _, e := range c.Events() {
				if sim.EventKind(e.Kind) != sim.EvJeer {
					continue
				}
				if heard[i]++; sim.JeerKind(e.Arg) != sim.Dare || e.Unit != a.Welcome.Seats[0].Unit || e.Pos != (nav.Vec{}) || e.Src != 0 {
					t.Errorf("client %d heard %+v", i, e)
				}
			}
		}
		if a.Last() != nil && !asked {
			asked = true
			a.Jeer(uint8(sim.Dare))
		}
	})
	if heard != [2]int{1, 1} {
		t.Errorf("heard %v times", heard)
	}
}

// Not even one who hides is left out, and it stays hidden.
func TestTauntWhileHidden(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	foe := w.Heroes[3]
	foe.Buffs = append(foe.Buffs, sim.Buff{Effect: data.Effect{Hide: true, Dur: 60}, Left: 60})
	m.Step()
	if w.Jeer(3, sim.Laugh) != sim.OK {
		t.Fatal("it can't")
	}
	m.Step()
	n := 0
	for _, e := range m.heard(0) {
		if e.Unit != foe.ID {
			continue
		}
		if n++; sim.EventKind(e.Kind) != sim.EvJeer || e.Pos != (nav.Vec{}) {
			t.Errorf("heard %+v", e)
		}
	}
	if n != 1 || !foe.Hidden() || foe.Seen[0] {
		t.Errorf("heard %d; hidden %v, seen %v", n, foe.Hidden(), foe.Seen[0])
	}
}

// Whose a point is both teams are told; that one is being taken, only the
// team doing it, unless the other sees the place.
func TestPointsKeepSecrets(t *testing.T) {
	m, _ := startOn(t, "highmoor")
	w := m.World()
	p := &w.Points[0]
	w.Heroes[0].Move.Place(p.Pos)
	for range 30 {
		w.Step()
	}
	if a := m.see(0).Points[0]; a.By != 0 || a.Share == 0 || a.Team != proto.NoTeam {
		t.Errorf("the team at it is told %+v", a)
	}
	if w.TeamSees(1, p.Pos) {
		t.Fatal("the other team sees the hill from its base")
	}
	if b := m.see(1).Points[0]; b.By != proto.NoTeam || b.Share != 0 {
		t.Errorf("the other team is told %+v", b)
	}
	w.SetPoint(0, 0)
	if b := m.see(1).Points[0]; b.Team != 0 {
		t.Errorf("nobody told the other team whose it is: %+v", b)
	}
}

// That somebody took a pickup, or set a turret up, only those are told who
// see it.
func TestPickupsKeepSecrets(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	s := &w.Spots[0]
	s.Kind, s.Known = 0, [2]int{0, 0} // a turret
	w.Heroes[0].Move.Place(s.Pos)
	w.Heroes[0].Hero.Order = nav.Order{Kind: nav.Stop}
	step := func(seconds float64) (heard []proto.Event) {
		for range int(seconds / w.Dt) {
			w.BeginStep()
			w.Step()
			heard = append(heard, m.heard(1)...)
		}
		return heard
	}
	heard := step(w.Data.Rules.Pickups.Take + 0.5)
	if w.TeamSees(1, s.Pos) {
		t.Fatal("the other team sees the spot from its base")
	}
	if x := m.self(0); x.Held != 0 || s.Kind != -1 {
		t.Fatalf("not taken: %+v", x)
	}
	if x := m.self(3); x.Held != proto.NoPickup {
		t.Errorf("another player holds %d", x.Held)
	}
	if a, b := m.see(0).Spots[0], m.see(1).Spots[0]; a != proto.NoPickup || b != 0 {
		t.Errorf("the team that took it is told %d, the other %d", a, b)
	}
	if r := w.Cast(0, sim.HeldSlot, s.Pos, 0); r != sim.OK {
		t.Fatal(r)
	}
	heard = append(heard, step(1)...)
	for _, e := range heard {
		t.Errorf("the other team heard %+v", e)
	}
	turrets := func(team int) (n int) {
		for _, u := range m.see(team).Units {
			if u.Kind == uint8(sim.Turret) {
				n++
			}
		}
		return n
	}
	if a, b := turrets(0), turrets(1); a != 1 || b != 0 {
		t.Errorf("the turret's team sees %d, the other %d", a, b)
	}
	// Whoever comes to look sees that it is gone.
	w.Heroes[3].Move.Place(s.Pos.Add(nav.Vec{Y: -3}))
	step(0.2)
	if b := m.see(1).Spots[0]; b != proto.NoPickup {
		t.Errorf("having looked, the other team is told %d", b)
	}
}

// A return to spawn over a network that loses datagrams, as the client asks
// for it.
func TestRecallOverTheNetwork(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a := join0(t, m, ctx, "a", func() bool { return rand.Float64() < 0.2 })
	b := join0(t, m, ctx, "b", nil) // it begins with everybody there
	w := m.World()
	home := w.SpawnPoint(0, 0)
	w.Heroes[0].Move.Place(nav.Vec{X: 8, Y: 60})
	go m.Run(ctx)
	seen := 0.0
	tick(time.Duration((w.Data.Rules.RecallTime+0.8)*float64(time.Second)), func() {
		a.Update(nav.Order{Kind: nav.Home, Target: 7})
		b.Update(nav.Order{})
		if l := a.Last(); l != nil {
			seen = max(seen, l.Self.Home)
		}
	})
	if a.Err != nil {
		t.Fatal(a.Err)
	}
	if d := a.Me().Dist(home); d > 0.1 || seen < 0.9 {
		t.Errorf("the client sees itself %.1f from spawn, and saw %.0f%% of the way", d, seen*100)
	}
}

// Mounting up as the client asks for it: it sees itself at it, then mounted,
// and predicts the faster walk.
func TestMountOverTheNetwork(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a := join0(t, m, ctx, "a", func() bool { return rand.Float64() < 0.2 })
	b := join0(t, m, ctx, "b", nil)
	w := m.World()
	w.Heroes[0].Move.Place(nav.Vec{X: 8, Y: 60})
	foot := w.Heroes[0].Speed()
	go m.Run(ctx)
	at, seen := 0.0, false
	r := w.Data.Rules.Mount
	drive := func(secs float64, o nav.Order, each func()) {
		tick(time.Duration(secs*float64(time.Second)), func() {
			a.Update(o)
			b.Update(nav.Order{})
			if a.Last() != nil {
				each()
			}
		})
	}
	drive(r.Channel+0.8, nav.Order{Kind: nav.Mount, Target: 7}, func() {
		s := a.Last()
		if s.Self.Mount < 1 {
			at = max(at, s.Self.Mount)
		}
		for _, u := range s.Units {
			seen = seen || u.ID == a.Welcome.Seats[0].Unit && u.Bits&proto.BitMounting != 0
		}
	})
	if a.Err != nil {
		t.Fatal(a.Err)
	}
	if s := a.Last().Self; s.Mount != 1 || at < 0.8 || !seen || s.Speed < foot*(1+r.Speed)-0.01 {
		t.Errorf("mount %.2f after %.2f, shown at it %v, speed %.2f from %.2f", s.Mount, at, seen, s.Speed, foot)
	}
	off, last := 0.0, a.Me()
	drive(1, nav.Order{Kind: nav.Dir, At: nav.Vec{Y: -1}}, func() {
		off = max(off, a.Me().Dist(last)) // a jump would be a correction
		last = a.Me()
	})
	if most := foot * (1 + r.Speed) / float64(w.Data.Rules.TickRate) * 2; off > most {
		t.Errorf("it jumped %.2f in one tick, more than %.2f", off, most)
	}
}

// A player's own prediction stops at the shut gate, as the server does, and
// goes through it once the match begins.
func TestWarmUpOverTheNetwork(t *testing.T) {
	t.Parallel()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	set.Rules.WarmUp = 2.5
	m, err := New(Config{ID: "t", Map: maps.Default, Seed: 3, Seats: seats()}, set, maps.FS, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a, b := join0(t, m, ctx, "a", nil), join0(t, m, ctx, "b", nil)
	m.World().Heroes[0].Move.Place(nav.Vec{X: 9.5, Y: 69.5}) // near its gate, at rows 64 and 65
	go m.Run(ctx)
	first, atGate, began := 0.0, false, 0
	tick(5*time.Second, func() {
		a.Update(nav.Order{Kind: nav.Point, At: nav.Vec{X: 8, Y: 60}})
		b.Update(nav.Order{})
		l := a.Last()
		if l == nil {
			return
		}
		first = max(first, l.Wait)
		if l.Wait > 0 {
			if a.Me().Y < 66 {
				t.Errorf("the client sees itself at %v with %.1f s to go", a.Me(), l.Wait)
			}
			atGate = atGate || a.Me().Y < 67
		}
		for _, e := range a.Events() {
			if sim.EventKind(e.Kind) == sim.EvBegin {
				began++
			}
		}
	})
	if first < 2 || !atGate || began != 1 {
		t.Errorf("waited %.1f s, reached the gate %v, heard of the start %d times", first, atGate, began)
	}
	if d := a.Me().Dist(nav.Vec{X: 8, Y: 60}); d > 0.2 {
		t.Errorf("still %.1f tiles off after the start: at %v, on the server %v", d, a.Me(), m.World().Heroes[0].Pos())
	}
}
