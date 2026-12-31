package sim

import "math"

func sincos(a float64) (float64, float64) { return math.Sincos(a) }

// SpawnCreep puts a creep of a unit type into a lane at its start and
// returns its id, or 0 if there is no such creep or lane.
func (w *World) SpawnCreep(id string, team, lane, i int) uint16 {
	t := w.Data.Unit(id)
	if t < 0 || w.Data.Units[t].Kind != "creep" || team < 0 || team > 1 || lane < 0 || lane >= len(w.Map.Lanes) {
		return 0
	}
	a, b := w.lanePoint(team, lane, 0), w.lanePoint(team, lane, 1)
	back := a.Sub(b).Norm()
	side := Vec{X: -back.Y, Y: back.X}
	at := a.Add(back.Mul(float64(i/3) * 0.7)).Add(side.Mul(float64(i%3)*0.7 - 0.7))
	u := w.muster(t, team, at)
	if u == nil {
		return 0
	}
	u.Lane, u.way = lane, 1
	return u.ID
}

// JoinLane puts a creep down somewhere on the map instead, to go on from
// there along the part of the lane that is nearest.
func (w *World) JoinLane(id string, team, lane int, at Vec) uint16 {
	u := w.byID[w.SpawnCreep(id, team, lane, 0)]
	if u == nil {
		return 0
	}
	u.Move.Place(w.Grid.Nearest(team, at))
	near := math.Inf(1)
	for i := 1; i < len(w.Map.Lanes[lane].Path); i++ {
		a, b := w.lanePoint(team, lane, i-1), w.lanePoint(team, lane, i)
		ab := b.Sub(a)
		t := max(0, min(1, at.Sub(a).Dot(ab)/max(ab.Dot(ab), 1e-9)))
		if d := a.Lerp(b, t).Dist(at); d < near-1e-6 {
			near, u.way = d, i
		}
	}
	return u.ID
}

// muster puts a new unit of type t on the ground near a place, as strong as
// they are by now, or returns nil if there are too many units.
func (w *World) muster(t, team int, at Vec) *Unit {
	// Ids are 16 bits and clients are few; a script gone wild stops here.
	if len(w.Units) >= MaxUnits {
		return nil
	}
	d := &w.Data.Units[t]
	u := w.add(&Unit{Kind: kinds[d.Kind], Type: t, Team: team, Lane: -1, Gate: -1, Size: d.Size, Stats: d.Stats})
	k := 1 + w.Data.Rules.CreepGrow*w.Clock()/60
	u.Stats.Health *= k
	u.Stats.Damage *= k
	u.HP = u.Stats.Health
	u.mend, u.tend = d.Mend*k, d.Tend*k
	u.Move.Place(w.Grid.Nearest(team, at))
	w.sum(u)
	return u
}

// MaxUnits is the most units a match holds at once.
const MaxUnits = 200

// SpawnWave sends the usual wave down every lane for both teams. n counts
// waves from 1.
func (w *World) SpawnWave(n int) {
	r := &w.Data.Rules
	l := r.Wave
	if r.BigEvery > 0 && n%r.BigEvery == 0 {
		l = r.BigWave
	}
	for team := range 2 {
		for lane := range w.Map.Lanes {
			for i, id := range l {
				w.SpawnCreep(id, team, lane, i)
			}
		}
	}
}

func (w *World) lanePoint(team, lane, i int) Vec {
	p := w.Map.Lanes[lane].Path
	if team == 1 {
		i = len(p) - 1 - i
	}
	return p[i].Vec()
}

