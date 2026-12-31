// Package bot plays heroes nobody sits at: empty seats, and players who
// lost their connection. A bot gives the same orders a player can and acts
// only on what its team sees.
package bot

import (
	"math"
	"slices"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// Brain plays one seat.
type Brain struct {
	Seat int
	next float64
	home bool
	call sim.Call // the ping it acts on; the last one, if it is over
	till float64  // when it is done with it
	back uint16   // counts its returns to spawn and mountings
	tryT float64  // no other before this
	temper
}

// Think gives the seat's orders, a few times a second.
func (b *Brain) Think(w *sim.World) {
	if b.Seat >= len(w.Heroes) || w.Winner >= 0 {
		return
	}
	u := w.Heroes[b.Seat]
	h := u.Hero
	if w.Warming() {
		at := b.line(w, u)
		if t := w.Mounting(u); t > 0 && t < 1 || t == 0 && u.Pos().Dist(at) < 1 && b.mount(w, u, 0) {
			return // while it has to wait anyway
		}
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: at})
		return
	}
	if len(h.Picks) > 0 {
		n := len(w.Choices(u, h.Picks[0]))
		if n > 0 {
			w.Choose(b.Seat, w.Rand().IntN(n))
		}
	}
	b.boast(w, u)
	if !u.Alive || w.Time < b.next {
		return
	}
	b.next = w.Time + 0.15 + w.Rand().Float64()*0.15

	me := u.Pos()
	health := u.HP / u.Stats.Health
	spawn := w.SpawnPoint(u.Team, b.Seat)

	var foes, friends []*sim.Unit // heroes close by
	var foe *sim.Unit             // the one to fight
	creeps, foeCreeps := 0, 0
	score := math.Inf(1)
	for _, v := range w.Units {
		d := v.Pos().Dist(me)
		if !v.Alive || v == u || d > 11 {
			continue
		}
		switch {
		case v.Team == u.Team && v.Kind == sim.Hero:
			friends = append(friends, v)
		case v.Team == u.Team && v.Kind == sim.Creep && d < 8:
			creeps++
		case v.Team != u.Team && v.Kind == sim.Creep && v.Seen[u.Team] && d < 8:
			foeCreeps++
		case v.Team != u.Team && v.Kind == sim.Hero && v.Seen[u.Team]:
			foes = append(foes, v)
			s := d + v.HP/100
			if v.Flags()&sim.FlagSleep != 0 { // let them lie, if there is somebody else
				s += 8
			}
			if s < score {
				foe, score = v, s
			}
		}
	}

	// Go home hurt, come back whole.
	if health < 0.28 || health < 0.45 && len(foes) > len(friends)+1 {
		b.home = true
	}
	if health > 0.9 {
		b.home = false
	}
	b.use(w, u, friends, foe, health)
	if t := w.Mounting(u); t > 0 && t < 1 && len(foes)+foeCreeps == 0 {
		return // nearly there
	}
	if b.home {
		b.support(w, u, friends)
		if len(foes) > 0 {
			b.save(w, u, friends)
			b.away(w, u, friends, spawn)
			b.cast(w, u, 1, me, foe)
		}
		if at, ok := b.orb(w, u, 5); ok && len(foes) == 0 {
			w.Order(b.Seat, nav.Order{Kind: nav.Point, At: at})
			return
		}
		if b.recall(w, u, spawn, len(foes)+foeCreeps) {
			return
		}
		if me.Dist(spawn) < w.Data.Rules.FountainRadius/2 && b.mount(w, u, len(foes)+foeCreeps) {
			return // while it gets well
		}
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: spawn})
		return
	}
	b.support(w, u, friends)
	b.provoked(w, u, foes)

	danger := func(p sim.Vec) *sim.Unit { // an enemy tower that would shoot at p
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Seen[u.Team] && (v.Kind == sim.Tower || v.Kind == sim.Defender || v.Kind == sim.Turret && v.Stats.Damage > 30) && // a popgun scares nobody
				v.Pos().Dist(p) < v.Stats.Range+v.Size+0.4 {
				return v
			}
		}
		return nil
	}

	// short stops a way that ends under a tower before it, unless there are
	// creeps to take the shots.
	short := func(p sim.Vec, bold bool) sim.Vec {
		if t := danger(p); t != nil && creeps < 2 && !bold {
			back := p.Sub(t.Pos()).Norm().Mul(t.Stats.Range + t.Size + 1)
			return t.Pos().Add(back)
		}
		return p
	}

	call := b.heed(w, u, len(foes))
	if call != nil && call.Kind == sim.Retreat {
		if len(foes) > 0 {
			b.save(w, u, friends)
			b.away(w, u, friends, spawn)
		}
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: b.behind(w, u)})
		return
	}
	if b.baited(w, u, foes, friends) {
		return
	}
	// Asked to attack, with somebody at its side, it dares more.
	bold := call != nil && call.Kind == sim.Attack && health > 0.5 && slices.ContainsFunc(friends, func(v *sim.Unit) bool {
		return v.Pos().Dist(me) < 8
	})
	if call != nil {
		if v := w.Unit(call.On); v != nil && call.Kind == sim.Attack && v.Kind == sim.Hero && slices.Contains(foes, v) {
			foe = v
		}
		if call.Pos.Dist(me) > 7 && (foe == nil || foe.Pos().Dist(me) > 5 && foe.Pos().Dist(call.Pos) > 9) {
			if danger(me) == nil || creeps > 1 || bold {
				if b.farOff(w, u, call.Pos) && b.mount(w, u, len(foes)+foeCreeps) {
					return
				}
				w.Order(b.Seat, nav.Order{Kind: nav.Point, At: short(w.Grid.Nearest(u.Team, call.Pos), bold)})
				return
			}
			call, b.till = nil, 0 // not past a tower, alone
		}
	}

	if foe != nil {
		mine, theirs := u.HP, 0.0
		for _, v := range friends {
			mine += v.HP
		}
		for _, v := range foes {
			theirs += v.HP
		}
		b.save(w, u, friends)
		dare := 0.8
		if call != nil && (bold || call.Kind == sim.Help || call.Kind == sim.Defend) {
			dare = 0.5
		}
		good := mine > theirs*dare || foe.HP < foe.Stats.Health*0.35
		d := foe.Pos().Dist(me)
		b.fight(w, u, foe, d, len(foes))
		if good && d < 9 && (danger(foe.Pos()) == nil || bold || creeps > 1 && health > 0.6) {
			w.Order(b.Seat, nav.Order{Kind: nav.Attack, Target: foe.ID})
			if d > u.Stats.Range+2 && foe.HP < foe.Stats.Health*0.4 {
				b.spring(w, u, foe, friends)
			}
			return
		}
	}

	if at, ok := b.orb(w, u, 8); ok && danger(at) == nil {
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: at})
		return
	}

	if at, ok := b.pickup(w, u, call, len(foes)+foeCreeps); ok && danger(at) == nil {
		if at.Dist(me) > w.Data.Rules.Pickups.Radius*0.6 {
			w.Order(b.Seat, nav.Order{Kind: nav.Point, At: at})
		} else {
			w.Order(b.Seat, nav.Order{Kind: nav.Stop})
		}
		return
	}

	if p := b.stone(w, u, call, len(foes)); p != nil {
		if at, ok := b.launch(w, u, p); ok {
			if at.Dist(me) > w.Data.Rules.Springs.Radius*0.6 {
				w.Order(b.Seat, nav.Order{Kind: nav.Point, At: at})
			} else {
				w.Order(b.Seat, nav.Order{Kind: nav.Stop})
			}
			return
		}
		if p.Pos.Dist(me) > p.Radius*0.6 {
			w.Order(b.Seat, nav.Order{Kind: nav.Point, At: p.Pos})
		} else {
			w.Order(b.Seat, nav.Order{Kind: nav.Stop})
		}
		return
	}

	// Otherwise push a lane: walk with its creeps, hit what they hit.
	lane := b.lane(w, u)
	front, ok := b.front(w, u, lane)
	if !ok {
		front = b.hold(w, u, lane)
	}
	if call != nil {
		front = w.Grid.Nearest(u.Team, call.Pos)
	}
	front = short(front, bold)
	if t := danger(me); t != nil && t.Target == u.ID && health < 0.75 {
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: b.hold(w, u, lane)})
		return
	}
	if b.farOff(w, u, front) && b.mount(w, u, len(foes)+foeCreeps) {
		return
	}
	if creeps > 1 || bold {
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind.Structure() && w.CanTarget(u, v) && v.Pos().Dist(me) < u.Stats.Range+4 && foeCreeps < 3 {
				w.Order(b.Seat, nav.Order{Kind: nav.Attack, Target: v.ID})
				return
			}
		}
	}
	if foeCreeps > 2 {
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind == sim.Creep && v.Seen[u.Team] && v.Pos().Dist(me) < 6 {
				if a := &u.Hero.Kit.Abilities[0]; len(a.Foe) > 0 && (a.Pierce || a.Hops > 0) {
					b.cast(w, u, 0, v.Pos(), v)
				}
				break
			}
		}
	}
	w.Order(b.Seat, nav.Order{Kind: nav.AttackMove, At: front})
}

