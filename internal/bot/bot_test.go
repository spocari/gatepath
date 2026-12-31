package bot

import (
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/internal/sim"
	"gatepath/maps"
)

// team is a match where seat 0 is a player who stands still, 1 and 2 are
// bots, and the other team is nobody's.
func team(t *testing.T) (*sim.World, func(seconds float64, each func())) {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := mapfile.Load(maps.FS, maps.Default)
	if err != nil {
		t.Fatal(err)
	}
	var seats []sim.Seat
	for i, id := range []string{"cinder", "basalt", "wick", "cinder", "basalt", "wick"} {
		seats = append(seats, sim.Seat{Team: i / 3, Hero: set.Hero(id)})
	}
	w, err := sim.New(set, m, seats, 1)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	bots := []*Brain{{Seat: 1}, {Seat: 2}}
	return w, func(seconds float64, each func()) {
		for end := w.Time + seconds; w.Time < end; {
			w.BeginStep()
			for _, b := range bots {
				b.Think(w)
			}
			w.Step()
			if each != nil {
				each()
			}
		}
	}
}

func ping(t *testing.T, w *sim.World, k sim.CallKind, at sim.Vec, on uint16) {
	t.Helper()
	if r := w.Call(0, k, at, on); r != sim.OK {
		t.Fatal(r)
	}
}

// west and east are in the middle of the two lanes, on team 0's side.
var west, east = sim.Vec{X: 8, Y: 46}, sim.Vec{X: 24, Y: 46}

func put(w *sim.World, seat int, at sim.Vec) {
	w.Heroes[seat].Move.Place(w.Grid.Nearest(w.Heroes[seat].Team, at))
}

func TestBotsComeToHelpAndHold(t *testing.T) {
	for _, k := range []sim.CallKind{sim.Help, sim.Defend, sim.Attack} {
		w, run := team(t)
		put(w, 0, east)
		put(w, 1, west)
		put(w, 2, west)
		run(0.5, nil)
		ping(t, w, k, east, 0)
		answers := map[uint16]bool{}
		near := [3]float64{99, 99, 99}
		run(16, func() {
			for _, e := range w.Events {
				if e.Kind == sim.EvAnswer {
					answers[e.Unit] = true
				}
			}
			for i := range near {
				near[i] = min(near[i], w.Heroes[i].Pos().Dist(east))
			}
		})
		if len(answers) != 2 || near[1] > 3.5 || near[2] > 3.5 {
			t.Errorf("call %d: %d answered, came within %.1f and %.1f", k, len(answers), near[1], near[2])
		}
		run(40, nil)
		if d := w.Heroes[1].Pos().Dist(east); d < 5 {
			t.Errorf("call %d: still there a minute later, %.1f away", k, d)
		}
	}
}

func TestOneBotHasALook(t *testing.T) {
	w, run := team(t)
	put(w, 1, sim.Vec{X: 24, Y: 56})
	put(w, 2, west)
	run(0.5, nil)
	ping(t, w, sim.Look, east, 0)
	var who []uint16
	near := 99.0
	run(8, func() {
		for _, e := range w.Events {
			if e.Kind == sim.EvAnswer {
				who = append(who, e.Unit)
			}
		}
		near = min(near, w.Heroes[1].Pos().Dist(east))
	})
	if len(who) != 1 || who[0] != w.Heroes[1].ID || near > 3 {
		t.Errorf("%v went, the nearest is %d and came within %.1f", who, w.Heroes[1].ID, near)
	}
}

func TestBotsRetreat(t *testing.T) {
	w, run := team(t)
	at := sim.Vec{X: 8, Y: 40}
	put(w, 0, at)
	put(w, 1, at)
	put(w, 2, w.SpawnPoint(0, 2)) // too far off to be meant
	run(0.5, nil)
	home := w.SpawnPoint(0, 1)
	from := w.Heroes[1].Pos().Dist(home)
	ping(t, w, sim.Retreat, at, 0)
	run(1, func() {
		for _, e := range w.Events {
			if e.Kind == sim.EvAnswer && e.Unit != w.Heroes[1].ID {
				t.Error("one far off thinks it is meant")
			}
		}
	})
	run(4, nil)
	if d := w.Heroes[1].Pos().Dist(home); d > from-6 {
		t.Errorf("%.1f from home, then %.1f", from, d)
	}
}

// Asked to go for somebody, bots go for them and not for whoever is nearer.
func TestBotsAttackWhoTheyAreShown(t *testing.T) {
	w, run := team(t)
	put(w, 0, west)
	put(w, 1, west)
	put(w, 2, west)
	put(w, 3, sim.Vec{X: 7, Y: 41})
	put(w, 4, sim.Vec{X: 9, Y: 43})
	run(0.3, nil)
	ping(t, w, sim.Attack, sim.Vec{}, w.Heroes[3].ID)
	run(1.2, nil)
	for _, i := range []int{1, 2} {
		if o := w.Heroes[i].Hero.Order; o.Kind != nav.Attack || o.Target != w.Heroes[3].ID {
			t.Errorf("bot %d does %+v, not attack %d", i, o, w.Heroes[3].ID)
		}
	}
}

