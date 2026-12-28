// Package bot plays heroes nobody sits at: empty seats, and players who
// lost their connection. A bot gives the same orders a player can and acts
// only on what its team sees.
package bot

import (
	"math"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// Brain plays one seat.
type Brain struct {
	Seat int
	next float64
	home bool
}

// Think gives the seat's orders, a few times a second.
func (b *Brain) Think(w *sim.World) {
	if b.Seat >= len(w.Heroes) || w.Winner >= 0 {
		return
	}
	u := w.Heroes[b.Seat]
	h := u.Hero
	if len(h.Picks) > 0 {
		n := len(w.Choices(u, h.Picks[0]))
		if n > 0 {
			w.Choose(b.Seat, w.Rand().IntN(n))
		}
	}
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
			if s := d + v.HP/100; s < score {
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
	if b.home {
		b.support(w, u, friends)
		if len(foes) > 0 {
			b.cast(w, u, 2, spawn, nil)
			b.cast(w, u, 1, me, foe)
		}
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: spawn})
		return
	}
	b.support(w, u, friends)

	danger := func(p sim.Vec) *sim.Unit { // an enemy tower that would shoot at p
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && (v.Kind == sim.Tower || v.Kind == sim.Defender) &&
				v.Pos().Dist(p) < v.Stats.Range+v.Size+0.4 {
				return v
			}
		}
		return nil
	}

	if foe != nil {
		mine, theirs := u.HP, 0.0
		for _, v := range friends {
			mine += v.HP
		}
		for _, v := range foes {
			theirs += v.HP
		}
		good := mine > theirs*0.8 || foe.HP < foe.Stats.Health*0.35
		d := foe.Pos().Dist(me)
		b.fight(w, u, foe, d, len(foes))
		if good && d < 9 && (danger(foe.Pos()) == nil || creeps > 1 && health > 0.6) {
			w.Order(b.Seat, nav.Order{Kind: nav.Attack, Target: foe.ID})
			if d > u.Stats.Range+2 && foe.HP < foe.Stats.Health*0.4 {
				b.cast(w, u, 2, foe.Pos(), foe)
			}
			return
		}
	}

	// Otherwise push a lane: walk with its creeps, hit what they hit.
	lane := b.lane(w, u)
	front, ok := b.front(w, u, lane)
	if !ok {
		front = b.hold(w, u, lane)
	}
	if t := danger(front); t != nil && creeps < 2 {
		back := front.Sub(t.Pos()).Norm().Mul(t.Stats.Range + t.Size + 1)
		front = t.Pos().Add(back)
	}
	if t := danger(me); t != nil && t.Target == u.ID && health < 0.75 {
		w.Order(b.Seat, nav.Order{Kind: nav.Point, At: b.hold(w, u, lane)})
		return
	}
	if creeps > 1 {
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind.Structure() && w.Vulnerable(v) && v.Pos().Dist(me) < u.Stats.Range+4 && foeCreeps < 3 {
				w.Order(b.Seat, nav.Order{Kind: nav.Attack, Target: v.ID})
				return
			}
		}
	}
	if foeCreeps > 2 {
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind == sim.Creep && v.Seen[u.Team] && v.Pos().Dist(me) < 6 {
				if a := &u.Hero.Kit.Abilities[0]; len(a.Foe) > 0 && a.Pierce {
					b.cast(w, u, 0, v.Pos(), v)
				}
				break
			}
		}
	}
	w.Order(b.Seat, nav.Order{Kind: nav.AttackMove, At: front})
}

// fight uses abilities on an enemy hero.
func (b *Brain) fight(w *sim.World, u, foe *sim.Unit, d float64, foes int) {
	for slot := range 4 {
		a := &u.Hero.Kit.Abilities[slot]
		if a.ID == "" || u.Hero.Ready[slot] > 0 || a.Shape == "dash" {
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
				b.cast(w, u, slot, at, foe)
			}
		case "area":
			if d < a.Range {
				at := foe.Pos()
				if len(a.Friend) > 0 {
					at = u.Pos()
				}
				b.cast(w, u, slot, at, foe)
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
	if a := &u.Hero.Kit.Abilities[2]; len(a.Foe) > 0 && d < a.Range && u.HP > u.Stats.Health*0.5 && foe.HP < foe.Stats.Health*0.6 {
		b.cast(w, u, 2, foe.Pos(), foe)
	}
}

// support helps hurt friends.
func (b *Brain) support(w *sim.World, u *sim.Unit, friends []*sim.Unit) {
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
	for slot := range 4 {
		a := &u.Hero.Kit.Abilities[slot]
		if a.ID == "" || len(a.Friend) == 0 || a.Shape == "dash" || slot == 3 && low > 0.5 || !helps(a) {
			continue
		}
		if d < a.Range*0.95 || a.Shape == "around" && d < a.Radius {
			b.cast(w, u, slot, worst.Pos(), worst)
		}
	}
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
// needed, and all together once structures have fallen.
func (b *Brain) lane(w *sim.World, u *sim.Unit) int {
	n := len(w.Map.Lanes)
	i := b.Seat % w.Data.Rules.TeamSize
	if w.Time > 420 {
		// Together, where the enemy has least left.
		left := make([]int, n)
		for _, v := range w.Units {
			if v.Alive && v.Team != u.Team && v.Kind.Structure() && v.Lane >= 0 {
				left[v.Lane]++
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
	return (int(w.Time/75) + b.Seat) % n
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