// recall returns to spawn where nobody is around to stop it, and reports
// whether it is at it.
func (b *Brain) recall(w *sim.World, u *sim.Unit, spawn sim.Vec, near int) bool {
	if w.Returning(u) > 0 {
		return near == 0 // somebody comes: go on on foot
	}
	if near > 0 || w.Time < b.tryT || u.Pos().Dist(spawn) < u.Speed()*w.Data.Rules.RecallTime*1.5 {
		return false
	}
	for _, v := range w.Units { // not under an enemy tower
		if v.Alive && v.Team != u.Team && v.Seen[u.Team] && v.Kind.Structure() && v.Pos().Dist(u.Pos()) < v.Stats.Range+v.Size+1 {
			return false
		}
	}
	b.back++
	b.tryT = w.Time + w.Data.Rules.RecallTime + 3
	w.Order(b.Seat, nav.Order{Kind: nav.Home, Target: b.back})
	return true
}

// farOff reports whether a place is so far that standing still to mount up
// first gets a hero there sooner.
func (b *Brain) farOff(w *sim.World, u *sim.Unit, to sim.Vec) bool {
	r := &w.Data.Rules.Mount
	return u.Pos().Dist(to) > u.Speed()*r.Channel*(1+r.Speed)/r.Speed*1.1
}

