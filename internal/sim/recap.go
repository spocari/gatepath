package sim

// maxBlows is how many of the last blows before a death are kept: as many
// as proto.Recap has room for.
const maxBlows = 8

// What a blow was, where it wasn't an ability. Those go by their slot: 0 to 2
// a hero's abilities, 3 and 4 its ultimates, from HeldSlot on the pickups.
const (
	BlowBasic  = -1 // a basic attack, with what it carries
	BlowThorns = -2 // the hero's own, sent back
	BlowMap    = -3 // the map's script
)

// Blow is damage a hero took: one hit, or all of a burn without a break.
type Blow struct {
	Seat   int // the hero it came from, or whose summoned unit; -1 for none
	Unit   int // else the kind of unit, an index in Set.Units; -1 if that isn't known
	How    int // BlowBasic and so on, or a slot
	Amount float64
	src    uint16
	parts  []part // oldest first
}

// part is one of the times a blow hurt: a burn does each tick.
type part struct{ at, amount float64 }

// Recap is what brought a hero down.
type Recap struct {
	Blows []Blow  // the last to hurt last
	Span  float64 // seconds from the start of the first to the death
}

// cause is what damage came from.
type cause struct {
	how  source
	tag  uint8 // the ability's, as in Buff
	back bool  // thorns
	unit int   // the kind of unit it was, for when that is gone; -1 if not known
}

// scriptTag marks effects a map's script put on a unit.
const scriptTag = 30

// slotOf is the slot of the ability a tag stands for, with each ultimate
// having its own.
func (w *World) slotOf(src *Unit, tag uint8) int {
	slot := int(tag) - 2
	switch {
	case slot >= HeldSlot && slot-HeldSlot < len(w.Data.Pickups):
		return slot
	case slot >= 8 && slot < 12: // what it does to its caster
		slot -= 8
	}
	if slot < 0 || slot > 4 {
		return BlowMap
	}
	if slot >= 3 && src != nil && src.Hero != nil {
		slot = 3 + max(src.Hero.Ult, 0)
	}
	return slot
}

// summoner is the slot of the pickup that calls units of a kind.
func (w *World) summoner(unit int) int {
	for i := range w.Data.Pickups {
		if s := w.Data.Pickups[i].Summon; s != nil && s.Unit == w.Data.Units[unit].ID {
			return HeldSlot + i
		}
	}
	return BlowBasic
}

// remember keeps a blow for the recap of the hero's death.
func (w *World) remember(src, u *Unit, amount float64, c cause) {
	b := Blow{Seat: -1, Unit: c.unit}
	switch {
	case c.back:
		b.How = BlowThorns
	case c.tag == scriptTag:
		b.How, src = BlowMap, nil
	case c.tag > 0:
		b.How = w.slotOf(src, c.tag)
	case c.how == shared && src == nil && c.unit < 0:
		b.How = BlowMap
	default:
		b.How = BlowBasic
	}
	if src != nil {
		b.src = src.ID
		by := src
		if o := w.byID[src.Owner]; src.Owner != 0 && o != nil {
			by = o
		}
		if by.Hero != nil {
			b.Seat, b.Unit = by.Hero.Seat, -1
			if by != src { // named after the pickup that called it
				b.How = w.summoner(src.Type)
			}
		} else {
			b.Unit = src.Type
		}
	}
	l := u.Hero.blows
	for i := range l {
		x := &l[i]
		// The parts of one hit come at once, those of a burn a tick apart.
		apart := w.Dt / 2
		if c.how == burn {
			apart = w.Dt * 1.5
		}
		if x.src == b.src && x.Seat == b.Seat && x.Unit == b.Unit && x.How == b.How && w.Time-x.parts[len(x.parts)-1].at < apart {
			b.parts = x.parts
			l = append(l[:i], l[i+1:]...)
			break
		}
	}
	b.parts = append(b.parts, part{w.Time, amount})
	b.forget(w.Time - w.Data.Rules.RecapTime) // a burn may go on for long
	if len(l) == maxBlows {
		l = append(l[:0], l[1:]...)
	}
	u.Hero.blows = append(l, b)
}

// forget drops the parts of a blow from before a time.
func (b *Blow) forget(before float64) {
	for len(b.parts) > 0 && b.parts[0].at < before-1e-9 {
		b.parts = b.parts[1:]
	}
}

// settle puts down what brought a hero down, as it dies: what hurt it in the
// last RecapTime seconds, and of a longer burn only that much.
func (w *World) settle(h *HeroState) {
	h.Recap = Recap{}
	for _, b := range h.blows {
		b.forget(w.Time - w.Data.Rules.RecapTime)
		if len(b.parts) == 0 {
			continue
		}
		b.Amount = 0
		for _, p := range b.parts {
			b.Amount += p.amount
		}
		h.Recap.Span = max(h.Recap.Span, w.Time-b.parts[0].at)
		h.Recap.Blows = append(h.Recap.Blows, b)
	}
	h.blows = nil
}
