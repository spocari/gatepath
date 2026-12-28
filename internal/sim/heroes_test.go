package sim

import (
	"math"
	"testing"

	"gatepath/internal/nav"
)

func TestHookTakesEither(t *testing.T) {
	// An enemy.
	w := arena(t, []string{"hasp", "wick"}, []string{"cinder"})
	me, friend, foe := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	me.Move.Place(foe.Pos().Add(Vec{Y: 6}))
	hp := foe.HP
	cast(t, w, 0, 0, foe.Pos(), 0)
	es := run(w, 1.5)
	if d := me.Pos().Dist(foe.Pos()); d > 1.4 || d < 0.7 {
		t.Errorf("the enemy ended %.2f away", d)
	}
	if foe.HP >= hp || count(es, EvLink) != 1 {
		t.Errorf("health %.0f of %.0f, caught %d times", foe.HP, hp, count(es, EvLink))
	}
	// A friend, who isn't hurt.
	foe.Move.Place(w.SpawnPoint(1, 0))
	friend.Move.Place(me.Pos().Add(Vec{X: 0.5, Y: 6}))
	id := w.SpawnCreep("blade", 0, 0, 0)
	w.Unit(id).Move.Place(me.Pos().Lerp(friend.Pos(), 0.5)) // creeps of one's own aren't in the way
	hp = friend.HP
	cast(t, w, 0, 0, friend.Pos(), 0)
	run(w, 1.2)
	if d := me.Pos().Dist(friend.Pos()); d > 1.4 || d < 0.6 {
		t.Errorf("the friend ended %.2f away", d)
	}
	if friend.HP < hp || friend.Shield() < 100 {
		t.Errorf("health %.0f of %.0f, shield %.0f", friend.HP, hp, friend.Shield())
	}
}

// The hook lifts whom it catches over a cliff, which no push does.
func TestHookLiftsOverCliffs(t *testing.T) {
	for _, id := range []string{"hasp", "tarn"} {
		w := moor(t)
		me, foe := w.Heroes[0], w.Heroes[2]
		me.Hero.Kit.Abilities[0] = w.Data.Heroes[w.Data.Hero(id)].Abilities[0].Clone()
		// From the ground beside the hill in the middle to up on it.
		foe.Move.Place(Vec{X: 15.5, Y: 50.5})
		from := Vec{X: 9.5, Y: 50.5}
		if w.Grid.At(from) != 0 || w.Grid.At(foe.Pos()) != 1 {
			t.Fatal("no cliff where the test looks for one")
		}
		if w.Grid.Walkable(1, foe.Pos(), from) {
			t.Fatal("one can walk there")
		}
		me.Move.Place(from)
		cast(t, w, 0, 0, foe.Pos(), 0)
		run(w, 1.5)
		d := me.Pos().Dist(foe.Pos())
		if up := w.Grid.At(foe.Pos()); id == "hasp" && (up != 0 || d > 1.8) || id == "tarn" && up == 0 {
			t.Errorf("%s: ended %.1f away at height %g", id, d, up)
		}
		if !w.Grid.Fits(1, foe.Pos()) {
			t.Errorf("%s: left hanging at %v", id, foe.Pos())
		}
	}
}

