package sim

import (
	"math"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

func kindOf(t *testing.T, w *World, id string) int {
	t.Helper()
	for i := range w.Data.Pickups {
		if w.Data.Pickups[i].ID == id {
			return i
		}
	}
	t.Fatalf("no pickup %q", id)
	return -1
}

func give(t *testing.T, w *World, seat int, id string) *data.Pickup {
	t.Helper()
	k := kindOf(t, w, id)
	w.Heroes[seat].Hero.Held = k
	return &w.Data.Pickups[k]
}

func TestPickupsAppear(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	r := w.Data.Rules.Pickups
	if es := run(w, r.First-1); count(es, EvLaid) != 0 || w.Spots[0].Kind != -1 {
		t.Error("too early")
	}
	last := -1
	for range 6 {
		if n := count(run(w, 2), EvLaid); n != 1 {
			t.Fatalf("laid %d times", n)
		}
		k := w.Spots[0].Kind
		if k < 0 || k == last {
			t.Errorf("laid %d after %d", k, last)
		}
		for _, s := range w.Spots {
			if s.Kind != k || s.Known != [2]int{k, k} {
				t.Errorf("%+v, not %d everywhere", s, k)
			}
		}
		last = k
		if n := count(run(w, r.Every-2), EvLaid); n != 0 {
			t.Error("laid again too early")
		}
	}
}

// standing is a match with a hero of each team far apart, seat 0's on a spot
// with something to take, which it has just begun to.
func standing(t *testing.T) (w *World, me, foe *Unit) {
	w = arena(t, []string{"cinder", "wick"}, []string{"basalt"})
	me, foe = w.Heroes[0], w.Heroes[2]
	w.Heroes[1].Move.Place(w.SpawnPoint(0, 1))
	foe.Move.Place(w.SpawnPoint(1, 0))
	w.Spots[0].Kind = 0
	me.Move.Place(w.Spots[0].Pos)
	run(w, 1)
	if w.Taking(me) <= 0 || me.Flags()&FlagTake == 0 {
		t.Fatal("it doesn't begin")
	}
	return w, me, foe
}

func TestTakePickup(t *testing.T) {
	w, me, _ := standing(t)
	take := w.Data.Rules.Pickups.Take
	run(w, take-1.2)
	if me.Hero.Held != -1 {
		t.Error("taken too early")
	}
	if es := run(w, 0.4); count(es, EvTook) != 1 || me.Hero.Held != 0 || w.Spots[0].Kind != -1 {
		t.Errorf("not taken: %+v, holds %d", w.Spots[0], me.Hero.Held)
	}
	// Only one at a time.
	w.Spots[0].Kind = 1
	run(w, take+1)
	if me.Hero.Held != 0 || w.Spots[0].Kind != 1 || w.Taking(me) != 0 {
		t.Error("took a second one")
	}
	// Dying loses it.
	w.damage(nil, me, 1e6, basic)
	if me.Hero.Held != -1 {
		t.Error("held by the dead")
	}
}

func TestTakingBreaksOff(t *testing.T) {
	for name, stop := range map[string]func(w *World, me, foe *Unit){
		"damage": func(w *World, me, foe *Unit) { w.damage(foe, me, 1, basic) },
		"a shield hit": func(w *World, me, foe *Unit) {
			w.apply(me, me, []data.Effect{{Shield: 500, Dur: 9}}, 1, 9, me.Pos())
			w.damage(foe, me, 1, spell)
		},
		"walking": func(w *World, me, foe *Unit) {
			me.Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{Y: 1}}
			run(w, w.Dt)
			me.Hero.Order = nav.Order{Kind: nav.Stop}
		},
		"casting": func(w *World, me, foe *Unit) { cast(t, w, 0, 0, foe.Pos(), 0) },
		"a stun": func(w *World, me, foe *Unit) {
			w.apply(foe, me, []data.Effect{{Stun: true, Dur: 0.1}}, 1, 4, foe.Pos())
		},
		"a return to spawn": func(w *World, me, foe *Unit) { me.Hero.Order = nav.Order{Kind: nav.Home, Target: 1} },
		"hiding":            func(w *World, me, foe *Unit) { w.apply(me, me, []data.Effect{{Hide: true, Dur: 1}}, 1, 4, me.Pos()) },
	} {
		w, me, foe := standing(t)
		stop(w, me, foe)
		run(w, 2*w.Dt)
		if got := w.Taking(me); got > 0.1 {
			t.Errorf("%s doesn't break it off: %.0f%%", name, got*100)
		}
		run(w, w.Data.Rules.Pickups.Take-1)
		if me.Hero.Held >= 0 {
			t.Errorf("%s: taken all the same", name)
		}
	}
}