// mount mounts up where nobody is around, and reports whether it is at it.
func (b *Brain) mount(w *sim.World, u *sim.Unit, near int) bool {
	if near > 0 || w.Mounting(u) > 0 || w.Fray(u) > 0 || b.tryT != 0 && w.Time < b.tryT { // the clock is below 0 before the match
		return false
	}
	b.back++
	b.tryT = w.Time + w.Data.Rules.Mount.Channel + 3
	w.Order(b.Seat, nav.Order{Kind: nav.Mount, Target: b.back})
	return true
}

// heed is the ping to act on now, or nil. The newest by a team mate counts,
// until its time is up or there is nothing left to do. To have a look, one
// goes, the nearest; for the rest everyone who can does.
func (b *Brain) heed(w *sim.World, u *sim.Unit, foes int) *sim.Call {
	for _, c := range slices.Backward(w.Calls) {
		if c.Team != u.Team || c.Seat == b.Seat {
			continue
		}
		if c.ID <= b.call.ID {
			break // the one it has, or is done with
		}
		d := c.Pos.Dist(u.Pos())
		if c.Kind == sim.Retreat && d > 14 {
			break // meant for others
		}
		wait := 0.4 // nobody reacts at once
		if c.Kind == sim.Look {
			if c.Taken {
				continue
			}
			wait += d * 0.05 // the nearest is the first to answer
		}
		if w.Time-c.At < wait {
			break
		}
		b.call = c
		b.till = w.Time + w.Heed(c.Kind)
		if c.Kind != sim.Retreat {
			b.till += d / max(u.Speed(), 1) * 1.4 // the way there
		}
		w.Answer(b.Seat, c.ID)
		break
	}
	c := &b.call
	if w.Time > b.till {
		return nil
	}
	there := false
	if v := w.Unit(c.On); v != nil && v.Alive && v.Seen[u.Team] {
		c.Pos = v.Pos()
	} else if c.On != 0 && c.Kind == sim.Attack && c.Pos.Dist(u.Pos()) < 7 {
		there = true // gone, or got away
	}
	if v := w.Heroes[c.Seat]; c.Kind == sim.Help && v.Alive && v.Pos().Dist(c.Pos) < 12 {
		c.Pos = v.Pos()
	}
	there = there || (c.Kind == sim.Look || c.Kind == sim.Help) && foes == 0 && c.Pos.Dist(u.Pos()) < 3
	if there { // nothing left to do but look around a little
		b.till = min(b.till, w.Time+2)
	}
	return c
}