// A ping far beyond the enemy's towers doesn't walk bots to their death.
func TestBotsDontFollowBlindly(t *testing.T) {
	w, run := team(t)
	put(w, 0, west)
	put(w, 1, west)
	put(w, 2, west)
	run(0.3, nil)
	ping(t, w, sim.Look, sim.Vec{X: 8, Y: 12}, 0)
	run(30, func() {
		for _, e := range w.Events {
			if e.Kind == sim.EvDeath && (e.Unit == w.Heroes[1].ID || e.Unit == w.Heroes[2].ID) {
				t.Fatalf("bot %d died at %.0f s", e.Unit, w.Time)
			}
		}
	})
}

// A hook is for getting a friend out of trouble, not for dragging one into it,
// and isn't thrown away on creeps.
func TestHaspBotHooksWithSense(t *testing.T) {
	setup := func(t *testing.T) (*sim.World, *Brain) {
		t.Helper()
		set, err := data.Load()
		if err != nil {
			t.Fatal(err)
		}
		m, _, err := mapfile.Load(maps.FS, maps.Default)
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.New(set, m, []sim.Seat{{Team: 0, Hero: set.Hero("hasp")}, {Team: 0, Hero: set.Hero("wick")}, {Team: 1, Hero: set.Hero("wick")}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		w.Begin()
		return w, &Brain{}
	}
	hooked := func(w *sim.World, b *Brain, id uint16) bool {
		for range 45 {
			w.BeginStep()
			b.Think(w)
			w.Step()
			for _, e := range w.Events {
				if e.Kind == sim.EvLink && e.Unit == id {
					return true
				}
			}
		}
		return false
	}
	for _, c := range []struct {
		name string
		off  float64 // of the friend, towards the enemy
		want bool
	}{{"ahead", -5, true}, {"behind", 5, false}} {
		w, b := setup(t)
		put(w, 0, west)
		put(w, 1, west.Add(sim.Vec{Y: c.off}))
		friend := w.Heroes[1]
		friend.HP = friend.Stats.Health * 0.3
		if got := hooked(w, b, friend.ID); got != c.want {
			t.Errorf("a hurt friend %s: hooked %v", c.name, got)
		}
	}
	w, b := setup(t)
	put(w, 0, west)
	put(w, 1, east)
	put(w, 2, west.Add(sim.Vec{Y: -6}))
	id := w.SpawnCreep("blade", 1, 0, 0)
	w.Unit(id).Move.Place(west.Add(sim.Vec{Y: -3}))
	for range 6 {
		w.BeginStep()
		b.Think(w)
		w.Step()
	}
	if w.Heroes[0].Hero.Ready[0] > 0 {
		t.Error("threw the hook at a creep")
	}
}

// Hurt and alone, a bot returns to spawn rather than walk.
func TestBotsReturnToSpawn(t *testing.T) {
	w, run := team(t)
	put(w, 1, west)
	put(w, 2, west)
	u := w.Heroes[1]
	u.HP = u.Stats.Health * 0.2
	began := false
	run(w.Data.Rules.RecallTime+1, func() { began = began || w.Returning(u) > 0 })
	if d := u.Pos().Dist(w.SpawnPoint(0, 1)); !began || d > 6 {
		t.Errorf("began %v, %.0f from spawn", began, d)
	}
}

// A bot mounts up while it gets well at spawn, and for a long way, but not for
// a short one.
func TestBotsMount(t *testing.T) {
	w, run := team(t)
	u := w.Heroes[1]
	put(w, 1, w.SpawnPoint(0, 1))
	u.HP = u.Stats.Health * 0.2
	mounted := false
	run(w.Data.Rules.Mount.Channel+3, func() { mounted = mounted || w.Mounting(u) == 1 })
	if !mounted {
		t.Error("it walks all the way")
	}
	b := &Brain{Seat: 1}
	at := w.SpawnPoint(0, 1)
	if b.farOff(w, u, at.Add(sim.Vec{Y: -5})) || !b.farOff(w, u, w.SpawnPoint(1, 1)) {
		t.Error("it can't tell far from near")
	}
}

// A bot takes a pickup that lies near, and uses it once there is reason to.
func TestBotsUsePickups(t *testing.T) {
	w, run := team(t)
	s := &w.Spots[0]
	s.Kind, s.Known = 0, [2]int{0, 0} // a turret
	put(w, 2, s.Pos.Add(sim.Vec{Y: 6}))
	u := w.Heroes[2]
	run(8, nil)
	if u.Hero.Held != 0 || s.Kind != -1 {
		t.Fatalf("holds %d, on the ground is %d", u.Hero.Held, s.Kind)
	}
	put(w, 3, u.Pos().Add(sim.Vec{Y: -4}))
	turrets := 0
	run(3, func() {
		for _, v := range w.Units {
			if v.Kind == sim.Turret && v.Owner == u.ID {
				turrets++
			}
		}
	})
	if turrets == 0 || u.Hero.Held != -1 {
		t.Errorf("not used: holds %d", u.Hero.Held)
	}
}