// Two at one spot: the first to be done has it.
func TestPickupGoesToOne(t *testing.T) {
	w, me, foe := standing(t)
	foe.Move.Place(w.Spots[0].Pos)
	me.Stats.Damage, foe.Stats.Damage = 0, 0
	run(w, w.Data.Rules.Pickups.Take+1)
	if me.Hero.Held != 0 || foe.Hero.Held != -1 {
		t.Errorf("held: %d and %d", me.Hero.Held, foe.Hero.Held)
	}
}

func TestPickupIsCastOnce(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me := w.Heroes[0]
	if r := w.Cast(0, HeldSlot, me.Pos(), 0); r != NoSuch {
		t.Errorf("without one: %q", r)
	}
	give(t, w, 0, "quickhands")
	ready := me.Hero.Ready
	if r := w.Cast(0, HeldSlot, me.Pos(), 0); r != OK {
		t.Fatal(r)
	}
	if math.Abs(me.eff.attackSpeed-1.5) > 1e-9 || me.Hero.Held != -1 || me.Hero.Ready != ready {
		t.Errorf("attack speed %g, holds %d, cooldowns %v", me.eff.attackSpeed, me.Hero.Held, me.Hero.Ready)
	}
	if r := w.Cast(0, HeldSlot, me.Pos(), 0); r != NoSuch {
		t.Errorf("a second time: %q", r)
	}
	// Another beside it adds to it and doesn't take its place.
	give(t, w, 0, "spellsurge")
	w.Cast(0, HeldSlot, me.Pos(), 0)
	if me.eff.attackSpeed != 1.5 || me.eff.spellPower != 1.5 {
		t.Errorf("both: %+v", me.eff)
	}
}

func TestSpellPower(t *testing.T) {
	hurt := func(boost bool) float64 {
		w := arena(t, []string{"cinder"}, []string{"basalt"})
		me, foe := w.Heroes[0], w.Heroes[1]
		foe.Stats.Regen = 0
		if boost {
			give(t, w, 0, "spellsurge")
			w.Cast(0, HeldSlot, me.Pos(), 0)
		}
		was := foe.HP
		cast(t, w, 0, 0, foe.Pos(), 0)
		run(w, 0.8)
		return was - foe.HP
	}
	if a, b := hurt(false), hurt(true); a <= 0 || math.Abs(b/a-1.5) > 0.02 {
		t.Errorf("%.1f, then %.1f with half as much again", a, b)
	}
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	give(t, w, 0, "spellsurge")
	w.Cast(0, HeldSlot, Vec{}, 0)
	was := w.Heroes[1].HP
	w.damage(w.Heroes[0], w.Heroes[1], 100, basic)
	if got := was - w.Heroes[1].HP; got > 100 {
		t.Errorf("a basic attack does %.0f of 100", got)
	}
}