// behind is the nearest of its team's structures on the way home, or home.
func (b *Brain) behind(w *sim.World, u *sim.Unit) sim.Vec {
	home := w.SpawnPoint(u.Team, b.Seat)
	best, near := home, math.Inf(1)
	for _, v := range w.Units {
		d := v.Pos().Dist(u.Pos())
		if v.Alive && v.Team == u.Team && v.Kind.Structure() && v.Kind != sim.Turret && d < near && v.Pos().Dist(home)+2 < u.Pos().Dist(home) {
			best, near = v.Pos(), d
		}
	}
	return w.Grid.Nearest(u.Team, best.Lerp(home, min(1, 3/max(best.Dist(home), 0.1))))
}

// fight uses abilities on an enemy hero.
func (b *Brain) fight(w *sim.World, u, foe *sim.Unit, d float64, foes int) {
	for slot := range 4 {
		a := &u.Hero.Kit.Abilities[slot]
		if a.ID == "" || u.Hero.Ready[slot] > 0 || a.Shape == "dash" || a.Join || a.Swap || saves(a) || a.Radius > 100 {
			continue
		}
		if a.Recoil > 0 { // off with it when they are too close, or to finish them
			if d < 2.5 || d < a.Range && foe.HP < foe.Stats.Health*0.2 {
				b.cast(w, u, slot, foe.Pos(), foe)
			}
			continue
		}
		if a.Summon != nil && len(a.Friend) > 0 && u.HP > u.Stats.Health*0.75 {
			continue // support sees to friends
		}
		if a.Catch { // against those who shoot
			if foe.Stats.Shot > 0 && d < foe.Stats.Range+1 {
				b.cast(w, u, slot, u.Pos(), foe)
			}
			continue
		}
		if hides(a) { // to come close unseen, not to waste it in the thick of it
			if d > u.Stats.Range+1.5 && d < 9 && foe.HP < foe.Stats.Health*0.75 {
				b.cast(w, u, slot, u.Pos(), foe)
			}
			continue
		}
		if slot == 3 && foes < 2 && foe.HP > foe.Stats.Health*0.6 {
			continue
		}
		switch a.Shape {
		case "bolt":
			if len(a.Foe) > 0 && d < a.Range*0.9 {
				// Lead the target a little.
				t := d / max(a.Speed, 1)
				at := foe.Pos()
				if foe.Walking {
					at = at.Add(sim.Vec{X: math.Cos(foe.Face), Y: math.Sin(foe.Face)}.Mul(foe.Speed() * t * 0.7))
				}
				if a.Pierce || !catches(a) || clear(w, u, foe, a.Radius) {
					b.cast(w, u, slot, at, foe)
				}
			}
		case "area":
			if d < a.Range {
				at := foe.Pos()
				if len(a.Friend) > 0 {
					at = u.Pos()
				}
				b.cast(w, u, slot, at, foe)
			}
		case "trap": // where they are going, or between us
			if d < a.Range {
				at := foe.Pos().Lerp(u.Pos(), 0.3)
				if foe.Walking {
					at = foe.Pos().Add(sim.Vec{X: math.Cos(foe.Face), Y: math.Sin(foe.Face)}.Mul(1.5))
				}
				b.cast(w, u, slot, at, foe)
			}
		case "unit":
			if len(a.Foe) > 0 && d < a.Range && (a.Foe[0].Missing == 0 || foe.HP < foe.Stats.Health*0.7) {
				b.cast(w, u, slot, foe.Pos(), foe)
			}
		case "around":
			r := max(a.Radius, u.Stats.Range+1)
			if len(a.Foe) > 0 {
				r = a.Radius
			}
			if d < r {
				b.cast(w, u, slot, u.Pos(), foe)
			}
		}
	}
	if a := &u.Hero.Kit.Abilities[2]; a.Leave > 0 {
		if d < 2.8 && foe.Stats.Range < 3 { // slip away from those who have to come close
			b.cast(w, u, 2, u.Pos().Lerp(w.SpawnPoint(u.Team, b.Seat), 0.5), foe)
		}
	} else if a.Shape == "dash" && len(a.Foe) > 0 && d < a.Range && u.HP > u.Stats.Health*0.5 && foe.HP < foe.Stats.Health*0.6 {
		b.cast(w, u, 2, foe.Pos(), foe)
	}
}

