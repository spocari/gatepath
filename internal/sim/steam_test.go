package sim

import (
	"math"
	"testing"

	"gatepath/internal/nav"
)

// What hits Kettle under pressure comes back at the end, up to a limit.
func TestHeadOfSteam(t *testing.T) {
	blow := func(hit float64) (took float64, w *World) {
		w = arena(t, []string{"kettle"}, []string{"cinder", "wick"})
		me, foe, far := w.Heroes[0], w.Heroes[1], w.Heroes[2]
		me.Move.Place(foe.Pos().Add(Vec{Y: 1.5}))
		far.Move.Place(foe.Pos().Add(Vec{Y: -4}))
		cast(t, w, 0, 1, me.Pos(), 0)
		if me.Flags()&FlagFuse == 0 {
			t.Error("nothing shows it")
		}
		w.damage(foe, me, hit, basic)
		hp, other := foe.HP, far.HP
		run(w, 3.8)
		if foe.HP < hp {
			t.Error("it went off early")
		}
		run(w, 0.4)
		if far.HP < other {
			t.Error("it reached too far")
		}
		return hp - foe.HP, w
	}
	none, _ := blow(0)
	some, _ := blow(150)
	lots, w := blow(900)
	c := w.Data.Heroes[w.Data.Hero("kettle")].Abilities[1].Caster[0]
	ward := 100 / (100 + w.Heroes[1].Stats.Ward)
	if none < c.Fuse*ward-5 || none > c.Fuse*ward+5 {
		t.Errorf("%.0f with nothing stored", none)
	}
	if some < none+20 || lots < some+20 || lots > c.Cap*ward+1 {
		t.Errorf("%.0f, %.0f and %.0f, at most %.0f", none, some, lots, c.Cap*ward)
	}
}

