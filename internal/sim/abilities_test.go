package sim

import (
	"math"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

func cast(t *testing.T, w *World, seat, slot int, at Vec, on uint16) {
	t.Helper()
	w.Heroes[seat].Hero.Ready[slot] = 0
	if r := w.Cast(seat, slot, at, on); r != OK {
		t.Fatalf("seat %d slot %d: %s", seat, slot, r)
	}
}

func learn(w *World, seat, ult int) {
	u := w.Heroes[seat]
	u.Hero.Ult = ult
	u.Hero.Kit.Abilities[3] = w.Data.Heroes[u.Type].Ultimates[ult].Ability.Clone()
}

func TestPullBringsToTheFeet(t *testing.T) {
	w := arena(t, []string{"tarn"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	cast(t, w, 0, 0, foe.Pos(), 0)
	far := false
	for range 40 {
		run(w, w.Dt)
		far = far || foe.Hold() < 0
	}
	if !far {
		t.Error("the client wasn't told the hero is being carried")
	}
	if d := me.Pos().Dist(foe.Pos()); d > 1.4 || d < 0.7 {
		t.Errorf("ended %.2f away", d)
	}
}

func TestSweepPushes(t *testing.T) {
	w := arena(t, []string{"tarn"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	me.Move.Place(foe.Pos().Add(Vec{Y: 1.5}))
	was := foe.Pos()
	cast(t, w, 0, 2, foe.Pos(), 0)
	run(w, 1)
	if d := foe.Pos().Dist(was); d < 1.5 {
		t.Errorf("moved %.2f", d)
	}
}

func TestThorns(t *testing.T) {
	w := arena(t, []string{"tarn"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	cast(t, w, 0, 1, me.Pos(), 0)
	was := foe.HP
	w.damage(foe, me, 100, basic)
	if want := 50 * 100 / (100 + foe.Stats.Ward); math.Abs(was-foe.HP-want) > 0.01 {
		t.Errorf("took %.1f back, not %.1f", was-foe.HP, want)
	}
	was = foe.HP
	w.damage(foe, me, 100, spell)
	if foe.HP != was {
		t.Error("a spell came back too")
	}
	// Two of them don't go on for ever.
	w = arena(t, []string{"tarn"}, []string{"tarn"})
	cast(t, w, 0, 1, Vec{}, 0)
	cast(t, w, 1, 1, Vec{}, 0)
	w.damage(w.Heroes[0], w.Heroes[1], 100, basic)
}

func TestUndyingAndRebirth(t *testing.T) {
	w := arena(t, []string{"tarn", "sorrel", "wick"}, []string{"cinder"})
	tarn, wick, foe := w.Heroes[0], w.Heroes[2], w.Heroes[3]
	learn(w, 0, 1)
	learn(w, 1, 1)
	cast(t, w, 0, 3, tarn.Pos(), 0)
	w.damage(foe, tarn, 1e5, spell)
	if !tarn.Alive || tarn.HP != 1 {
		t.Errorf("undying: alive %v with %.0f", tarn.Alive, tarn.HP)
	}
	cast(t, w, 1, 3, w.Heroes[1].Pos(), 0)
	es := run(w, 0.4)
	w.damage(foe, wick, 1e5, spell)
	if !wick.Alive || math.Abs(wick.HP-0.4*wick.Stats.Health) > 1 {
		t.Errorf("rebirth: alive %v with %.0f of %.0f", wick.Alive, wick.HP, wick.Stats.Health)
	}
	if count(es, EvSaved) != 0 || count(w.Events, EvSaved) != 1 {
		t.Error("nobody was told once")
	}
	w.damage(foe, wick, 1e5, spell)
	if wick.Alive {
		t.Error("reborn twice")
	}
	run(w, 5.2)
	w.damage(foe, tarn, 1e5, spell)
	if tarn.Alive {
		t.Error("undying for good")
	}
}

func TestCrescentComesBack(t *testing.T) {
	w := arena(t, []string{"gloam"}, []string{"wick"})
	foe := w.Heroes[1]
	cast(t, w, 0, 0, foe.Pos(), 0)
	hits := count(run(w, 2.5), EvHit)
	if hits != 2 {
		t.Errorf("%d hits", hits)
	}
	if len(w.Shots) != 0 {
		t.Error("the blade is still out")
	}
}

func TestLastLight(t *testing.T) {
	hit := func(share float64) float64 {
		w := arena(t, []string{"gloam"}, []string{"wick"})
		foe := w.Heroes[1]
		w.Heroes[0].Move.Place(foe.Pos().Add(Vec{Y: 1.5}))
		foe.HP *= share
		was := foe.HP
		cast(t, w, 0, 1, foe.Pos(), foe.ID)
		run(w, 0.2)
		return was - foe.HP
	}
	if a, b := hit(1), hit(0.4); b < a+30 {
		t.Errorf("%.0f to the healthy, %.0f to the hurt", a, b)
	}
}

func TestHiding(t *testing.T) {
	w := arena(t, []string{"gloam"}, []string{"wick"})
	me, foe := w.Heroes[0], w.Heroes[1]
	run(w, 0.2)
	if !me.Seen[1] {
		t.Fatal("not in sight to begin with")
	}
	cast(t, w, 0, 2, me.Pos(), 0)
	run(w, 0.2)
	if me.Seen[1] || w.CanTarget(foe, me) || me.Flags()&FlagHide == 0 {
		t.Error("still seen")
	}
	at := me.Pos()
	me.Move.Place(foe.Pos().Add(Vec{Y: 1.2}))
	run(w, 0.2)
	if !me.Seen[1] {
		t.Error("not noticed close by")
	}
	me.Move.Place(at)
	run(w, 0.2)
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 0.2)
	if !me.Seen[1] {
		t.Error("casting didn't give it away")
	}
	if me.eff.speed <= 1 {
		t.Error("the haste went with the hiding")
	}
}

func TestSilence(t *testing.T) {
	w := arena(t, []string{"gloam"}, []string{"wick"})
	learn(w, 0, 0)
	foe := w.Heroes[1]
	cast(t, w, 0, 3, foe.Pos(), 0)
	run(w, 1)
	if r := w.Cast(1, 0, Vec{}, 0); r != Busy {
		t.Errorf("cast while silenced: %q", r)
	}
	foe.Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{Y: -1}}
	at := foe.Pos()
	run(w, 0.3)
	if foe.Pos() == at {
		t.Error("can't walk either")
	}
	run(w, 2)
	if r := w.Cast(1, 0, Vec{}, 0); r != OK {
		t.Errorf("silenced for good: %q", r)
	}
}

func TestPollenHops(t *testing.T) {
	w := arena(t, []string{"sorrel", "wick", "basalt"}, []string{"cinder"})
	for _, u := range w.Heroes[:3] {
		u.HP = 300
	}
	cast(t, w, 0, 0, w.Heroes[1].Pos(), w.Heroes[1].ID)
	es := run(w, 0.3)
	if n := count(es, EvLink); n != 3 {
		t.Errorf("reached %d", n)
	}
	for i, u := range w.Heroes[:3] {
		if u.HP < 360 {
			t.Errorf("ally %d is at %.0f", i, u.HP)
		}
	}
	foe := w.Heroes[3]
	was := foe.HP
	cast(t, w, 0, 0, foe.Pos(), foe.ID)
	run(w, 0.3)
	if foe.HP >= was {
		t.Error("didn't sting")
	}
}

func TestSnare(t *testing.T) {
	w := arena(t, []string{"sorrel"}, []string{"cinder"})
	foe := w.Heroes[1]
	at := foe.Pos().Add(Vec{Y: 1.5})
	cast(t, w, 0, 1, at, 0)
	run(w, 1.5)
	if len(w.Fields) != 1 || !w.Fields[0].Trap() {
		t.Fatal("no trap waiting")
	}
	foe.Hero.Order = nav.Order{Kind: nav.Point, At: at}
	es := run(w, 1)
	if len(w.Fields) != 0 || count(es, EvBlast) != 1 || !foe.eff.root {
		t.Error("it didn't spring")
	}
	cast(t, w, 0, 1, w.Heroes[0].Pos(), 0)
	run(w, 41)
	if len(w.Fields) != 0 {
		t.Error("it lies there for ever")
	}
}

func TestRunnerJoins(t *testing.T) {
	w := arena(t, []string{"sorrel", "wick"}, []string{"cinder"})
	me, friend := w.Heroes[0], w.Heroes[1]
	me.Move.Place(friend.Pos().Add(Vec{Y: 6}))
	cast(t, w, 0, 2, friend.Pos(), friend.ID)
	run(w, 0.6)
	if d := me.Pos().Dist(friend.Pos()); d > 1.2 {
		t.Errorf("%.1f away", d)
	}
	if me.Shield() < 99 || friend.Shield() < 99 {
		t.Error("no shields")
	}
	id := w.SpawnCreep("blade", 0, 0, 0)
	w.Unit(id).Move.Place(me.Pos().Add(Vec{Y: 4}))
	cast(t, w, 0, 2, Vec{}, id)
	if w.Takes(me, w.Unit(id), &data.Ability{Shape: "unit", Friend: []data.Effect{{Heal: 1}}}) {
		t.Error("a creep can be healed")
	}
}