// support helps hurt friends.
func (b *Brain) support(w *sim.World, u *sim.Unit, friends []*sim.Unit) {
	if a := &u.Hero.Kit.Abilities[3]; a.Radius > 100 { // it reaches everybody
		n := 0
		for _, v := range w.Heroes {
			if v.Team == u.Team && v.Alive && v.HP < v.Stats.Health*0.4 {
				n++
			}
		}
		if n > 1 || n > 0 && len(friends) > 0 {
			b.cast(w, u, 3, u.Pos(), u)
		}
	}
	var worst *sim.Unit
	low := 0.8
	for _, v := range friends {
		if f := v.HP / v.Stats.Health; f < low {
			worst, low = v, f
		}
	}
	if worst == nil {
		return
	}
	d := worst.Pos().Dist(u.Pos())
	if a := &u.Hero.Kit.Abilities[2]; a.Tow > 0 && low < 0.35 && d < a.Tow && !tows(u, a, friends) {
		b.cast(w, u, 2, w.SpawnPoint(u.Team, b.Seat), nil)
	}
	for slot := range 4 {
		a := &u.Hero.Kit.Abilities[slot]
		if a.ID == "" || len(a.Friend) == 0 || a.Shape == "dash" || slot == 3 && low > 0.5 || !helps(a) ||
			a.Join && (low > 0.6 || u.HP < u.Stats.Health*0.5) {
			continue
		}
		// What moves them has to bring them away from trouble.
		if home := w.SpawnPoint(u.Team, b.Seat); (a.Swap || reels(a)) &&
			(low > 0.45 || u.HP < u.Stats.Health*0.6 || u.Pos().Dist(home)+2 > worst.Pos().Dist(home) || b.home) {
			continue
		}
		if d < a.Range*0.95 || a.Shape == "around" && d < a.Radius {
			b.cast(w, u, slot, worst.Pos(), worst)
		}
	}
}

// save uses what keeps somebody from dying when that is about to happen.
func (b *Brain) save(w *sim.World, u *sim.Unit, friends []*sim.Unit) {
	a := &u.Hero.Kit.Abilities[3]
	if a.ID == "" || !saves(a) {
		return
	}
	need := u.HP < u.Stats.Health*0.35
	for _, v := range friends {
		need = need || len(a.Friend) > 0 && v.HP < v.Stats.Health*0.35 && v.Pos().Dist(u.Pos()) < a.Radius
	}
	if need {
		b.cast(w, u, 3, u.Pos(), u)
	}
}

