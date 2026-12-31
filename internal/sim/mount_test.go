package sim

import (
	"math"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

func mountUp(w *World, n uint16) { w.Heroes[0].Hero.Order = nav.Order{Kind: nav.Mount, Target: n} }

// saddled is a match of two where the first is mounted and the other far off.
func saddled(t *testing.T) (w *World, me, foe *Unit) {
	t.Helper()
	w = arena(t, []string{"cinder"}, []string{"basalt"})
	me, foe = w.Heroes[0], w.Heroes[1]
	foe.Move.Place(w.SpawnPoint(1, 0))
	mountUp(w, 1)
	run(w, w.Data.Rules.Mount.Channel+0.1)
	if w.Mounting(me) != 1 {
		t.Fatal("it isn't mounted")
	}
	return w, me, foe
}

func TestMount(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me, r := w.Heroes[0], w.Data.Rules.Mount
	w.Heroes[1].Move.Place(w.SpawnPoint(1, 0))
	foot, at := me.Speed(), me.Pos()
	mountUp(w, 1)
	es := run(w, r.Channel-0.1)
	if k := w.Mounting(me); k < 0.9 || k >= 1 || me.Speed() != foot || count(es, EvMount) != 1 {
		t.Errorf("before the time is up: %.2f of the way, speed %.2f", k, me.Speed())
	}
	run(w, 0.2)
	if w.Mounting(me) != 1 || math.Abs(me.Speed()-foot*(1+r.Speed)) > 1e-9 || me.Pos() != at {
		t.Errorf("mounted %v, speed %.2f from %.2f", w.Mounting(me), me.Speed(), foot)
	}
	// It stays so while walking, and really goes faster.
	me.Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{Y: -1}}
	run(w, 1)
	if d := me.Pos().Dist(at); math.Abs(d-foot*(1+r.Speed)) > 0.3 || w.Mounting(me) != 1 {
		t.Errorf("went %.2f in a second", d)
	}
	// Other haste doesn't come on top; a slow does count.
	w.apply(me, me, []data.Effect{{Haste: r.Speed / 2, Dur: 9}}, 1, 9, me.Pos())
	if math.Abs(me.Speed()-foot*(1+r.Speed)) > 1e-9 {
		t.Errorf("with haste, speed %.2f", me.Speed())
	}
}