// Damage a shield takes is stored too, and dying lets nothing off.
func TestSteamDiesWithIt(t *testing.T) {
	w := arena(t, []string{"kettle"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	me.Move.Place(foe.Pos().Add(Vec{Y: 1.5}))
	cast(t, w, 0, 1, me.Pos(), 0)
	w.damage(foe, me, 1e5, basic)
	hp := foe.HP
	run(w, 5)
	if me.Alive || foe.HP < hp {
		t.Errorf("alive %v, enemy lost %.0f", me.Alive, hp-foe.HP)
	}
}

func TestCowcatcher(t *testing.T) {
	w := arena(t, []string{"kettle"}, []string{"cinder", "wick"})
	me, a, b := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	a.Move.Place(me.Pos().Add(Vec{Y: -1.5}))
	b.Move.Place(me.Pos().Add(Vec{Y: -3}))
	from, hp := me.Pos(), a.HP
	cast(t, w, 0, 2, from.Add(Vec{Y: -5}), 0)
	run(w, 0.45)
	b.Hero.Order = nav.Order{Kind: nav.Dir, At: Vec{X: 1}}
	if a.Hold() >= 0 || w.Cast(1, 0, from, 0) != Busy {
		t.Error("it can still act on the way")
	}
	run(w, 0.8)
	if d := me.Pos().Dist(from); d < 4.5 {
		t.Fatalf("went %.1f", d)
	}
	for _, v := range []*Unit{a, b} {
		if d := v.Pos().Dist(me.Pos()); d > 3 || v.Pos().Y > from.Y-3.5 {
			t.Errorf("%.1f away at %v", d, v.Pos())
		}
		if v.hauler != 0 || !w.Grid.Fits(1, v.Pos()) {
			t.Error("not put down")
		}
	}
	if d := math.Abs(b.Pos().X - from.X); d > 2.5 { // it walks on once it is down
		t.Errorf("walked %.1f aside on the way", d)
	}
	if a.HP >= hp {
		t.Error("not hurt")
	}
}

// Nobody is carried through what stops them.
func TestCarryStopsAtGates(t *testing.T) {
	w := arena(t, []string{"kettle"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	gate := w.Map.Gatepaths[0].Gate // team 0's own: open to Kettle, shut to the enemy
	x := float64(gate[0]+gate[2]+1) / 2
	me.Move.Place(Vec{X: x, Y: float64(gate[1]) - 3})
	foe.Move.Place(Vec{X: x, Y: float64(gate[1]) - 1.5})
	cast(t, w, 0, 2, Vec{X: x, Y: float64(gate[3]) + 4}, 0)
	run(w, 1)
	if foe.Pos().Y > float64(gate[1]) || !w.Grid.Fits(1, foe.Pos()) {
		t.Errorf("carried to %v past a shut gate at %v", foe.Pos(), gate)
	}
	if me.Pos().Y < float64(gate[1]) {
		t.Errorf("stopped at its own gate: %v", me.Pos())
	}
}

// Whoever carries can die on the way.
func TestCarrierDies(t *testing.T) {
	w := arena(t, []string{"gimbal", "wick"}, []string{"cinder"})
	me, friend := w.Heroes[0], w.Heroes[1]
	friend.Move.Place(me.Pos().Add(Vec{X: 0.8}))
	cast(t, w, 0, 2, me.Pos().Add(Vec{Y: -6}), 0)
	run(w, 0.4)
	if friend.hauler != me.ID {
		t.Fatal("not taken along")
	}
	w.kill(nil, me)
	run(w, 0.1)
	if friend.hauler != 0 || friend.Hold() != 0 || !w.Grid.Fits(0, friend.Pos()) {
		t.Errorf("left hanging at %v", friend.Pos())
	}
}

func TestHotRivet(t *testing.T) {
	w := arena(t, []string{"rivet"}, []string{"cinder", "wick"})
	me, foe, by := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	me.Move.Place(foe.Pos().Add(Vec{Y: 4}))
	by.Move.Place(foe.Pos().Add(Vec{X: 1.2}))
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 0.8)
	hp, other := foe.HP, by.HP
	if foe.HP >= foe.Stats.Health || by.HP < by.Stats.Health || foe.Flags()&FlagFuse == 0 {
		t.Fatalf("health %.0f and %.0f", foe.HP, by.HP)
	}
	run(w, 1.2)
	if foe.HP > hp-50 || by.HP > other-50 {
		t.Errorf("it took %.0f and %.0f", hp-foe.HP, other-by.HP)
	}
	// Ending what is harmful takes it out.
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 0.8)
	w.end(foe, (*Buff).harmful)
	hp = foe.HP
	run(w, 1.5)
	if foe.HP < hp {
		t.Error("it went off after all")
	}
}

func TestWindUp(t *testing.T) {
	w := arena(t, []string{"rivet"}, []string{"basalt"})
	me, foe := w.Heroes[0], w.Heroes[1]
	w.strike(me, foe, 1)
	if me.eff.attackSpeed != 1 {
		t.Error("winds up without the spell")
	}
	cast(t, w, 0, 1, me.Pos(), 0)
	c := me.Hero.Kit.Abilities[1].Caster[0]
	w.strike(me, foe, 1)
	if got, want := me.eff.attackSpeed, 1+c.AttackSpeed+c.Wind; math.Abs(got-want) > 1e-9 {
		t.Errorf("%.2f after a hit, not %.2f", got, want)
	}
	for range 20 {
		w.strike(me, foe, 1)
	}
	w.sum(me)
	if got := me.eff.attackSpeed; math.Abs(got-1-c.Cap) > 1e-9 {
		t.Errorf("%.2f after many, not %.2f", got, 1+c.Cap)
	}
	run(w, c.Dur+0.1)
	if me.eff.attackSpeed != 1 {
		t.Error("it never runs down")
	}
}

func TestKickback(t *testing.T) {
	w := arena(t, []string{"rivet"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	me.Move.Place(foe.Pos().Add(Vec{Y: 1.5}))
	from, hp := me.Pos(), foe.HP
	cast(t, w, 0, 2, foe.Pos(), 0)
	run(w, 0.6)
	if d := me.Pos().Sub(from); d.Y < 4 || foe.HP >= hp {
		t.Errorf("moved %v, enemy lost %.0f", d, hp-foe.HP)
	}
	w.apply(foe, me, w.Data.Heroes[w.Data.Hero("sorrel")].Abilities[0].Foe, 1, 2, foe.Pos())
	me.eff.root = true
	me.Hero.Ready[2] = 0
	if w.Cast(0, 2, foe.Pos(), 0) != Busy {
		t.Error("it moves while rooted")
	}
}

// What a hero builds fights and heals in its name, and grows with it.
func TestMachines(t *testing.T) {
	w := arena(t, []string{"gimbal", "wick"}, []string{"cinder"})
	me, friend, foe := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	find := func(id string) *Unit {
		for _, u := range w.Units {
			if u.Owner == me.ID && u.Alive && w.Data.Units[u.Type].ID == id {
				return u
			}
		}
		return nil
	}
	cast(t, w, 0, 0, foe.Pos(), 0)
	run(w, 0.3)
	gun, hp := find("popgun"), foe.HP
	if gun == nil || foe.HP >= foe.Stats.Health {
		t.Fatal("no gun, or it hurt nobody")
	}
	if gun.Stats.Health != w.Data.Units[gun.Type].Health {
		t.Errorf("health %.0f at level 1", gun.Stats.Health)
	}
	run(w, 3)
	if foe.HP >= hp || me.Hero.Score.Damage <= 0 {
		t.Errorf("it shoots at nobody; its hero did %.0f", me.Hero.Score.Damage)
	}
	run(w, 4)
	if find("popgun") != nil {
		t.Error("it stays for good")
	}

	foe.Move.Place(w.SpawnPoint(1, 0))
	friend.Move.Place(me.Pos().Add(Vec{X: 1}))
	friend.HP = 100
	cast(t, w, 0, 1, friend.Pos(), 0)
	run(w, 0.3)
	once := friend.HP
	first, mend := me.Hero.Kit.Abilities[1].Friend[0].Heal, w.Data.Units[w.Data.Unit("pump")].Mend
	if once < 100+first || find("pump") == nil {
		t.Fatalf("healed to %.0f", once)
	}
	run(w, 3)
	if friend.HP < once+mend*2.9 || me.Hero.Score.Healing < first+mend*2.9 {
		t.Errorf("healed from %.0f to %.0f, %.0f of it Gimbal's", once, friend.HP, me.Hero.Score.Healing)
	}
	w.damage(foe, find("pump"), 1e4, basic)
	run(w, 0.1)
	hp = friend.HP
	run(w, 1)
	if friend.HP > hp+friend.Stats.Regen*1.2 {
		t.Error("a broken pump heals")
	}

	me.Hero.Level = 11
	w.restat(me)
	learn(w, 0, 0)
	cast(t, w, 0, 3, me.Pos(), 0)
	run(w, 0.6)
	if u := find("automaton"); u == nil || u.Stats.Health < w.Data.Units[u.Type].Health*1.4 {
		t.Error("no automaton, or a weak one")
	}
}

func TestCastOff(t *testing.T) {
	w := arena(t, []string{"gimbal", "wick", "cinder"}, []string{"basalt"})
	me, near, far := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	near.Move.Place(me.Pos().Add(Vec{X: 1}))
	far.Move.Place(me.Pos().Add(Vec{X: 4}))
	from, stays := me.Pos(), far.Pos()
	cast(t, w, 0, 2, from.Add(Vec{Y: -5}), 0)
	run(w, 1.2)
	if near.Pos().Dist(me.Pos()) > 2 || me.Pos().Dist(from) < 4 || far.Pos() != stays {
		t.Errorf("at %v, %v and %v", me.Pos(), near.Pos(), far.Pos())
	}
	if near.Shield() < 60 || me.Shield() < 60 || far.Shield() > 0 {
		t.Errorf("shields %.0f, %.0f and %.0f", me.Shield(), near.Shield(), far.Shield())
	}
}