// away gets off with the mobility spell, towards home or to a friend who is
// nearer to it.
func (b *Brain) away(w *sim.World, u *sim.Unit, friends []*sim.Unit, home sim.Vec) {
	a := &u.Hero.Kit.Abilities[2]
	if a.Swap || a.Tow > 0 && tows(u, a, friends) { // a friend would be left in it, or taken out of it
		return
	}
	if a.Recoil > 0 {
		b.cast(w, u, 2, u.Pos().Mul(2).Sub(home), nil)
		return
	}
	if !a.Join {
		b.cast(w, u, 2, home, nil)
		return
	}
	for _, v := range friends {
		if v.Pos().Dist(u.Pos()) < a.Range && v.Pos().Dist(home)+2 < u.Pos().Dist(home) {
			b.cast(w, u, 2, v.Pos(), v)
			return
		}
	}
}

// spring gets closer to an enemy with the mobility spell.
func (b *Brain) spring(w *sim.World, u, foe *sim.Unit, friends []*sim.Unit) {
	a, at := &u.Hero.Kit.Abilities[2], foe.Pos()
	if a.Tow > 0 && tows(u, a, friends) {
		return
	}
	if a.Recoil > 0 {
		at = u.Pos().Mul(2).Sub(at)
	}
	b.cast(w, u, 2, at, foe)
}

// tows reports whether a dash would take along a friend who is doing well
// where it is.
func tows(u *sim.Unit, a *data.Ability, friends []*sim.Unit) bool {
	return slices.ContainsFunc(friends, func(v *sim.Unit) bool {
		return v.HP > v.Stats.Health*0.45 && v.Pos().Dist(u.Pos()) <= a.Tow+v.Size
	})
}

func saves(a *data.Ability) bool {
	return gives(a, func(e *data.Effect) bool { return e.Undying || e.Rebirth > 0 })
}

// catches reports whether an ability is wasted on a creep: it pulls or puts
// to sleep the one it hits.
func catches(a *data.Ability) bool {
	return slices.ContainsFunc(a.Foe, func(e data.Effect) bool { return e.Push < 0 || e.Sleep })
}

// clear reports whether no creep is in the way of a bolt at foe.
func clear(w *sim.World, u, foe *sim.Unit, r float64) bool {
	d := foe.Pos().Sub(u.Pos())
	for _, v := range w.Units {
		if v.Kind != sim.Creep || !v.Alive || v.Team == u.Team {
			continue
		}
		to := v.Pos().Sub(u.Pos())
		t := to.Dot(d) / max(d.Dot(d), 1e-6)
		if t > 0 && t < 1 && to.Dist(d.Mul(t)) < r+v.Size {
			return false
		}
	}
	return true
}

func reels(a *data.Ability) bool {
	return gives(a, func(e *data.Effect) bool { return e.Reel })
}

func hides(a *data.Ability) bool {
	return gives(a, func(e *data.Effect) bool { return e.Hide })
}

// gives reports whether something the ability does to its own side is so.
func gives(a *data.Ability, ok func(*data.Effect) bool) bool {
	for _, es := range [][]data.Effect{a.Friend, a.Caster} {
		for i := range es {
			if ok(&es[i]) {
				return true
			}
		}
	}
	return false
}

func helps(a *data.Ability) bool {
	for _, e := range a.Friend {
		if e.Heal > 0 || e.Shield > 0 || e.Regen > 0 {
			return true
		}
	}
	return false
}

func (b *Brain) cast(w *sim.World, u *sim.Unit, slot int, at sim.Vec, on *sim.Unit) {
	if u.Hero.Ready[slot] > 0 || u.Hero.Kit.Abilities[slot].ID == "" {
		return
	}
	id := uint16(0)
	if on != nil {
		id = on.ID
	}
	w.Cast(b.Seat, slot, at, id)
}

