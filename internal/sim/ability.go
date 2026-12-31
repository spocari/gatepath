package sim

import (
	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// Refusal says why an ability wasn't cast.
type Refusal string

const (
	OK       Refusal = ""
	NotReady Refusal = "not ready"
	NoAim    Refusal = "no target"
	TooFar   Refusal = "out of range"
	Busy     Refusal = "can't act"
	NoSuch   Refusal = "not learned"
	NotYet   Refusal = "not yet"
)

// Cast has a seat's hero cast one of its abilities at a place, or for
// abilities on a unit, on that unit. HeldSlot is the pickup it holds.
func (w *World) Cast(seat, slot int, aim Vec, target uint16) Refusal {
	if seat < 0 || seat >= len(w.Heroes) || slot < 0 || slot > 3 && slot != HeldSlot || !nav.Finite(aim) {
		return NoSuch
	}
	if w.Warming() { // a leap would clear the gates, and quests count casts
		return NotYet
	}
	u := w.Heroes[seat]
	h := u.Hero
	held := slot == HeldSlot
	var ab *data.Ability
	switch {
	case !held:
		ab = &h.Kit.Abilities[slot]
	case h.Held < 0:
		return NoSuch
	default:
		ab = &w.Data.Pickups[h.Held].Ability
		slot += h.Held
	}
	switch {
	case ab.ID == "":
		return NoSuch
	case !u.Alive || u.eff.stun || u.eff.silence || u.eff.taunt != 0 || u.shove != (Vec{}) || u.hauler != 0 || h.dash != nil || h.cast != nil:
		return Busy
	case (ab.Shape == "dash" || ab.Join || ab.Swap || ab.Recoil > 0) && u.eff.root:
		return Busy
	case !held && h.Ready[slot] > 0:
		return NotReady
	}
	d := aim.Sub(u.Pos())
	switch ab.Shape {
	case "unit":
		v := w.byID[target]
		if v == nil || !v.Alive || v == u || !w.Takes(u, v, ab) {
			return NoAim
		}
		if gap(u, v) > ab.Range+0.5 {
			return TooFar
		}
		aim = v.Pos()
		d = aim.Sub(u.Pos())
	case "area", "trap":
		if d.Len() > ab.Range { // as far that way as it goes
			d = d.Norm().Mul(ab.Range)
			aim = u.Pos().Add(d)
		}
	}
	if d.Len() < 1e-6 { // no direction given: ahead
		d = dirOf(u.Face)
	}
	if ab.Shape != "around" {
		u.Face = d.Angle()
	}
	u.Swing = 0
	w.show(u)
	w.dismount(u)
	w.embroil(u)
	if held {
		h.Held = -1
	} else {
		h.Ready[slot] = ab.Cooldown
		w.count(u, "casts", 1)
	}
	w.emit(Event{Kind: EvCast, Unit: u.ID, Arg: uint8(slot), Pos: aim})
	c := casting{slot: slot, ab: ab.Clone(), left: ab.Windup, aim: aim, target: target}
	if ab.Windup <= 0 {
		w.release(u, c)
	} else {
		h.cast = &c
	}
	return OK
}

// Takes reports whether v can be the target of u's ability on a unit:
// allied heroes for what helps, creeps too for springing to or changing places; whoever can be
// attacked, but no building, for what hurts.
func (w *World) Takes(u, v *Unit, ab *data.Ability) bool {
	if v.Kind.Structure() {
		return false
	}
	if v.Team == u.Team {
		return len(ab.Friend) > 0 && (v.Hero != nil || ab.Join || ab.Swap)
	}
	return len(ab.Foe) > 0 && w.CanTarget(u, v)
}

func dirOf(a float64) Vec {
	s, c := sincos(a)
	return Vec{X: c, Y: s}
}

// scale is what a hero's level, and spell power on it, make of its
// abilities' numbers.
func (w *World) scale(u *Unit) float64 {
	return (1 + w.Data.Rules.AbilityGrowth*float64(u.Hero.Level-1)) * u.eff.spellPower
}

// release sets an ability off once its windup is over.
func (w *World) release(u *Unit, c casting) {
	h := u.Hero
	ab := c.ab
	k := w.scale(u)
	tag := uint8(c.slot) + 2
	own := tag + 8 // of what it does to the caster
	if c.slot >= HeldSlot {
		own = tag // there is no room for more, and nothing it could be taken for
	}
	dir := c.aim.Sub(u.Pos()).Norm()
	if dir == (Vec{}) {
		dir = dirOf(u.Face)
	}
	if ab.Shape != "dash" || ab.Land == 0 {
		w.apply(u, u, ab.Caster, k, own, u.Pos())
	}
	if c.slot >= HeldSlot {
		w.useHeld(u, &w.Data.Pickups[c.slot-HeldSlot])
	}
	if ab.Summon != nil {
		slot := c.slot
		if slot == 3 {
			slot += max(h.Ult, 0)
		}
		w.summon(u, ab.Summon, c.aim, slot, k)
	}
	switch ab.Shape {
	case "bolt":
		look := tag
		if c.slot == 3 {
			look += uint8(max(h.Ult, 0)) // so that clients can tell the two apart
		}
		w.shoot(&Projectile{Team: u.Team, Src: u.ID, Look: look, Pos: u.Pos(), Dir: dir, Speed: ab.Speed,
			Left: ab.Range, bounces: ab.Bounce, ab: &ab, scale: k})
		if ab.Recoil > 0 {
			u.Move.Clear()
			h.dash = &dashing{slot: c.slot, ab: data.Ability{Speed: w.Data.Rules.ShoveSpeed}, dir: dir.Mul(-1), left: ab.Recoil, scale: k}
		}
	case "area", "around":
		f := &Field{Team: u.Team, Src: u.ID, Slot: uint8(c.slot), Pos: c.aim, ab: ab, scale: k,
			next: ab.Delay, left: max(1, ab.Pulses), life: ab.Life, follow: ab.Shape == "around"}
		if f.follow {
			f.Pos = u.Pos()
		}
		if ab.Radius <= 0 {
			return
		}
		w.lay(f)
	case "trap":
		w.nextShot()
		w.Fields = append(w.Fields, &Field{ID: w.nextID, Team: u.Team, Src: u.ID, Slot: uint8(c.slot),
			Pos: w.Grid.Nearest(u.Team, c.aim), ab: ab, scale: k, next: ab.Delay, life: ab.Life})
	case "unit":
		v := w.byID[c.target]
		if v == nil || !v.Alive {
			return
		}
		w.chain(u, v, &ab, k, uint8(c.slot))
		if ab.Join {
			d := v.Pos().Sub(u.Pos())
			if far := d.Len() - v.Size - u.Size; far > 0.1 {
				u.Move.Clear()
				h.dash = &dashing{slot: c.slot, ab: data.Ability{Leap: true, Speed: ab.Speed}, dir: d.Norm(), left: far, scale: k}
			}
		}
		if ab.Swap && v.Alive {
			a, b := u.Pos(), v.Pos()
			for _, x := range []*Unit{u, v} {
				x.Move.Clear()
				x.Swing, x.shove = 0, Vec{}
				w.dismount(x)
			}
			u.Move.Place(w.Grid.Nearest(u.Team, b))
			v.Move.Place(w.Grid.Nearest(v.Team, a))
		}
	case "dash":
		far := ab.Range
		if ab.Leap {
			// A leap lands where it was aimed, if that is nearer.
			far = min(far, max(1, c.aim.Dist(u.Pos())))
			to := w.Grid.Nearest(u.Team, u.Pos().Add(dir.Mul(far)))
			d := to.Sub(u.Pos())
			if d.Len() > 1e-6 {
				dir, far = d.Norm(), d.Len()
			}
		}
		if ab.Leave > 0 {
			on := ab
			on.Radius = ab.Leave
			w.lay(&Field{Team: u.Team, Src: u.ID, Slot: uint8(c.slot), Pos: u.Pos(), ab: on, scale: k,
				next: ab.Delay, left: max(1, ab.Pulses)})
		}
		u.Move.Clear()
		h.dash = &dashing{slot: c.slot, ab: ab, dir: dir, left: far, scale: k}
		if ab.Tow > 0 {
			for _, v := range w.Heroes {
				if v != u && v.Team == u.Team && v.Pos().Dist(u.Pos()) <= ab.Tow+v.Size {
					w.take(u, v)
				}
			}
		}
	}
}

// lay puts a field on the ground, for as long as there is something to it.
func (w *World) lay(f *Field) {
	w.nextShot()
	f.ID = w.nextID
	if f.next <= 0 {
		w.pulse(f)
	}
	if f.left > 0 || f.life > 0 {
		w.Fields = append(w.Fields, f)
	}
}

// chain puts an ability on a unit, and on those it hops on to: the closest
// of the same side that it hasn't reached yet, the caster included.
func (w *World) chain(u, v *Unit, ab *data.Ability, k float64, slot uint8) {
	es := ab.Foe
	friend := v.Team == u.Team
	if friend {
		es = ab.Friend
	}
	last, hit := u, []uint16(nil)
	for range ab.Hops + 1 {
		at := v.Pos()
		w.emit(Event{Kind: EvLink, Unit: v.ID, Src: last.ID, Arg: slot, Value: float64(u.Type), Pos: at})
		hit = append(hit, v.ID)
		w.apply(u, v, es, k, slot+2, u.Pos())
		last, v = v, nil
		bd := ab.Hop
		for _, x := range w.Units {
			if !x.Alive || has(hit, x.ID) || (x.Team == u.Team) != friend || !w.Takes(u, x, ab) {
				continue
			}
			if d := x.Pos().Dist(at); d <= bd {
				v, bd = x, d
			}
		}
		if v == nil {
			return
		}
	}
}

// stepTrap has a trap wait, and reports whether it goes on waiting.
func (w *World) stepTrap(f *Field) bool {
	f.life -= w.Dt
	f.next -= w.Dt
	if f.next > 0 {
		return f.life > 0
	}
	for _, v := range w.Heroes {
		if v.Alive && v.Team != f.Team && v.Pos().Dist(f.Pos) <= f.ab.Radius+v.Size {
			w.burst(w.byID[f.Src], &f.ab, f.Slot, f.Pos, f.ab.Land, f.scale)
			return false
		}
	}
	return f.life > 0
}

func (w *World) stepFields() {
	keep := w.Fields[:0]
	for _, f := range w.Fields {
		if f.Trap() {
			if w.stepTrap(f) {
				keep = append(keep, f)
			}
			continue
		}
		if f.follow {
			if u := w.byID[f.Src]; u != nil && u.Alive {
				f.Pos = u.Pos()
			} else {
				continue
			}
		}
		f.next -= w.Dt
		f.life -= w.Dt
		if f.left > 0 && f.next <= 1e-9 {
			w.pulse(f)
		}
		if f.left > 0 || f.life > 0 {
			keep = append(keep, f)
		}
	}
	clear(w.Fields[len(keep):])
	w.Fields = keep
}

func (w *World) pulse(f *Field) {
	f.left--
	f.next += max(f.ab.Interval, w.Dt)
	w.burst(w.byID[f.Src], &f.ab, f.Slot, f.Pos, f.ab.Radius, f.scale)
}

// burst puts an ability's effects on everyone within r of p.
func (w *World) burst(src *Unit, ab *data.Ability, slot uint8, p Vec, r, k float64) {
	if src == nil {
		return
	}
	w.emit(Event{Kind: EvBlast, Src: src.ID, Unit: src.ID, Arg: slot, Value: r, Pos: p})
	for _, v := range w.Units {
		if !v.Alive || v.Pos().Dist(p) > r+v.Size {
			continue
		}
		switch {
		case v.Team != src.Team:
			if w.Vulnerable(v) {
				w.apply(src, v, ab.Foe, k, slot+2, p)
			}
		case v.Kind == Hero:
			w.apply(src, v, ab.Friend, k, slot+2, p)
		}
	}
}

func (w *World) stepDash(u *Unit) {
	h := u.Hero
	d := h.dash
	step := min(d.ab.Speed*w.Dt, d.left)
	from := u.Pos()
	var to Vec
	if d.ab.Leap {
		to = from.Add(d.dir.Mul(step))
	} else {
		to = w.Grid.Slide(u.Team, from, d.dir.Mul(step))
	}
	u.Move.Place(to)
	w.haul(d, to.Sub(from))
	d.left -= step
	end := d.left <= 1e-6 || !d.ab.Leap && to.Dist(from) < step*0.3
	if !d.ab.Leap && d.ab.Land == 0 && d.ab.Leave == 0 && len(d.ab.Foe) > 0 {
		for _, v := range w.along(from, to, d.ab.Radius) {
			if v.Team == u.Team || v.Kind.Structure() || has(d.hit, v.ID) {
				continue
			}
			d.hit = append(d.hit, v.ID)
			w.apply(u, v, d.ab.Foe, d.scale, uint8(d.slot)+2, from)
			if d.ab.Carry {
				w.take(u, v)
			}
			if !d.ab.Pierce {
				end = true
				break
			}
		}
	}
	if !end || !u.Alive {
		return
	}
	h.dash = nil
	if d.ab.Leap {
		u.Move.Place(w.Grid.Nearest(u.Team, u.Pos()))
	}
	if d.flung {
		w.emit(Event{Kind: EvSpring, Unit: u.ID, Arg: 1, Pos: u.Pos()})
	}
	if d.ab.Land > 0 {
		w.burst(u, &d.ab, uint8(d.slot), u.Pos(), d.ab.Land, d.scale)
		w.apply(u, u, d.ab.Caster, d.scale, uint8(d.slot)+10, u.Pos())
	}
}