func TestHealingWard(t *testing.T) {
	w := arena(t, []string{"cinder", "wick"}, []string{"basalt"})
	me, friend, foe := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	foe.Move.Place(w.SpawnPoint(1, 0))
	for _, u := range []*Unit{me, friend} {
		u.HP, u.Stats.Regen = 100, 0
	}
	p := give(t, w, 0, "healingward")
	w.Cast(0, HeldSlot, me.Pos(), 0)
	me.Move.Place(me.Pos().Add(Vec{Y: 10})) // it stays where it was put
	run(w, 12)
	if want := 100 + float64(p.Pulses)*p.Friend[0].Heal; friend.HP < want-1 {
		t.Errorf("a friend beside it has %.0f, not %.0f", friend.HP, want)
	}
	if len(w.Fields) != 0 {
		t.Error("it never ends")
	}
}

func TestEscape(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me, foe := w.Heroes[0], w.Heroes[1]
	p := give(t, w, 0, "escape")
	w.Cast(0, HeldSlot, me.Pos(), 0)
	w.damage(foe, me, 10, basic) // which doesn't stop it, unlike an ordinary return
	run(w, p.Windup+0.1)
	if d := me.Pos().Dist(w.SpawnPoint(0, 0)); d > 0.01 {
		t.Errorf("%.1f from spawn", d)
	}
}

func summoned(w *World, seat int) (out []*Unit) {
	for _, u := range w.Units {
		if u.Owner == w.Heroes[seat].ID {
			out = append(out, u)
		}
	}
	return out
}

func TestTurret(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me, foe := w.Heroes[0], w.Heroes[1]
	p := give(t, w, 0, "turret")
	w.Cast(0, HeldSlot, me.Pos(), 0)
	run(w, 0.4)
	us := summoned(w, 0)
	if len(us) != 1 || us[0].Kind != Turret || us[0].Team != 0 {
		t.Fatalf("%d summoned", len(us))
	}
	me.Move.Place(w.SpawnPoint(0, 0))
	at, was := us[0].Pos(), foe.HP
	run(w, 3)
	if foe.HP >= was || us[0].Pos() != at {
		t.Errorf("health %.0f, was %.0f; it stands at %v, was at %v", foe.HP, was, us[0].Pos(), at)
	}
	// What it kills is its hero's.
	foe.HP = 1
	run(w, 2)
	if foe.Alive || me.Hero.Score.Kills != 1 {
		t.Errorf("alive %v, %d kills", foe.Alive, me.Hero.Score.Kills)
	}
	// Seen by the enemy only where they see.
	if us[0].Seen[1] && !w.TeamSees(1, at) && us[0].revealed[1] <= 0 {
		t.Error("the enemy sees it from afar")
	}
	xp := foe.Hero.XPAll
	run(w, p.Summon.Life)
	if len(summoned(w, 0)) != 0 {
		t.Error("it stays for good")
	}
	if got := foe.Hero.XPAll - xp; got > w.Data.Rules.XPPassive*p.Summon.Life+1 {
		t.Errorf("its end paid the enemy %.0f", got)
	}
}

func TestGolem(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	me, foe := w.Heroes[0], w.Heroes[1]
	home := foe.Pos()
	foe.Move.Place(w.SpawnPoint(1, 0))
	give(t, w, 0, "golem")
	w.Cast(0, HeldSlot, me.Pos(), 0)
	run(w, 0.4)
	us := summoned(w, 0)
	if len(us) != 1 || us[0].Kind != Creep {
		t.Fatalf("%d summoned", len(us))
	}
	me.Hero.Order = nav.Order{Kind: nav.Point, At: Vec{X: 8, Y: 48}}
	run(w, 5)
	if d := us[0].Pos().Dist(me.Pos()); d > 2.5 {
		t.Errorf("%.1f behind its hero", d)
	}
	me.Move.Place(home.Add(Vec{Y: 3}))
	me.Hero.Order = nav.Order{Kind: nav.Stop}
	us[0].Move.Place(me.Pos())
	foe.Move.Place(home)
	was := foe.HP
	run(w, 4)
	if foe.HP >= was {
		t.Error("it doesn't fight")
	}
}