// lane picks where to go: each to their own at first, the third where it is
// needed, and all together once structures have fallen. Team 1 counts the
// lanes from the other end: that is the same choice turned half around.
func (b *Brain) lane(w *sim.World, u *sim.Unit) int {
	n := len(w.Map.Lanes)
	l := b.pickLane(w, u, n)
	if u.Team == 1 {
		return n - 1 - l
	}
	return l
}

func (b *Brain) pickLane(w *sim.World, u *sim.Unit, n int) int {
	i := b.Seat % w.Data.Rules.TeamSize
	if w.Time > 420 {
		// Together, where the enemy has least left.
		left := make([]int, n)
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind.Structure() && v.Lane >= 0 {
				l := v.Lane
				if u.Team == 1 {
					l = n - 1 - l
				}
				left[l]++
			}
		}
		best := 0
		for l := range left {
			if left[l] < left[best] {
				best = l
			}
		}
		return best
	}
	if i < n {
		return i
	}
	return (int(w.Time/75) + i) % n
}

// stone is a point to go and take now, or nil. The third of a team, who has
// no lane of its own, sees to them; the others take what lies by their way.
// One that can be had only once is worth everybody's while.
func (b *Brain) stone(w *sim.World, u *sim.Unit, call *sim.Call, foes int) *sim.Point {
	if call != nil || foes > 0 || len(w.Points) == 0 || u.HP < u.Stats.Health*0.5 {
		return nil
	}
	far := 9.0
	if b.Seat%w.Data.Rules.TeamSize >= len(w.Map.Lanes) {
		far = 45
	}
	home := w.SpawnPoint(u.Team, b.Seat)
	var best *sim.Point
	for i := range w.Points {
		p := &w.Points[i]
		if p.Team == u.Team || !w.Open(p) {
			continue
		}
		far := far
		if p.Again > 0 { // worth it for everybody
			far = 45
		}
		// One nearer home comes first.
		if d := p.Pos.Dist(u.Pos()) + p.Pos.Dist(home)*0.2; d < far+p.Pos.Dist(home)*0.2 && (best == nil || d < best.Pos.Dist(u.Pos())+best.Pos.Dist(home)*0.2) {
			best = p
		}
	}
	return best
}

// orb is the nearest healing orb worth going to: one its side may take, with
// somebody near who could do with it.
func (b *Brain) orb(w *sim.World, u *sim.Unit, far float64) (at sim.Vec, ok bool) {
	for i := range w.Orbs {
		o := &w.Orbs[i]
		d := o.Pos.Dist(u.Pos())
		if o.Team >= 0 && o.Team != u.Team || d >= far || !w.TeamSees(u.Team, o.Pos) {
			continue
		}
		for _, v := range w.Heroes {
			if v.Alive && v.Team == u.Team && v.HP < v.Stats.Health*0.88 && v.Pos().Dist(o.Pos) < w.Data.Rules.Orbs.Reach {
				at, far, ok = o.Pos, d, true
				break
			}
		}
	}
	return at, ok
}

// launch is a spring of its team's that brings it to a point sooner than its
// feet would.
func (b *Brain) launch(w *sim.World, u *sim.Unit, p *sim.Point) (at sim.Vec, ok bool) {
	best := p.Pos.Dist(u.Pos())
	for _, s := range w.Map.Springs {
		from, to := s.At.Vec(), s.To.Vec()
		if s.Team != u.Team || to.Dist(p.Pos) > p.Radius {
			continue
		}
		r := &w.Data.Rules.Springs
		if d := from.Dist(u.Pos()) + (r.Wait+to.Dist(from)/r.Speed)*u.Speed(); d < best {
			at, best, ok = from, d, true
		}
	}
	return at, ok
}