// Whatever takes a hero off its mount does, and it breaks mounting up off too.
func TestDismount(t *testing.T) {
	for name, c := range map[string]struct {
		do     func(w *World, me, foe *Unit)
		combat bool // it has to wait before the next
	}{
		"damage": {func(w *World, me, foe *Unit) { w.damage(foe, me, 1, basic) }, true},
		"a burn": {func(w *World, me, foe *Unit) { w.damage(foe, me, 1, burn) }, true},
		"a shield hit": {func(w *World, me, foe *Unit) {
			w.apply(me, me, []data.Effect{{Shield: 500, Dur: 9}}, 1, 9, me.Pos())
			w.damage(foe, me, 1, spell)
		}, true},
		"attacking": {func(w *World, me, foe *Unit) {
			foe.Move.Place(me.Pos().Add(Vec{Y: -3}))
			run(w, 0.3) // for it to be seen
			me.Hero.Order = nav.Order{Kind: nav.Attack, Target: foe.ID}
		}, true},
		"casting": {func(w *World, me, foe *Unit) { cast(t, w, 0, 0, me.Pos().Add(Vec{Y: -3}), 0) }, true},
		"a push": {func(w *World, me, foe *Unit) {
			w.apply(foe, me, []data.Effect{{Push: 2}}, 1, 4, me.Pos().Add(Vec{Y: 1}))
		}, true},
		"a stun":  {func(w *World, me, foe *Unit) { w.apply(foe, me, []data.Effect{{Stun: true, Dur: 1}}, 1, 4, me.Pos()) }, true},
		"a root":  {func(w *World, me, foe *Unit) { w.apply(foe, me, []data.Effect{{Root: true, Dur: 1}}, 1, 4, me.Pos()) }, true},
		"sleep":   {func(w *World, me, foe *Unit) { w.apply(foe, me, []data.Effect{{Sleep: true, Dur: 1}}, 1, 4, me.Pos()) }, true},
		"a taunt": {func(w *World, me, foe *Unit) { w.apply(foe, me, []data.Effect{{Taunt: true, Dur: 1}}, 1, 4, me.Pos()) }, true},
		"a friend's push": {func(w *World, me, foe *Unit) {
			foe.Team = me.Team
			w.apply(foe, me, []data.Effect{{Push: 2}}, 1, 4, me.Pos().Add(Vec{Y: 1}))
		}, false},
		"changing places with a friend": {func(w *World, me, foe *Unit) {
			foe.Team = me.Team
			foe.Move.Place(me.Pos().Add(Vec{Y: -3}))
			w.release(foe, casting{ab: data.Ability{Shape: "unit", Swap: true}, aim: me.Pos(), target: me.ID})
		}, false},
		"being thrown": {func(w *World, me, foe *Unit) {
			me.Hero.dash = &dashing{ab: data.Ability{Leap: true, Speed: 20}, dir: Vec{Y: -1}, left: 3, flung: true}
		}, false},
		"being carried by a friend": {func(w *World, me, foe *Unit) {
			foe.Hero.dash = &dashing{ab: data.Ability{Leap: true, Speed: 5}, dir: Vec{Y: -1}, left: 3}
			w.take(foe, me)
		}, false},
		"returning to spawn": {func(w *World, me, foe *Unit) {
			me.Hero.Order = nav.Order{Kind: nav.Home, Target: 50}
			run(w, w.Data.Rules.RecallTime+0.1)
		}, false},
	} {
		w, me, foe := saddled(t)
		foot := me.Speed() / (1 + w.Data.Rules.Mount.Speed)
		c.do(w, me, foe)
		run(w, 3*w.Dt)
		if w.Mounting(me) != 0 || me.Speed() > foot+1e-9 {
			t.Errorf("%s leaves it mounted, at speed %.2f", name, me.Speed())
		}
		if (w.Fray(me) > 0) != c.combat {
			t.Errorf("%s: %.2f of the wait left, in combat should be %v", name, w.Fray(me), c.combat)
		}
		if name == "returning to spawn" {
			continue // which another order breaks off anyway
		}

		w = arena(t, []string{"cinder"}, []string{"basalt"})
		me, foe = w.Heroes[0], w.Heroes[1]
		foe.Move.Place(w.SpawnPoint(1, 0))
		mountUp(w, 1)
		run(w, 1)
		if w.Mounting(me) <= 0 {
			t.Fatal("it doesn't begin")
		}
		c.do(w, me, foe)
		run(w, 3*w.Dt)
		if w.Mounting(me) != 0 {
			t.Errorf("%s doesn't break mounting up off", name)
		}
	}

	w, me, foe := saddled(t)
	w.damage(foe, me, 1e6, basic)
	run(w, 1)
	if w.Mounting(me) != 0 {
		t.Error("it is mounted when dead")
	}
	run(w, me.Hero.Respawn+0.1)
	if !me.Alive || w.Mounting(me) != 0 || w.Fray(me) != 0 {
		t.Error("back to life it is mounted, or in combat")
	}

	// Walking breaks mounting up off.
	w = arena(t, []string{"cinder"}, []string{"basalt"})
	w.Heroes[1].Move.Place(w.SpawnPoint(1, 0))
	mountUp(w, 1)
	run(w, 1)
	w.Heroes[0].Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{Y: -1}}
	run(w, 1)
	if w.Mounting(w.Heroes[0]) != 0 {
		t.Error("it mounts up while walking")
	}
}

// A slow makes a mounted hero slower, and leaves it mounted.
func TestSlowedStaysMounted(t *testing.T) {
	w, me, foe := saddled(t)
	fast := me.Speed()
	w.apply(foe, me, []data.Effect{{Slow: 0.3, Dur: 2}}, 1, 4, me.Pos())
	run(w, 1)
	if w.Mounting(me) != 1 || math.Abs(me.Speed()-fast*0.7) > 1e-9 {
		t.Errorf("mounted %v, speed %.2f from %.2f", w.Mounting(me), me.Speed(), fast)
	}
}

// Combat has to be over for a while, and each try takes an order of its own.
func TestMountAfterCombat(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me, foe, r := w.Heroes[0], w.Heroes[1], w.Data.Rules.Mount
	foe.Move.Place(w.SpawnPoint(1, 0))
	w.damage(me, foe, 1, burn) // hurting somebody is combat for both
	if w.Fray(me) != 1 || w.Fray(foe) != 1 {
		t.Fatal("no combat")
	}
	run(w, r.Calm-0.2)
	mountUp(w, 1)
	run(w, 1)
	if w.Mounting(me) != 0 {
		t.Error("too early, and it mounts up all the same")
	}
	mountUp(w, 2)
	run(w, 0.1)
	if w.Mounting(me) <= 0 {
		t.Error("it can't once combat is over")
	}
}

// Without an order a mounted hero lets enemies be: it gets off to attack only
// when told to.
func TestMountedKeepsThePeace(t *testing.T) {
	w, me, foe := saddled(t)
	foe.Move.Place(me.Pos().Add(Vec{Y: -4}))
	foe.Hero.Order = nav.Order{Kind: nav.Stop}
	run(w, 1)
	if w.Mounting(me) != 1 || w.Fray(me) != 0 {
		t.Error("it attacks unasked")
	}
	me.Hero.Order = nav.Order{Kind: nav.AttackMove, At: foe.Pos()}
	run(w, 0.5)
	if w.Mounting(me) != 0 {
		t.Error("told to attack along the way, it stays mounted")
	}
}
