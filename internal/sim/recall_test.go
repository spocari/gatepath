package sim

import (
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

func TestRecall(t *testing.T) {
	home := func(w *World, n uint16) { w.Heroes[0].Hero.Order = nav.Order{Kind: nav.Home, Target: n} }
	start := func(t *testing.T) (*World, *Unit, *Unit) {
		w := arena(t, []string{"cinder"}, []string{"basalt"})
		w.Heroes[1].Move.Place(w.SpawnPoint(1, 0)) // nobody around
		home(w, 1)
		run(w, 1)
		if w.Returning(w.Heroes[0]) <= 0 || w.Heroes[0].Flags()&FlagRecall == 0 {
			t.Fatal("it doesn't begin")
		}
		return w, w.Heroes[0], w.Heroes[1]
	}
	w, me, _ := start(t)
	at := me.Pos()
	run(w, w.Data.Rules.RecallTime-1.2)
	if me.Pos() != at {
		t.Error("back too early")
	}
	es := run(w, 0.4)
	if me.Pos().Dist(w.SpawnPoint(0, 0)) > 0.01 || count(es, EvRecall) != 2 {
		t.Errorf("at %v, not at spawn", me.Pos())
	}
	// The order still coming in from the player starts nothing again.
	home(w, 1)
	me.Move.Place(at)
	run(w, 1)
	if w.Returning(me) != 0 {
		t.Error("goes again by itself")
	}

	for name, stop := range map[string]func(w *World, me, foe *Unit){
		"damage": func(w *World, me, foe *Unit) { w.damage(foe, me, 1, basic) },
		"a shield hit": func(w *World, me, foe *Unit) {
			w.apply(me, me, []data.Effect{{Shield: 500, Dur: 9}}, 1, 9, me.Pos())
			w.damage(foe, me, 1, spell)
		},
		"walking": func(w *World, me, foe *Unit) { me.Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{Y: -1}} },
		"casting": func(w *World, me, foe *Unit) { cast(t, w, 0, 0, foe.Pos(), 0) },
		"a stun": func(w *World, me, foe *Unit) {
			w.apply(foe, me, w.Data.Heroes[foe.Type].Abilities[2].Foe[1:], 1, 4, foe.Pos())
		},
		"death": func(w *World, me, foe *Unit) { w.damage(foe, me, 1e6, basic) },
	} {
		w, me, foe := start(t)
		stop(w, me, foe)
		at := me.Pos()
		run(w, 2*w.Dt)
		if w.Returning(me) != 0 {
			t.Errorf("%s doesn't break it off", name)
		}
		run(w, w.Data.Rules.RecallTime)
		if me.Alive && me.Pos().Dist(at) > 30 {
			t.Errorf("%s: back all the same", name)
		}
	}

	// After being broken off, another try works.
	w, me, foe := start(t)
	w.damage(foe, me, 1, basic)
	run(w, 1)
	home(w, 2)
	run(w, w.Data.Rules.RecallTime+0.2)
	if me.Pos().Dist(w.SpawnPoint(0, 0)) > 0.01 {
		t.Error("the second try didn't get there")
	}
	// At spawn there is nothing to do.
	home(w, 3)
	run(w, 0.5)
	if w.Returning(me) != 0 {
		t.Error("it returns from spawn to spawn")
	}
}