// pickup is a spot to go and take what its team takes to lie there. As with
// points, the third of a team goes far for one and the others don't.
func (b *Brain) pickup(w *sim.World, u *sim.Unit, call *sim.Call, foes int) (at sim.Vec, ok bool) {
	if call != nil || foes > 0 || u.Hero.Held >= 0 {
		return at, false
	}
	far := 10.0
	if b.Seat%w.Data.Rules.TeamSize >= len(w.Map.Lanes) {
		far = 45
	}
	for i := range w.Spots {
		s := &w.Spots[i]
		if d := s.Pos.Dist(u.Pos()); s.Known[u.Team] >= 0 && d < far {
			at, far, ok = s.Pos, d, true
		}
	}
	return at, ok
}

// use casts the pickup it holds when that is some good.
func (b *Brain) use(w *sim.World, u *sim.Unit, friends []*sim.Unit, foe *sim.Unit, health float64) {
	if u.Hero.Held < 0 {
		return
	}
	p := &w.Data.Pickups[u.Hero.Held]
	me, at := u.Pos(), u.Pos()
	d := math.Inf(1)
	if foe != nil {
		d = foe.Pos().Dist(me)
	}
	good := false
	switch {
	case p.Home:
		good = health < 0.3 && d < 8
	case p.Summon != nil:
		good = d < 7
		if good {
			at = me.Lerp(foe.Pos(), 0.25)
		}
	case len(p.Friend) > 0:
		good = health < 0.6
		for _, v := range friends {
			good = good || v.HP < v.Stats.Health*0.5 && v.Pos().Dist(me) < p.Radius
		}
	case len(p.Foe) > 0:
		good = d < p.Range+p.Radius
		if good && p.Shape == "area" {
			at = foe.Pos()
		}
	default: // something for the caster to fight with
		good = !b.home && d < u.Stats.Range+2
	}
	if good {
		w.Cast(b.Seat, sim.HeldSlot, at, 0)
	}
}

// line is where to wait for the match to begin: behind the first gate on the
// way to its lane.
func (b *Brain) line(w *sim.World, u *sim.Unit) sim.Vec {
	home, lane := w.SpawnPoint(u.Team, b.Seat), b.lane(w, u)
	best, near := home, math.Inf(1)
	for _, g := range w.Map.Gatepaths {
		mid := sim.Vec{X: float64(g.Gate[0]+g.Gate[2]+1) / 2, Y: float64(g.Gate[1]+g.Gate[3]+1) / 2}
		if d := mid.Dist(home); g.Team == u.Team && g.Lane == lane && d < near {
			best, near = mid.Lerp(home, min(1, 3/max(d, 0.1))), d
		}
	}
	return w.Grid.Nearest(u.Team, best)
}

// front is where the lane's foremost friendly creep is, or a little short
// of it for those who fight from afar.
func (b *Brain) front(w *sim.World, u *sim.Unit, lane int) (sim.Vec, bool) {
	goal := w.Map.Core1.Vec()
	if u.Team == 1 {
		goal = w.Map.Core.Vec()
	}
	var best *sim.Unit
	for _, v := range w.Units {
		if v.Alive && v.Team == u.Team && v.Kind == sim.Creep && v.Lane == lane &&
			(best == nil || v.Pos().Dist(goal) < best.Pos().Dist(goal)) {
			best = v
		}
	}
	if best == nil {
		return sim.Vec{}, false
	}
	p := best.Pos()
	back := p.Sub(goal).Norm().Mul(max(0, u.Stats.Range-2.5))
	return w.Grid.Nearest(u.Team, p.Add(back)), true
}

// hold is a safe place in the lane: by the foremost structure still up.
func (b *Brain) hold(w *sim.World, u *sim.Unit, lane int) sim.Vec {
	home := w.SpawnPoint(u.Team, b.Seat)
	best, far := home, 0.0
	for _, v := range w.Units {
		if v.Alive && v.Team == u.Team && v.Kind.Structure() && v.Lane == lane {
			if d := v.Pos().Dist(home); d > far {
				best, far = v.Pos(), d
			}
		}
	}
	return w.Grid.Nearest(u.Team, best.Lerp(home, 0.06))
}
