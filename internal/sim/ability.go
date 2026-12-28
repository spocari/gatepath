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
)

// Cast has a seat's hero cast one of its abilities at a place, or for
// abilities on a unit, on that unit.
func (w *World) Cast(seat, slot int, aim Vec, target uint16) Refusal {
	if seat < 0 || seat >= len(w.Heroes) || slot < 0 || slot > 3 || !nav.Finite(aim) {
		return NoSuch
	}
	u := w.Heroes[seat]
	h := u.Hero
	ab := &h.Kit.Abilities[slot]
	switch {
	case ab.ID == "":
		return NoSuch
	case !u.Alive || u.eff.stun || u.eff.taunt != 0 || h.dash != nil || h.cast != nil:
		return Busy
	case ab.Shape == "dash" && u.eff.root:
		return Busy
	case h.Ready[slot] > 0:
		return NotReady
	}
	d := aim.Sub(u.Pos())
	switch ab.Shape {
	case "unit":
		v := w.byID[target]
		if v == nil || !v.Alive || v == u || v.Hero == nil && len(ab.Friend) > 0 {
			return NoAim
		}
		if v.Team == u.Team && len(ab.Friend) == 0 || v.Team != u.Team && (len(ab.Foe) == 0 || !w.CanTarget(u, v)) {
			return NoAim
		}
		if gap(u, v) > ab.Range+0.5 {
			return TooFar
		}
		aim = v.Pos()
		d = aim.Sub(u.Pos())
	case "area":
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
	h.Ready[slot] = ab.Cooldown
	w.count(u, "casts", 1)
	w.emit(Event{Kind: EvCast, Unit: u.ID, Arg: uint8(slot), Pos: aim})
	c := casting{slot: slot, left: ab.Windup, aim: aim, target: target}
	if ab.Windup <= 0 {
		w.release(u, c)
	} else {
		h.cast = &c
	}
	return OK
}

func dirOf(a float64) Vec {
	s, c := sincos(a)
	return Vec{X: c, Y: s}
}

// scale is what a hero's level makes of its abilities' numbers.
func (w *World) scale(u *Unit) float64 {
	return 1 + w.Data.Rules.AbilityGrowth*float64(u.Hero.Level-1)
}

// release sets an ability off once its windup is over.
func (w *World) release(u *Unit, c casting) {
	h := u.Hero
	ab := h.Kit.Abilities[c.slot] // a copy: it goes on as it was cast
	k := w.scale(u)
	tag := uint8(c.slot) + 2
	dir := c.aim.Sub(u.Pos()).Norm()
	if dir == (Vec{}) {
		dir = dirOf(u.Face)
	}
	if ab.Shape != "dash" || ab.Land == 0 {
		w.apply(u, u, ab.Caster, k, tag+8, u.Pos())
	}
	switch ab.Shape {
	case "bolt":
		w.shoot(&Projectile{Team: u.Team, Src: u.ID, Look: tag, Pos: u.Pos(), Dir: dir, Speed: ab.Speed,
			Left: ab.Range, ab: &ab, scale: k})
	case "area", "around":
		f := &Field{Team: u.Team, Src: u.ID, Slot: uint8(c.slot), Pos: c.aim, ab: ab, scale: k,
			next: ab.Delay, left: max(1, ab.Pulses), follow: ab.Shape == "around"}
		if f.follow {
			f.Pos = u.Pos()
		}
		if ab.Radius <= 0 {
			return
		}
		w.nextShot()
		f.ID = w.nextID
		if f.next <= 0 {
			w.pulse(f)
		}
		if f.left > 0 {
			w.Fields = append(w.Fields, f)
		}
	case "unit":
		if v := w.byID[c.target]; v != nil && v.Alive {
			es := ab.Foe
			if v.Team == u.Team {
				es = ab.Friend
			}
			w.apply(u, v, es, k, tag, u.Pos())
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
		u.Move.Clear()
		h.dash = &dashing{slot: c.slot, ab: ab, dir: dir, left: far, scale: k}
	}
}

func (w *World) stepFields() {
	keep := w.Fields[:0]
	for _, f := range w.Fields {
		if f.follow {
			if u := w.byID[f.Src]; u != nil && u.Alive {
				f.Pos = u.Pos()
			} else {
				continue
			}
		}
		f.next -= w.Dt
		if f.next <= 1e-9 {
			w.pulse(f)
		}
		if f.left > 0 {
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
	d.left -= step
	end := d.left <= 1e-6 || !d.ab.Leap && to.Dist(from) < step*0.3
	if !d.ab.Leap && d.ab.Land == 0 && len(d.ab.Foe) > 0 {
		for _, v := range w.along(from, to, d.ab.Radius) {
			if v.Team == u.Team || v.Kind.Structure() || has(d.hit, v.ID) {
				continue
			}
			d.hit = append(d.hit, v.ID)
			w.apply(u, v, d.ab.Foe, d.scale, uint8(d.slot)+2, from)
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
	if d.ab.Land > 0 {
		w.burst(u, &d.ab, uint8(d.slot), u.Pos(), d.ab.Land, d.scale)
		w.apply(u, u, d.ab.Caster, d.scale, uint8(d.slot)+10, u.Pos())
	}
}
