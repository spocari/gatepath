package sim

import (
	"math"
	"testing"
)

func priest(t *testing.T, w *World, team int, at Vec) *Unit {
	t.Helper()
	u := w.byID[w.SpawnCreep("priest", team, 0, 0)]
	if u == nil {
		t.Fatal("no priest")
	}
	u.Move.Place(at)
	return u
}

// Every wave brings one priest a lane for each side.
func TestPriestInWaves(t *testing.T) {
	for n := range 3 {
		w := on(t, "twinroads")
		w.SpawnWave(n + 1)
		got := map[[2]int]int{}
		for _, u := range w.Units {
			if u.tend > 0 {
				got[[2]int{u.Team, u.Lane}]++
			}
		}
		for k, n := range got {
			if n != 1 {
				t.Errorf("%v: %d priests", k, n)
			}
		}
		if len(got) != 4 {
			t.Errorf("wave %d: priests in %d places", n+1, len(got))
		}
	}
}

// A priest heals its side's creeps and summoned units about it, slowly, and
// neither heroes, buildings, enemies nor itself.
func TestPriestTends(t *testing.T) {
	w := on(t, "twinroads")
	at := Vec{X: 16, Y: 44}
	p := priest(t, w, 0, at)
	add := func(id string, team int, d float64) *Unit {
		u := w.muster(w.Data.Unit(id), team, at.Add(Vec{X: d}))
		if u.Kind == Creep {
			u.Lane, u.way = 0, 1
		}
		return u
	}
	near, tower := add("blade", 0, 1), w.find(Tower, 0, 0)[0]
	golem, turret := add("golem", 0, -1), add("turret", 0, 2)
	far, foe := add("blade", 0, 12), add("blade", 1, 1.5)
	hero := w.Heroes[0]
	hero.Move.Place(at)
	was := map[*Unit]float64{}
	all := []*Unit{near, golem, turret, far, foe, tower, hero, p}
	for _, u := range all {
		u.HP = u.Stats.Health / 2
		was[u] = u.HP
	}
	for range 30 {
		w.tendTo(p)
	}
	for i, u := range all {
		got, want := u.HP-was[u], 0.0
		if i < 3 {
			want = w.Data.Units[p.Type].Tend
		}
		if math.Abs(got-want) > 1e-6 {
			t.Errorf("%d: healed %g in a second, not %g", i, got, want)
		}
	}
	near.HP = near.Stats.Health - 0.001
	w.tendTo(p)
	if near.HP > near.Stats.Health {
		t.Error("healed past full")
	}
}

// A killed priest leaves an orb for the other side: 15% for whoever touches it
// and those near. After 5 seconds either side may have it, and at last it goes.
func TestOrb(t *testing.T) {
	at := Vec{X: 16, Y: 44}
	set := func() (*World, *Unit, *Unit, *Unit) {
		w := on(t, "twinroads")
		for _, u := range w.Heroes {
			u.Stats.Regen = 0
			u.HP = u.Stats.Health / 2
		}
		w.kill(w.Heroes[0], priest(t, w, 1, at))
		if len(w.Orbs) != 1 || w.Orbs[0].Team != 0 {
			t.Fatalf("orbs %+v", w.Orbs)
		}
		return w, w.Heroes[0], w.Heroes[1], w.Heroes[2] // two friends and a foe
	}
	got := func(u *Unit) float64 { return u.HP/u.Stats.Health - 0.5 }
	is := func(what string, a, b float64) {
		t.Helper()
		if math.Abs(a-b) > 0.01 {
			t.Errorf("%s: %.3f, not %.3f", what, a, b)
		}
	}

	w, a, b, foe := set()
	a.Move.Place(at)
	b.Move.Place(at.Add(Vec{Y: 6}))
	es := run(w, 0.1)
	is("who touched it", got(a), 0.15)
	is("a friend near", got(b), 0.15)
	if len(w.Orbs) != 0 || count(es, EvOrb) != 1 {
		t.Errorf("%d orbs after, %d taken", len(w.Orbs), count(es, EvOrb))
	}

	w, a, b, _ = set()
	a.Move.Place(at)
	b.Move.Place(at.Add(Vec{Y: 12}))
	run(w, 0.1)
	is("a friend far off", got(b), 0)

	w, _, _, foe = set()
	foe.Move.Place(at)
	run(w, 4.8)
	is("a foe too early", got(foe), 0)
	if len(w.Orbs) != 1 {
		t.Fatal("it is gone")
	}
	run(w, 0.4)
	is("a foe later", got(foe), 0.15)

	w, _, _, _ = set()
	r := &w.Data.Rules.Orbs
	run(w, r.Own+r.Free-0.2)
	if len(w.Orbs) != 1 {
		t.Error("gone too soon")
	}
	if run(w, 0.4); len(w.Orbs) != 0 {
		t.Error("still there")
	}
}
