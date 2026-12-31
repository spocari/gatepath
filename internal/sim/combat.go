package sim

import (
	"math"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// Buff is an effect lasting on a unit.
type Buff struct {
	data.Effect
	Left float64
	Src  uint16
	Tag  uint8 // which ability it came from, so casting again renews it
}

// OnlyShield reports whether the buff does nothing once its shield is gone.
func (b *Buff) OnlyShield() bool {
	e := b.Effect
	e.Shield, e.Dur = 0, 0
	return e == data.Effect{}
}

// effects are a unit's buffs added up.
type effects struct {
	stun, root         bool
	taunt              uint16
	speed              float64 // of walking, 1 is unhindered
	taken              float64 // of damage, 1 is all of it
	healed             float64
	vamp, spellVamp    float64
	attackSpeed, power float64
	spellPower         float64 // of what its abilities do, 1 is as they are
	onHit, shield      float64
	thorns, rebirth    float64
	silence, hide      bool
	undying, sleep     bool
	reach, splash      float64
}

// sum adds a unit's buffs up. Slows don't add: the strongest counts.
// Mitigations multiply, so they never reach all of it.
func (w *World) sum(u *Unit) {
	e := effects{speed: 1, taken: 1, healed: 1, attackSpeed: 1, power: 1, spellPower: 1,
		vamp: u.Stats.Vamp, spellVamp: u.Stats.SpellVamp}
	slow, haste, cut, vuln := 0.0, 0.0, 0.0, 0.0
	for i := range u.Buffs {
		b := &u.Buffs[i]
		e.stun = e.stun || b.Stun || b.Sleep
		e.sleep = e.sleep || b.Sleep
		e.root = e.root || b.Root
		if b.Taunt {
			e.taunt = b.Src
		}
		slow, haste, cut = max(slow, b.Slow), max(haste, b.Haste), max(cut, b.HealCut)
		vuln += b.Vulnerable
		e.taken *= 1 - b.Mitigate
		e.vamp += b.Vamp
		e.spellVamp += b.SpellVamp
		e.attackSpeed += b.AttackSpeed
		e.power += b.Power
		e.spellPower += b.SpellPower
		e.onHit += b.OnHit
		e.shield += b.Shield
		e.thorns += b.Thorns
		e.reach += b.Reach
		e.splash += b.Splash
		e.rebirth = max(e.rebirth, b.Rebirth)
		e.silence, e.hide, e.undying = e.silence || b.Silence, e.hide || b.Hide, e.undying || b.Undying
	}
	if u.Hero != nil && u.Hero.mounted {
		haste = max(haste, w.Data.Rules.Mount.Speed)
	}
	e.speed = (1 - slow) * (1 + haste)
	e.healed = 1 - min(cut, 1)
	e.taken *= 1 + vuln
	u.eff = e
}

// Speed is how fast the unit walks now, in tiles a second.
func (u *Unit) Speed() float64 { return u.Stats.Speed * u.eff.speed }

// Shield is how much damage its shields still take.
func (u *Unit) Shield() float64 { return u.eff.shield }

// Hidden reports whether the unit is trying not to be seen.
func (u *Unit) Hidden() bool { return u.eff.hide }

// show ends a unit's hiding, for striking or casting.
func (w *World) show(u *Unit) {
	if !u.eff.hide {
		return
	}
	for i := range u.Buffs {
		if b := &u.Buffs[i]; b.Hide {
			b.Hide = false
			if b.Effect == (data.Effect{Dur: b.Dur}) {
				b.Left = 0
			}
		}
	}
	w.sum(u)
}

// Flags for clients: what a unit is under.
const (
	FlagStun uint16 = 1 << iota
	FlagRoot
	FlagSlow
	FlagHaste
	FlagGuard // takes less damage
	FlagWeak  // takes more, or is healed less
	FlagRage  // attacks faster, harder or heals from it
	FlagLinked
	FlagSilence
	FlagHide
	FlagThorns
	FlagSaved // won't die yet
	FlagSleep
	FlagRecall // on its way back to spawn
	FlagTake   // taking a pickup
	FlagFuse   // something on it will go off
)

// Flags sums up what the unit is under, for showing.
func (u *Unit) Flags() uint16 {
	var f uint16
	set := func(on bool, bit uint16) {
		if on {
			f |= bit
		}
	}
	set(u.Hero != nil && u.Hero.recall > 0, FlagRecall)
	set(u.Hero != nil && u.Hero.take > 0, FlagTake)
	for i := range u.Buffs {
		b := &u.Buffs[i]
		set(b.Stun || b.Taunt, FlagStun)
		set(b.Root, FlagRoot)
		set(b.Slow > 0, FlagSlow)
		set(b.Haste > 0, FlagHaste)
		set(b.Mitigate > 0, FlagGuard)
		set(b.Vulnerable > 0 || b.HealCut > 0 || b.Burn > 0, FlagWeak)
		set(b.Fuse > 0 || b.Store > 0, FlagFuse)
		set(b.AttackSpeed > 0 || b.Wind > 0 || b.OnHit > 0 || b.Splash > 0 || b.Reach > 0 || b.Vamp > 0 || b.SpellVamp > 0 || b.Power > 0 || b.SpellPower > 0, FlagRage)
		set(b.Share > 0, FlagLinked)
		set(b.Silence, FlagSilence)
		set(b.Hide, FlagHide)
		set(b.Thorns > 0, FlagThorns)
		set(b.Undying || b.Rebirth > 0, FlagSaved)
		set(b.Sleep, FlagSleep)
	}
	return f
}

type source uint8

const (
	basic  source = iota // a basic attack
	spell                // an ability
	proc                 // spell damage a basic attack carries
	burn                 // spell damage over time: no number on screen, no reveal
	shared               // taken for a linked ally: as it is, and not shared on
)

// Vulnerable reports whether the unit can be hurt at all: cores can't until
// a core defender of theirs has fallen.
func (w *World) Vulnerable(u *Unit) bool { return u.Kind != Core || w.Exposed[u.Team] }

// damage hurts u for src, who may be nil or dead, and returns the health and
// shield it took.
func (w *World) damage(src, u *Unit, amount float64, how source) float64 {
	return w.hit(src, u, amount, cause{how: how, unit: -1})
}

// hit is damage that says more of where it came from, for the recap.
func (w *World) hit(src, u *Unit, amount float64, c cause) float64 {
	how := c.how
	if !u.Alive || amount <= 0 || !w.Vulnerable(u) {
		return 0
	}
	if src != nil && how != shared {
		amount *= src.eff.power
	}
	full := amount
	switch how {
	case basic:
		amount *= 100 / (100 + u.Stats.Armor)
	case spell, proc, burn:
		amount *= 100 / (100 + u.Stats.Ward)
		if u.Kind.Structure() {
			amount *= w.Data.Rules.SpellToStructures
		}
	}
	if how != shared {
		amount *= u.eff.taken
		for i := range u.Buffs {
			if b := &u.Buffs[i]; b.Share > 0 && b.Src != u.ID {
				if friend := w.byID[b.Src]; friend != nil && friend.Alive {
					part := amount * b.Share
					amount -= part
					on := c
					on.how = shared
					w.hit(src, friend, part, on)
				}
			}
		}
	}
	if u.Hero != nil && full > amount && how != shared {
		w.count(u, "blocked", full-amount)
	}
	left := amount
	for i := range u.Buffs {
		b := &u.Buffs[i]
		if b.Store > 0 {
			b.Fuse = min(b.Fuse+amount*b.Store, b.Cap)
		}
		if b.Shield > 0 && left > 0 {
			t := min(b.Shield, left)
			b.Shield -= t
			left -= t
			u.eff.shield -= t
		}
	}
	u.HP -= left
	if u.Hero != nil {
		u.Hero.recall, u.Hero.take = 0, 0
		w.dismount(u)
		w.embroil(u)
		w.remember(src, u, amount, c)
	}
	if u.eff.sleep {
		w.end(u, func(b *Buff) bool { return b.Sleep })
	}

	if how != burn {
		spellish := uint8(0)
		if how != basic {
			spellish = 1
		}
		id := uint16(0)
		if src != nil {
			id = src.ID
		}
		w.emit(Event{Kind: EvHit, Unit: u.ID, Src: id, Arg: spellish, Value: amount, Pos: u.Pos()})
	}
	if src != nil && src.Team != u.Team {
		w.embroil(src)
		src.revealed[u.Team] = max(src.revealed[u.Team], w.Data.Rules.RevealTime)
		if src.Owner != 0 && w.byID[src.Owner] != nil {
			u.blame(src.Owner, w.Time) // what it does counts as its hero's
			w.byID[src.Owner].Hero.Score.Damage += amount
		}
		if src.Hero != nil {
			u.blame(src.ID, w.Time)
			w.count(src, "damage", amount)
			if how != basic {
				w.count(src, "spellDamage", amount)
			}
			src.Hero.Score.Damage += amount
			if u.Hero != nil {
				w.callTowers(src, u)
			}
		}
		switch how {
		case basic:
			w.heal(src, src, amount*src.eff.vamp, true)
		case spell, proc, burn:
			w.heal(src, src, amount*src.eff.spellVamp, true)
		}
	}
	if u.HP <= 0 && !w.saved(u) {
		w.kill(src, u)
	}
	if how == basic && u.Alive && u.eff.thorns > 0 && src != nil {
		w.hit(u, src, full*u.eff.thorns, cause{how: proc, back: true, unit: u.Type})
	}
	return amount
}

// goOff sets off what a buff had a fuse to: it reaches the enemies of
// whoever put it there, around whoever has it.
func (w *World) goOff(u *Unit, b *Buff) {
	src := w.byID[b.Src]
	if src == nil {
		return
	}
	tag := b.Tag >> 3
	slot := tag - 2
	if slot >= 8 && slot < 12 { // what it did to its caster
		slot -= 8
	}
	at := u.Pos()
	w.emit(Event{Kind: EvBlast, Src: src.ID, Unit: src.ID, Arg: slot, Value: b.Blast, Pos: at})
	for _, v := range w.Units {
		if v.Alive && v.Team != src.Team && v.Pos().Dist(at) <= b.Blast+v.Size {
			w.hit(src, v, b.Fuse, cause{how: spell, tag: tag, unit: -1})
		}
	}
}

// saved keeps a unit from dying, if something on it does.
func (w *World) saved(u *Unit) bool {
	if u.eff.undying {
		u.HP = 1
		return true
	}
	if u.eff.rebirth <= 0 {
		return false
	}
	u.HP = u.Stats.Health * u.eff.rebirth
	for i := range u.Buffs {
		u.Buffs[i].Rebirth = 0
	}
	w.sum(u)
	w.emit(Event{Kind: EvSaved, Unit: u.ID, Pos: u.Pos()})
	return true
}

// end takes off a unit the buffs that something is so of.
func (w *World) end(u *Unit, of func(*Buff) bool) {
	for i := range u.Buffs { // they go with the next tick: others may be going through them
		if b := &u.Buffs[i]; b.Left > 0 && of(b) {
			*b = Buff{Src: b.Src, Tag: b.Tag}
		}
	}
	w.sum(u)
}

// harmful reports whether somebody would be glad to be rid of it.
func (b *Buff) harmful() bool {
	return b.Stun || b.Root || b.Taunt || b.Silence || b.Sleep || b.Slow > 0 || b.Vulnerable > 0 || b.HealCut > 0 || b.Burn > 0 ||
		b.Fuse > 0 && b.Store == 0 // one's own steam is no harm
}

func (u *Unit) blame(by uint16, at float64) {
	for i := range u.hurtBy {
		if u.hurtBy[i].by == by {
			u.hurtBy[i].at = at
			return
		}
	}
	u.hurtBy = append(u.hurtBy, hurt{by, at})
}

// heal gives u health back for src and returns how much it was short of.
func (w *World) heal(src, u *Unit, amount float64, quiet bool) float64 {
	if !u.Alive || amount <= 0 || u.Kind.Structure() {
		return 0
	}
	got := min(amount*u.eff.healed, u.Stats.Health-u.HP)
	if got <= 0 {
		return 0
	}
	u.HP += got
	if !quiet {
		w.emit(Event{Kind: EvHeal, Unit: u.ID, Value: got, Pos: u.Pos()})
	}
	if src != nil && src.Hero != nil {
		w.count(src, "healing", got)
		src.Hero.Score.Healing += got
	}
	return got
}

// apply puts effects on u for src. scale is the level's worth.
func (w *World) apply(src, u *Unit, es []data.Effect, scale float64, tag uint8, from Vec) {
	if src != nil && src.Team != u.Team && len(es) > 0 { // even if it does no damage
		w.embroil(src)
		w.embroil(u)
	}
	for i := range es {
		e := es[i]
		if !u.Alive {
			return
		}
		if e.Damage > 0 {
			w.hit(src, u, e.Damage*scale, cause{how: spell, tag: tag, unit: -1})
		}
		if e.Missing > 0 && u.Alive && !u.Kind.Structure() {
			w.hit(src, u, e.Missing*(u.Stats.Health-u.HP), cause{how: spell, tag: tag, unit: -1})
		}
		if e.Cleanse {
			w.end(u, (*Buff).harmful)
		}
		if e.Hurry > 0 && u.Hero != nil {
			for i := range u.Hero.Ready {
				u.Hero.Ready[i] = max(0, u.Hero.Ready[i]-e.Hurry)
			}
		}
		if e.Heal > 0 {
			w.heal(src, u, e.Heal*scale, false)
		}
		if u.Kind.Structure() {
			continue // nothing sticks to a building
		}
		if e.Push != 0 && u.Alive {
			d := u.Pos().Sub(from)
			far := e.Push
			if far < 0 { // to its feet and no further
				far = min(0, max(far, src.Size+u.Size-d.Len()))
			}
			u.carried = e.Reel || u.carried // it may hang over an edge
			u.shove, u.slam, u.slammer = d.Norm().Mul(far), e.Slam, src
			if e.Reel {
				w.emit(Event{Kind: EvLink, Unit: u.ID, Src: src.ID, Arg: tag - 2, Value: float64(src.Type), Pos: u.Pos()})
			}
		}
		if e.Dur <= 0 || !u.Alive {
			continue
		}
		e.Shield *= scale
		e.OnHit *= scale
		e.Regen *= scale
		e.Burn *= scale
		e.Fuse *= scale
		if e.Store > 0 { // Wind's is a share
			e.Cap *= scale
		}
		e.Damage, e.Heal, e.Push, e.Missing, e.Slam, e.Hurry = 0, 0, 0, 0, 0, 0
		e.Reel, e.Cleanse = false, false
		b := Buff{Effect: e, Left: e.Dur, Src: src.ID, Tag: tag<<3 | uint8(i&7)}
		found := false
		for j := range u.Buffs {
			if u.Buffs[j].Src == b.Src && u.Buffs[j].Tag == b.Tag {
				u.Buffs[j], found = b, true
			}
		}
		if !found {
			u.Buffs = append(u.Buffs, b)
		}
		if e.Stun || e.Taunt || e.Sleep {
			u.Swing = 0
			if u.Hero != nil {
				u.Hero.cast = nil
			}
		}
		if e.Silence && u.Hero != nil {
			u.Hero.cast = nil
		}
		w.sum(u)
	}
}

// slamTag marks the stun of being pushed against something; abilities' tags
// are smaller.
const slamTag = 20

// take has a hero's dash bring a unit along, unless that is on a dash of its
// own.
func (w *World) take(u, v *Unit) {
	if !v.Alive || v.Kind.Structure() || v.Hero != nil && v.Hero.dash != nil || v.hauler != 0 {
		return
	}
	v.hauler, v.shove = u.ID, Vec{}
	v.Move.Clear()
	u.Hero.dash.with = append(u.Hero.dash.with, v.ID)
}

// haul moves those a dash brings along as far as it went itself. Over the
// ground, whoever is stopped by something is left there.
func (w *World) haul(d *dashing, by Vec) {
	keep := d.with[:0]
	for _, id := range d.with {
		v := w.byID[id]
		if v == nil || !v.Alive {
			continue
		}
		at := v.Pos()
		if d.ab.Leap {
			v.Move.Place(at.Add(by))
		} else {
			v.Move.Place(w.Grid.Slide(v.Team, at, by))
			if v.Pos().Dist(at) < by.Len()*0.3 {
				continue
			}
		}
		keep = append(keep, id)
	}
	d.with = keep
}

// hauled reports whether somebody's dash is bringing a unit along, and puts
// it down once that is over.
func (w *World) hauled(u *Unit) bool {
	if u.hauler == 0 {
		return false
	}
	if by := w.byID[u.hauler]; by != nil && by.Alive && by.Hero.dash != nil && has(by.Hero.dash.with, u.ID) {
		u.Swing = 0
		return true
	}
	u.hauler = 0
	u.Move.Place(w.Grid.Nearest(u.Team, u.Pos()))
	return false
}

// stepShove carries a unit on with a push or pull, and reports whether one
// is under way. Dashes and leaps aren't moved off their course.
func (w *World) stepShove(u *Unit) bool {
	l := u.shove.Len()
	if l < 1e-6 {
		if u.carried { // down again
			u.carried = false
			u.Move.Place(w.Grid.Nearest(u.Team, u.Pos()))
		}
		return false
	}
	step := min(l, w.Data.Rules.ShoveSpeed*w.Dt)
	d := u.shove.Mul(step / l)
	from := u.Pos()
	u.Swing = 0
	u.shove = u.shove.Sub(d)
	if u.carried {
		if to := from.Add(d); w.Grid.Clear(u.Team, to) {
			u.Move.Place(to)
		} else {
			u.shove = Vec{}
		}
		return true
	}
	u.Move.Place(w.Grid.Slide(u.Team, from, d))
	if u.Pos().Dist(from) < step*0.3 { // against a wall
		u.shove = Vec{}
		if u.slam > 0 && u.slammer != nil {
			w.apply(u.slammer, u, []data.Effect{{Stun: true, Dur: u.slam}}, 1, slamTag, from)
			w.emit(Event{Kind: EvBlast, Unit: u.slammer.ID, Src: u.slammer.ID, Arg: 2, Value: 1, Pos: u.Pos()})
		}
	}
	return true
}

// strike lands a basic attack of src on u.
func (w *World) strike(src, u *Unit, damage float64) {
	w.land(src, u, damage, -1)
}

// land is strike for a shot whose shooter, of the given kind of unit, may be
// gone.
func (w *World) land(src, u *Unit, damage float64, unit int) {
	w.hit(src, u, damage, cause{how: basic, unit: unit})
	if src == nil {
		return
	}
	if src.eff.onHit > 0 {
		w.damage(src, u, src.eff.onHit, proc)
	}
	if src.eff.splash > 0 && !u.Kind.Structure() {
		for _, v := range w.Units {
			if v != u && v.Alive && v.Team == u.Team && !v.Kind.Structure() && v.Pos().Dist(u.Pos()) <= w.Data.Rules.SplashRadius+v.Size {
				w.damage(src, v, damage*src.eff.splash, basic)
			}
		}
		w.emit(Event{Kind: EvBlast, Unit: src.ID, Src: src.ID, Arg: 3, Value: w.Data.Rules.SplashRadius, Pos: u.Pos()})
	}
	for i := range src.Buffs {
		if b := &src.Buffs[i]; b.Wind > 0 && b.AttackSpeed < b.Cap {
			more := min(b.Wind, b.Cap-b.AttackSpeed)
			b.AttackSpeed += more
			src.eff.attackSpeed += more
		}
	}
	if src.Hero != nil {
		w.count(src, "basics", 1)
	}
}

// gap is the distance between a unit's middle and another's edge.
func gap(u, v *Unit) float64 { return u.Pos().Dist(v.Pos()) - v.Size }

// reach is how close u must be to v's edge to attack it.
func (w *World) reach(u, v *Unit) float64 {
	r := u.Stats.Range + u.eff.reach
	if v.Kind.Structure() {
		r += w.Data.Rules.AttackBuildingsGap
	}
	return r
}

// attack has u attack v if it is in reach, and reports whether it was.
func (w *World) attack(u, v *Unit) bool {
	if gap(u, v) > w.reach(u, v) {
		return false
	}
	u.Face = v.Pos().Sub(u.Pos()).Angle()
	u.Walking = false
	if u.Swing > 0 && u.Target == v.ID {
		return true // the arm is up already; stepSwing finishes it
	}
	u.Target = v.ID
	if u.Reload <= 0 && u.Stats.Every > 0 {
		w.dismount(u)
		w.embroil(u)
		pace := 1 / u.eff.attackSpeed
		u.Swing = max(u.Stats.Windup*pace, w.Dt)
		u.Reload = u.Stats.Every * pace
	}
	return true
}

// stepSwing brings a raised arm down. Whatever moves the unit must drop
// Swing to 0 first, which wastes the attack but not the reload.
func (w *World) stepSwing(u *Unit) {
	if u.Swing <= 0 {
		return
	}
	u.Swing -= w.Dt
	if u.Swing > 1e-9 {
		return
	}
	u.Swing = 0
	v := w.byID[u.Target]
	if v == nil || !v.Alive || v.Team == u.Team || gap(u, v) > w.reach(u, v)+1.5 {
		return
	}
	w.show(u)
	w.emit(Event{Kind: EvSwing, Unit: u.ID, Src: v.ID, Pos: u.Pos()})
	d := u.Stats.Damage
	if u.Kind == Tower || u.Kind == Defender {
		r := &w.Data.Rules
		if v.Kind == Hero {
			if u.heatOn != v.ID {
				u.heat, u.heatOn = 0, v.ID
			}
			d *= 1 + u.heat
			u.heat = min(u.heat+r.TowerHeat, r.TowerHeatMax)
		} else {
			u.heat, u.heatOn = 0, 0
		}
	}
	if u.Stats.Shot <= 0 {
		w.strike(u, v, d)
		return
	}
	look := uint8(0)
	if u.Kind.Structure() {
		look = 1
	}
	w.shoot(&Projectile{Team: u.Team, Src: u.ID, Look: look, Pos: u.Pos(), Target: v.ID,
		Dir: v.Pos().Sub(u.Pos()).Norm(), Speed: u.Stats.Shot, Damage: d, unit: u.Type})
}

func (w *World) shoot(p *Projectile) {
	w.nextShot()
	p.ID = w.nextID
	w.Shots = append(w.Shots, p)
}

func (w *World) nextShot() {
	for {
		w.nextID++
		if w.nextID != 0 && w.byID[w.nextID] == nil {
			return
		}
	}
}

func (w *World) stepShots() {
	keep := w.Shots[:0]
	for _, p := range w.Shots {
		if w.stepShot(p) {
			keep = append(keep, p)
		}
	}
	clear(w.Shots[len(keep):])
	w.Shots = keep
}

func (w *World) stepShot(p *Projectile) bool {
	step := p.Speed * w.Dt
	if p.ab == nil {
		v := w.byID[p.Target]
		if v == nil || !v.Alive {
			return false
		}
		d := v.Pos().Sub(p.Pos)
		if to := p.Pos.Add(d.Norm().Mul(min(step, d.Len()))); w.caught(p, p.Pos, to) {
			return false
		}
		if d.Len() <= step+v.Size {
			if p.Look == ShellLook {
				w.emit(Event{Kind: EvShell, Unit: v.ID, Arg: uint8(p.Team), Pos: v.Pos()})
			}
			w.land(w.byID[p.Src], v, p.Damage, p.unit)
			return false
		}
		p.Dir = d.Norm()
		p.Pos = p.Pos.Add(p.Dir.Mul(step))
		return true
	}
	a := p.Pos
	src := w.byID[p.Src]
	if p.home {
		if src == nil || !src.Alive {
			return false
		}
		d := src.Pos().Sub(a)
		if d.Len() <= step+src.Size {
			return false
		}
		p.Dir, p.Left = d.Norm(), step
	}
	step = min(step, p.Left)
	p.Pos = a.Add(p.Dir.Mul(step))
	p.Left -= step
	p.flown += step
	if w.caught(p, a, p.Pos) {
		return false
	}
	from := a // what is pushed goes the way of the bolt, what is pulled to the caster
	if src != nil {
		from = src.Pos()
	}
	for _, u := range w.along(a, p.Pos, p.ab.Radius) {
		if u.ID == p.Src || has(p.hit, u.ID) {
			continue
		}
		es := p.ab.Foe
		if u.Team == p.Team {
			es = p.ab.Friend
			if u.Kind.Structure() || u.Kind == Creep {
				continue // heals and shields are for heroes
			}
		}
		if len(es) == 0 || !w.Vulnerable(u) {
			continue
		}
		p.hit = append(p.hit, u.ID)
		w.apply(src, u, es, p.scale*(1+p.ab.Far*p.flown), p.Look, from)
		if !p.ab.Pierce {
			return false
		}
	}
	if p.home {
		return true
	}
	wall := w.Grid.At(p.Pos) == nav.Wall && (!p.ab.Through || w.Grid.Outside(p.Pos))
	if wall && p.bounces > 0 && p.Left > 1e-6 {
		p.bounces--
		p.Dir = w.Grid.Bounce(a, p.Dir.Mul(step)).Norm()
		p.Pos = a
		return true
	}
	if wall || p.Left <= 1e-6 {
		p.home, p.hit = p.ab.Back, nil
		return p.home
	}
	return true
}

// caught reports whether an enemy's field stops a shot on its way from a to
// b. Whoever shoots from inside it isn't kept from it, and no field stops
// towers or shells.
func (w *World) caught(p *Projectile, a, b Vec) bool {
	if p.Look == 1 || p.Look == ShellLook {
		return false
	}
	for _, f := range w.Fields {
		if f.ab.Catch && f.Team != p.Team && a.Dist(f.Pos) > f.ab.Radius && b.Dist(f.Pos) <= f.ab.Radius {
			w.emit(Event{Kind: EvCaught, Unit: f.Src, Src: p.Src, Pos: b})
			return true
		}
	}
	return false
}

// along lists the units whose edge comes within r of the line a to b, the
// nearest to a first.
func (w *World) along(a, b Vec, r float64) []*Unit {
	d := b.Sub(a)
	l2 := d.Dot(d)
	var out []*Unit
	var at []float64
	for _, u := range w.Units {
		if !u.Alive {
			continue
		}
		t := 0.0
		if l2 > 0 {
			t = min(1, max(0, u.Pos().Sub(a).Dot(d)/l2))
		}
		if a.Add(d.Mul(t)).Dist(u.Pos()) > r+u.Size {
			continue
		}
		i := len(out)
		out, at = append(out, u), append(at, t)
		for i > 0 && at[i-1] > t {
			out[i], at[i] = out[i-1], at[i-1]
			i--
		}
		out[i], at[i] = u, t
	}
	return out
}

func has(l []uint16, id uint16) bool {
	for _, x := range l {
		if x == id {
			return true
		}
	}
	return false
}

// spread keeps creeps from standing in one another. Heroes walk through
// everyone, which keeps the client's prediction of its own hero right.
func (w *World) spread() {
	for i, u := range w.Units {
		if u.Kind != Creep || !u.Alive {
			continue
		}
		for _, v := range w.Units[i+1:] {
			if v.Kind != Creep || !v.Alive {
				continue
			}
			d := v.Pos().Sub(u.Pos())
			need := u.Size + v.Size
			if math.Abs(d.X) > need || math.Abs(d.Y) > need {
				continue
			}
			l := d.Len()
			if l >= need {
				continue
			}
			if l < 1e-3 {
				d, l = Vec{X: 0.01, Y: float64(int(v.ID)%3-1) * 0.01}, 0.01
			}
			push := d.Mul((need - l) / l * 0.15)
			u.Move.Pos = w.Grid.Slide(u.Team, u.Pos(), push.Mul(-1))
			v.Move.Pos = w.Grid.Slide(v.Team, v.Pos(), push)
		}
	}
}