func (w *World) stepCreep(u *Unit) {
	u.Walking = false
	if u.tend > 0 && !u.eff.stun && !u.eff.silence {
		w.tendTo(u)
	}
	if w.hauled(u) || w.stepShove(u) {
		return
	}
	if u.eff.stun {
		return
	}
	if u.Swing > 0 {
		w.stepSwing(u)
		return
	}
	u.think -= w.Dt
	if v := w.byID[u.eff.taunt]; u.eff.taunt != 0 && v != nil {
		u.Target = v.ID
	} else if u.think <= 0 {
		u.think = 0.3 + float64(u.ID%5)*0.02
		if u.Owner != 0 {
			u.Target = w.guardTarget(u)
		} else {
			u.Target = w.creepTarget(u)
		}
	}
	if v := w.byID[u.Target]; v != nil && w.CanTarget(u, v) {
		if !w.attack(u, v) {
			w.walk(u, v.Pos(), 0.6)
		}
		return
	}
	u.Target = 0
	if u.Owner != 0 {
		w.attend(u)
		return
	}
	n := len(w.Map.Lanes[u.Lane].Path)
	for u.way < n-1 && u.Pos().Dist(w.lanePoint(u.Team, u.Lane, u.way)) < 1.6 {
		u.way++
	}
	w.walk(u, w.lanePoint(u.Team, u.Lane, u.way), 0.3)
}

// tendTo heals the creeps and summoned units about a priest, but not itself.
func (w *World) tendTo(u *Unit) {
	for _, v := range w.Units {
		if v != u && v.Alive && v.Team == u.Team && (v.Kind == Creep || v.Kind == Turret) && gap(u, v) <= u.Stats.Range {
			v.HP += max(0, min(u.tend*w.Dt*v.eff.healed, v.Stats.Health-v.HP))
		}
	}
}

// creepTarget picks whom a creep fights: creeps first, then buildings it
// can reach, then heroes.
func (w *World) creepTarget(u *Unit) uint16 {
	best, bd := uint16(0), math.Inf(1)
	for _, v := range w.Units {
		if !w.CanTarget(u, v) {
			continue
		}
		d := gap(u, v)
		if d > max(4.5, u.Stats.Range+0.5) {
			continue
		}
		if !v.Kind.Structure() && math.Abs(w.Grid.At(v.Pos())-w.Grid.At(u.Pos())) >= 1 && d > w.reach(u, v) {
			continue // up or down a cliff: don't wander off after it
		}
		switch v.Kind {
		case Tower, Defender, Core, Turret:
			d += 20
		case Hero:
			d += 40
		}
		if v.ID == u.Target {
			d -= 1
		}
		if d < bd {
			best, bd = v.ID, d
		}
	}
	return best
}

// callTowers has the towers over a hurt hero turn on the enemy hero who
// did it.
func (w *World) callTowers(src, hurt *Unit) {
	for _, t := range w.Units {
		if t.Team == hurt.Team && (t.Kind == Tower || t.Kind == Defender) && t.Alive &&
			gap(t, src) <= t.Stats.Range && gap(t, hurt) <= t.Stats.Range+2 {
			t.aggro, t.aggroT = src.ID, 2
		}
	}
}

func (w *World) stepTower(u *Unit) {
	if u.mend > 0 {
		for _, v := range w.Heroes {
			if v.Team == u.Team && v.Alive && gap(u, v) <= u.Stats.Range {
				w.heal(w.byID[u.Owner], v, u.mend*w.Dt, true)
			}
		}
	}
	if u.Stats.Damage <= 0 {
		return
	}
	if u.Swing > 0 {
		w.stepSwing(u)
		return
	}
	u.aggroT = max(0, u.aggroT-w.Dt)
	ok := func(v *Unit) bool { return v != nil && w.CanTarget(u, v) && gap(u, v) <= u.Stats.Range }
	if v := w.byID[u.aggro]; u.aggroT > 0 && ok(v) {
		w.attack(u, v)
		return
	}
	if v := w.byID[u.Target]; ok(v) {
		w.attack(u, v)
		return
	}
	var best *Unit
	bd := math.Inf(1)
	for _, v := range w.Units {
		if !ok(v) {
			continue
		}
		d := gap(u, v)
		if v.Kind == Hero {
			d += 100
		}
		if d < bd {
			best, bd = v, d
		}
	}
	if best != nil {
		w.attack(u, best)
	}
}