// Nobody is hauled through a wall or a gate shut to them.
func TestHookStopsAtGates(t *testing.T) {
	w := arena(t, []string{"hasp"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	gate := w.Map.Gatepaths[0].Gate // team 0's own
	if w.Map.Gatepaths[0].Team != 0 {
		t.Fatal("not team 0's gate")
	}
	x := float64(gate[0]+gate[2]+1) / 2
	me.Move.Place(Vec{X: x, Y: float64(gate[3]) + 2.5})
	foe.Move.Place(Vec{X: x, Y: float64(gate[1]) - 1.5})
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 1.5)
	if foe.Pos().Y > float64(gate[1]) || !w.Grid.Fits(1, foe.Pos()) {
		t.Errorf("hauled to %v past a shut gate at %v", foe.Pos(), gate)
	}
}

func TestSlam(t *testing.T) {
	w := arena(t, []string{"hasp"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	me.Move.Place(foe.Pos().Add(Vec{Y: 2}))
	cast(t, w, 0, 2, foe.Pos(), 0)
	run(w, 0.6)
	if foe.eff.stun {
		t.Error("stunned in the open")
	}
	run(w, 1)
	at := foe.Pos()
	for w.Grid.Fits(1, at.Add(Vec{X: -0.1})) {
		at.X -= 0.1
	}
	at.X += 1
	foe.Move.Place(at)
	me.Move.Place(at.Add(Vec{X: 2}))
	cast(t, w, 0, 2, at, 0)
	run(w, 0.6)
	if !foe.eff.stun {
		t.Error("not stunned against the wall")
	}
}

func TestPortcullis(t *testing.T) {
	w := arena(t, []string{"hasp"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	hp := me.HP
	cast(t, w, 0, 1, me.Pos(), 0)
	cast(t, w, 1, 0, me.Pos(), 0)
	foe.Hero.Order = nav.Order{Kind: nav.Attack, Target: me.ID}
	es := run(w, 2)
	if me.HP < hp || count(es, EvCaught) < 2 {
		t.Errorf("health %.0f of %.0f with %d shots stopped", me.HP, hp, count(es, EvCaught))
	}
	run(w, 2)
	if me.HP >= hp || len(w.Fields) != 0 {
		t.Error("it stops shots for good")
	}
	// From inside it stops nothing.
	foe.Hero.Order = nav.Order{Kind: nav.Stop}
	foe.Move.Place(me.Pos().Add(Vec{Y: -1.5}))
	run(w, 0.5)
	hp = me.HP
	cast(t, w, 0, 1, me.Pos(), 0)
	cast(t, w, 1, 0, me.Pos(), 0)
	run(w, 0.6)
	if me.HP >= hp {
		t.Error("it stopped somebody inside")
	}
}

func TestHailstone(t *testing.T) {
	hit := func(d float64) float64 {
		w := arena(t, []string{"hail"}, []string{"cinder"})
		me, foe := w.Heroes[0], w.Heroes[1]
		me.Move.Place(foe.Pos().Add(Vec{Y: d}))
		hp := foe.HP
		cast(t, w, 0, 0, foe.Pos(), 0)
		run(w, 1)
		return hp - foe.HP
	}
	if near, far := hit(1.5), hit(7); near <= 0 || far < near*1.2 {
		t.Errorf("%.0f from close by, %.0f from afar", near, far)
	}
	// Off a wall and back into somebody standing behind the thrower.
	w := arena(t, []string{"hail"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	at := me.Pos()
	for w.Grid.Fits(0, at.Add(Vec{X: -0.1})) {
		at.X -= 0.1
	}
	at.X++
	me.Move.Place(at)
	foe.Move.Place(at.Add(Vec{X: 3}))
	hp := foe.HP
	cast(t, w, 0, 0, at.Add(Vec{X: -3}), 0)
	run(w, 1.2)
	if foe.HP >= hp {
		t.Error("it didn't bounce back")
	}
}

func TestColdFrontAndIce(t *testing.T) {
	w := arena(t, []string{"hail"}, []string{"cinder"})
	learn(w, 0, 0)
	me, foe := w.Heroes[0], w.Heroes[1]
	me.Move.Place(Vec{X: 8, Y: 40.5})
	foe.Move.Place(w.Grid.Nearest(1, Vec{X: 12, Y: 40.5}))
	if w.Grid.Sees(me.Pos(), foe.Pos()) {
		t.Fatal("no wall between them")
	}
	hp := foe.HP
	cast(t, w, 0, 3, foe.Pos(), 0)
	run(w, 3)
	if foe.HP >= hp || len(w.Shots) != 0 {
		t.Errorf("health %.0f of %.0f, %d still flying", foe.HP, hp, len(w.Shots))
	}
	// Ice stays where the slide began.
	foe.Move.Place(me.Pos().Add(Vec{X: -1.2}))
	at := me.Pos()
	cast(t, w, 0, 2, at.Add(Vec{Y: 4}), 0) // away from it
	run(w, 1)
	if me.Pos().Dist(at) < 3 || foe.eff.speed >= 1 || len(w.Fields) != 1 {
		t.Errorf("slid %.1f, enemy's speed %.2f, %d fields", me.Pos().Dist(at), foe.eff.speed, len(w.Fields))
	}
	run(w, 3)
	if len(w.Fields) != 0 {
		t.Error("the ice doesn't melt")
	}
}

func TestReachAndSplash(t *testing.T) {
	w := arena(t, []string{"hail"}, []string{"cinder", "wick"})
	learn(w, 0, 1)
	me, foe, other := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	r := w.reach(me, foe)
	cast(t, w, 0, 1, me.Pos(), 0)
	if got := w.reach(me, foe) - r; math.Abs(got-1.5) > 1e-9 {
		t.Errorf("reaches %.1f further", got)
	}
	a, b := foe.HP, other.HP
	w.strike(me, foe, 50)
	if foe.HP >= a || other.HP != b {
		t.Error("splashes without Shatter")
	}
	cast(t, w, 0, 3, me.Pos(), 0)
	w.strike(me, foe, 50)
	if other.HP >= b {
		t.Error("doesn't splash")
	}
}

func TestSleepAndWaking(t *testing.T) {
	w := arena(t, []string{"lark", "wick"}, []string{"cinder"})
	foe := w.Heroes[2]
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 0.9)
	if foe.Flags()&FlagSleep == 0 || w.Cast(2, 0, Vec{}, 0) != Busy || foe.Hold() <= 0 {
		t.Fatal("not asleep")
	}
	w.damage(w.Heroes[1], foe, 1, basic)
	run(w, w.Dt)
	if foe.Flags()&FlagSleep != 0 || foe.eff.stun {
		t.Error("still asleep")
	}
}

func TestRiseAndShine(t *testing.T) {
	w := arena(t, []string{"lark", "wick"}, []string{"basalt"})
	friend, foe := w.Heroes[1], w.Heroes[2]
	friend.HP = 200
	friend.Hero.Ready[1] = 6
	w.apply(foe, friend, w.Data.Heroes[foe.Type].Abilities[2].Foe, 1, 4, foe.Pos())
	w.apply(foe, friend, w.Data.Heroes[foe.Type].Abilities[0].Foe, 1, 2, foe.Pos())
	hp := friend.HP
	if !friend.eff.stun || friend.eff.speed >= 1 {
		t.Fatal("nothing to end")
	}
	cast(t, w, 0, 1, friend.Pos(), friend.ID)
	run(w, 0.2)
	if friend.eff.stun || friend.eff.speed < 1 || friend.HP < hp+100 {
		t.Errorf("stunned %v, speed %.2f, health %.0f after %.0f", friend.eff.stun, friend.eff.speed, friend.HP, hp)
	}
	if r := friend.Hero.Ready[1]; r > 4.6 {
		t.Errorf("still waits %.1f", r)
	}
}

func TestChangePlaces(t *testing.T) {
	w := arena(t, []string{"lark", "wick"}, []string{"basalt"})
	me, friend := w.Heroes[0], w.Heroes[1]
	me.Move.Place(friend.Pos().Add(Vec{Y: 5}))
	a, b := me.Pos(), friend.Pos()
	cast(t, w, 0, 2, friend.Pos(), friend.ID)
	run(w, w.Dt)
	if me.Pos().Dist(b) > 0.1 || friend.Pos().Dist(a) > 0.1 {
		t.Errorf("at %v and %v, from %v and %v", me.Pos(), friend.Pos(), a, b)
	}
}

func TestDaybreakReachesEverybody(t *testing.T) {
	w := arena(t, []string{"lark", "wick"}, []string{"basalt"})
	learn(w, 0, 0)
	friend := w.Heroes[1]
	friend.Move.Place(w.SpawnPoint(0, 1).Add(Vec{Y: -8}))
	friend.HP = 100
	w.Heroes[2].HP = 100
	cast(t, w, 0, 3, Vec{}, 0)
	run(w, 0.6)
	if friend.HP < 290 || w.Heroes[2].HP > 110 {
		t.Errorf("friend %.0f, enemy %.0f", friend.HP, w.Heroes[2].HP)
	}
}
