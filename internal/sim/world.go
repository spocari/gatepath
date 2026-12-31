// Package sim is the game itself: a match as one World stepped at a fixed
// rate. It knows nothing of networks, screens or scripts; the match server
// feeds it orders and reads what happened.
//
// The same seed, map, data and orders give the same match on one kind of
// machine, which the tests rely on. (Lockstep across kinds of machine would
// also need floating point that never fuses multiplies; see docs/DESIGN.md.)
package sim

import (
	"fmt"
	"math/rand/v2"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
)

// Vec is a place on the map.
type Vec = nav.Vec

// Kind is what a unit is.
type Kind uint8

const (
	Hero Kind = iota
	Creep
	Tower
	Defender
	Core
	Turret // summoned, stands for a while
)

// Structure reports whether the kind stands still.
func (k Kind) Structure() bool { return k >= Tower }

var kinds = map[string]Kind{"creep": Creep, "tower": Tower, "defender": Defender, "core": Core, "turret": Turret}

// Unit is anything with health.
type Unit struct {
	ID    uint16
	Kind  Kind
	Type  int // index in Set.Units, or Set.Heroes for a hero
	Team  int
	Lane  int
	Gate  int // of a tower: its gatepath
	Size  float64
	Move  nav.Mover
	Face  float64
	Alive bool

	HP    float64
	Stats data.Stats // at this level, before effects
	Buffs []Buff
	eff   effects // Buffs added up, kept current each step

	shove    Vec     // still to be pushed or pulled
	carried  bool    // through the air, not over the ground
	slam     float64 // seconds it is stunned for if that ends against something
	slammer  *Unit   // who by
	Swing    float64 // seconds left before a basic attack goes off
	Reload   float64 // seconds before the next may start
	Target   uint16  // whom it is attacking
	Walking  bool    // for show
	revealed [2]float64
	Seen     [2]bool // which teams see it
	hurtBy   []hurt  // enemy heroes who hurt it lately
	heat     float64 // tower: how hard it has warmed to one hero
	heatOn   uint16
	aggro    uint16 // tower: an enemy hero who hurt a hero under it
	aggroT   float64
	way      int // creep: next point of its lane
	think    float64

	Owner uint16  // the hero who summoned it, 0 for the rest
	life  float64 // summoned: seconds left
	from  int     // summoned: the slot that did, as in Blow
	mend  float64 // healing a second for its side's heroes in reach
	tend  float64 // the same for its side's creeps and summoned units

	hauler uint16 // the hero whose dash is taking it along

	Hero *HeroState // for heroes
}

type hurt struct {
	by uint16
	at float64
}

// Pos is where the unit is.
func (u *Unit) Pos() Vec { return u.Move.Pos }

// Projectile is a basic attack's shot or an ability's bolt in the air.
type Projectile struct {
	ID     uint16
	Team   int
	Src    uint16
	Look   uint8 // for the client: 0 basic, 1 tower, 2.. ability slot + 2, or ShellLook
	Pos    Vec
	Dir    Vec
	Speed  float64
	Target uint16 // homing on this unit, for basic attacks
	Damage float64
	Left   float64 // bolts: tiles still to fly
	ab     *data.Ability
	hit    []uint16
	scale  float64
	home   bool // on its way back

	bounces int     // walls it still goes back off
	flown   float64 // tiles behind it
	unit    int     // basic attacks: the kind of unit that shot it
}

// ShellLook is the Look of what a map's script fires (see Shell).
const ShellLook = 255

// Field is an ability that stays on the ground a while.
type Field struct {
	ID     uint16
	Team   int
	Src    uint16
	Slot   uint8
	Pos    Vec
	ab     data.Ability
	scale  float64
	next   float64
	left   int
	follow bool
	life   float64 // seconds a trap waits, or something else stays after its last pulse
}

// Trap reports whether the field waits for somebody to step on it, unseen
// by the other team.
func (f *Field) Trap() bool { return f.ab.Shape == "trap" }

// Radius is how far the field reaches.
func (f *Field) Radius() float64 { return f.ab.Radius }

// EventKind says what an Event is.
type EventKind uint8

const (
	EvHit      EventKind = iota // Src hurt Unit by Value; Arg 1 for spell damage
	EvHeal                      // Unit healed by Value
	EvCast                      // Unit cast slot Arg at Pos
	EvSwing                     // Unit struck or shot at another
	EvDeath                     // Unit died; Src did it
	EvLevel                     // Unit reached level Value
	EvQuest                     // Unit finished quest Text
	EvGate                      // gatepath Arg opened
	EvExposed                   // team Arg's core can be hurt
	EvAnnounce                  // Text for everyone
	EvEnd                       // team Arg won
	EvBlast                     // slot Arg went off at Pos with radius Value; Src cast it
	EvRespawn                   // Unit is back
	EvLink                      // slot Arg of hero type Value went from Src on to Unit
	EvSaved                     // Unit would have died, but for a rebirth
	EvCall                      // Unit's player pinged CallKind Arg at Pos, on Src if that isn't 0
	EvAnswer                    // Unit acts on a ping of CallKind Arg
	EvCaught                    // what Src shot was stopped at Pos
	EvRecall                    // Unit began a return to spawn at Pos; with Arg 1 it left from there or came back there
	EvLaid                      // pickup Arg lies at every spot
	EvTook                      // Unit took pickup Arg at Pos
	EvPoint                     // point Arg went to team Value, -1 for nobody; Unit took it
	EvBegin                     // the match begins: gates let their own team through
	EvFire                      // team Arg's cannon at Pos fired a shell at the building Unit
	EvShell                     // a shell of team Arg's came down on Unit at Pos
	EvSpring                    // a spring at Pos threw Unit; with Arg 1 it came down there
	EvOrb                       // Unit took a healing orb at Pos
	EvMount                     // Unit began to mount up at Pos; with Arg 1 it did, with 2 it is on foot again
	EvJeer                      // Unit's player made JeerKind Arg, for all to see
)

// Event is something that happened in a step, for clients to show and
// scripts to hear.
type Event struct {
	Kind  EventKind
	Unit  uint16
	Src   uint16
	Arg   uint8
	Value float64
	Pos   Vec
	Text  string
}

// Global reports whether every player hears of the event wherever it was.
func (e *Event) Global() bool {
	switch e.Kind {
	case EvGate, EvExposed, EvAnnounce, EvEnd, EvPoint, EvLaid, EvBegin, EvFire, EvShell, EvJeer:
		return true
	}
	return false
}

// World is a match under way.
type World struct {
	Data *data.Set
	Map  *mapfile.Map
	Grid *nav.Grid

	Tick   int
	Time   float64 // seconds since the match began; below 0 while warming up
	Dt     float64
	Units  []*Unit // in order of ID
	Shots  []*Projectile
	Fields []*Field
	Events []Event // of the last step
	Heroes []*Unit // by seat; never removed
	Calls  []Call  // fresh pings, oldest first
	Points []Point // as the map has them
	Spots  []Spot  // for pickups, as the map has them
	Orbs   []Orb   // lying about, oldest first

	Exposed [2]bool // cores that can be hurt
	Winner  int     // -1 while it goes on
	Fallen  [2]int  // structures each team has lost

	rng    *rand.Rand
	nextID uint16
	callID int // the last call's
	toldID int // the last one told of
	byID   map[uint16]*Unit
	fallen []int // towers lost, by gatepath

	nextLay float64 // when pickups appear next
	laid    int     // which did last, -1 before
}

// Seat is a player's place in a match.
type Seat struct {
	Team int
	Hero int // index in Set.Heroes
}

// New sets a match up.
func New(set *data.Set, m *mapfile.Map, seats []Seat, seed uint64) (*World, error) {
	g, err := m.Grid()
	if err != nil {
		return nil, err
	}
	w := &World{Data: set, Map: m, Grid: g, Dt: 1 / float64(set.Rules.TickRate), Winner: -1,
		rng: rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15)), byID: map[uint16]*Unit{},
		fallen: make([]int, len(m.Gatepaths)), nextLay: set.Rules.Pickups.First, laid: -1}
	for i, s := range seats {
		if s.Hero < 0 || s.Hero >= len(set.Heroes) || s.Team < 0 || s.Team > 1 {
			return nil, fmt.Errorf("seat %d: hero %d, team %d", i, s.Hero, s.Team)
		}
		h := &set.Heroes[s.Hero]
		u := w.add(&Unit{Kind: Hero, Type: s.Hero, Team: s.Team, Lane: -1, Size: h.Size,
			Hero: &HeroState{Seat: i, Level: 1, Kit: data.NewKit(h), Ult: -1, Held: -1, calls: set.Rules.Pings.Burst, jeers: set.Rules.Jeers.Burst}})
		u.Stats = u.Hero.Kit.At(1)
		u.HP = u.Stats.Health
		u.Move.Place(w.SpawnPoint(s.Team, i))
		w.Heroes = append(w.Heroes, u)
	}
	build := func(id string, team, lane, gate int, at mapfile.XY) {
		t := set.Unit(id)
		d := &set.Units[t]
		u := w.add(&Unit{Kind: kinds[d.Kind], Type: t, Team: team, Lane: lane, Gate: gate, Size: d.Size,
			Stats: d.Stats, HP: d.Health})
		u.Move.Place(at.Vec())
		u.Seen = [2]bool{true, true}
	}
	for i, gp := range m.Gatepaths {
		for _, t := range gp.Towers {
			build("tower", gp.Team, gp.Lane, i, t)
		}
	}
	for _, d := range m.Defenders {
		build("defender", d.Team, d.Lane, -1, d.At)
	}
	build("core", 0, -1, -1, m.Core)
	build("core", 1, -1, -1, m.Core1)
	for _, u := range w.Units {
		w.sum(u)
	}
	for _, p := range m.Points {
		w.Points = append(w.Points, Point{Point: p, Pos: p.At.Vec(), Team: -1, By: -1, Opens: p.From})
	}
	for _, p := range m.Pickups {
		w.Spots = append(w.Spots, Spot{Pos: p.Vec(), Kind: -1, Known: [2]int{-1, -1}})
	}
	w.look()
	if t := set.Rules.WarmUp; t > 0 {
		w.Time, g.Shut = -t, true
	}
	return w, nil
}

// Warming reports whether the match is yet to begin. Until then heroes can
// walk about behind their first gates, which are shut to them too, but not
// cast, and nothing comes to them or the map.
func (w *World) Warming() bool { return w.Grid.Shut }

// Wait is how many seconds are left until the match begins, 0 once it has.
func (w *World) Wait() float64 {
	if !w.Warming() {
		return 0
	}
	return max(w.Dt, w.Dt-w.Time)
}

// Clock is how long the match has gone on, 0 before it begins.
func (w *World) Clock() float64 { return max(0, w.Time) }

// Begin ends the warm-up, early if there is some left.
func (w *World) Begin() {
	if w.Warming() {
		w.Time, w.Grid.Shut = 0, false
		w.emit(Event{Kind: EvBegin})
	}
}

func (w *World) add(u *Unit) *Unit {
	for {
		w.nextID++
		if w.nextID != 0 && w.byID[w.nextID] == nil {
			break
		}
	}
	u.ID = w.nextID
	u.Alive = true
	w.byID[u.ID] = u
	w.Units = append(w.Units, u)
	return u
}

// Unit finds a unit by id, or nil if it is gone.
func (w *World) Unit(id uint16) *Unit { return w.byID[id] }

// SpawnPoint is where a seat's hero appears.
func (w *World) SpawnPoint(team, seat int) Vec {
	p, side := w.Map.Spawn.Vec(), 1.4
	if team == 1 { // turned half around, as everything of theirs
		p, side = w.Map.Spawn1.Vec(), -1.4
	}
	p.X += float64(seat%w.Data.Rules.TeamSize-1) * side
	return w.Grid.Nearest(team, p)
}

func (w *World) emit(e Event) { w.Events = append(w.Events, e) }

// Rand is the match's own source of chance, so that a seed settles it.
func (w *World) Rand() *rand.Rand { return w.rng }

// Announce shows a line to every player.
func (w *World) Announce(text string) { w.emit(Event{Kind: EvAnnounce, Text: text}) }

// BeginStep starts a step: orders and scripts come after it, Step finishes
// it.
func (w *World) BeginStep() {
	w.Events = w.Events[:0]
	w.Tick++
	if w.Time > -w.Dt/2 {
		w.Begin()
	}
	w.Time += w.Dt
}

// Step moves the match on by one tick.
func (w *World) Step() {
	if w.Winner >= 0 {
		return
	}
	w.stepCalls()
	w.stepJeers()
	for _, u := range w.Units {
		if u.Alive {
			w.tickUnit(u)
		}
	}
	for i := range w.Heroes {
		w.stepHero(w.Heroes[w.turn(i, len(w.Heroes))])
	}
	for i := range w.Units {
		u := w.Units[w.turn(i, len(w.Units))]
		if !u.Alive {
			continue
		}
		switch {
		case u.Kind == Creep:
			w.stepCreep(u)
		case u.Kind == Tower || u.Kind == Defender || u.Kind == Turret:
			w.stepTower(u)
		}
	}
	w.spread()
	w.stepShots()
	w.stepFields()
	w.stepPoints()
	w.stepSprings()
	w.stepPickups()
	w.stepOrbs()
	if w.Tick%3 == 0 {
		w.look()
	}
	w.sweep()
}

// turn takes units front to back on one tick and back to front on the next,
// so that going first favours neither team.
func (w *World) turn(i, n int) int {
	if w.Tick%2 == 0 {
		return i
	}
	return n - 1 - i
}

// sweep forgets dead creeps and structures.
func (w *World) sweep() {
	keep := w.Units[:0]
	for _, u := range w.Units {
		if u.Alive || u.Kind == Hero {
			keep = append(keep, u)
		} else {
			delete(w.byID, u.ID)
		}
	}
	clear(w.Units[len(keep):])
	w.Units = keep
}

// tickUnit runs a unit's clocks: effects, regeneration, reloading.
func (w *World) tickUnit(u *Unit) {
	dt := w.Dt
	if u.life > 0 {
		if u.life -= dt; u.life <= 0 {
			w.expire(u)
			return
		}
	}
	for i := 0; i < len(u.Buffs); i++ { // Burn can end the unit, and its Buffs with it
		b := &u.Buffs[i]
		b.Left -= dt
		from, regen := w.byID[b.Src], b.Regen
		if regen > 0 {
			w.heal(from, u, regen*dt, true)
		}
		if b.Burn > 0 {
			w.hit(from, u, b.Burn*dt, cause{how: burn, tag: b.Tag >> 3, unit: -1})
		}
	}
	if !u.Alive {
		return
	}
	keep := u.Buffs[:0]
	var off []Buff
	for _, b := range u.Buffs {
		if b.Left <= 0 && b.Fuse > 0 {
			off = append(off, b)
		}
		if b.Left > 0 && (b.Shield > 0 || !b.OnlyShield()) {
			keep = append(keep, b)
		}
	}
	u.Buffs = keep
	w.sum(u)
	u.Reload = max(0, u.Reload-dt)
	u.HP = min(u.Stats.Health, u.HP+u.Stats.Regen*dt)
	for t := range u.revealed {
		u.revealed[t] = max(0, u.revealed[t]-dt)
	}
	for i := range off { // last: it may be the end of the unit
		w.goOff(u, &off[i])
	}
}

// look works out what each team sees.
func (w *World) look() {
	for _, u := range w.Units {
		if u.Kind.Structure() && u.Kind != Turret {
			continue // no secret where these are
		}
		u.Seen = [2]bool{}
		u.Seen[u.Team] = true
		foe := 1 - u.Team
		if !u.Alive {
			continue
		}
		if u.eff.hide {
			u.Seen[foe] = w.bumped(foe, u)
			continue
		}
		u.Seen[foe] = u.revealed[foe] > 0 || w.TeamSees(foe, u.Pos())
	}
	for i := range w.Spots {
		s := &w.Spots[i]
		for t := range s.Known {
			if s.Known[t] != s.Kind && w.TeamSees(t, s.Pos) {
				s.Known[t] = s.Kind
			}
		}
	}
}

// bumped reports whether a team has someone so close to a hidden unit that
// they notice it. Its heroes and buildings do; creeps have no eye for it.
func (w *World) bumped(team int, u *Unit) bool {
	for _, v := range w.Units {
		if v.Team == team && v.Alive && v.Kind != Creep && gap(u, v) <= w.Data.Rules.NoticeRadius && w.Grid.Sees(v.Pos(), u.Pos()) {
			return true
		}
	}
	return false
}

// TeamSees reports whether a team sees a place.
func (w *World) TeamSees(team int, p Vec) bool {
	for _, v := range w.Units {
		if v.Team == team && v.Alive && v.Pos().Dist(p) <= v.Stats.Sight && w.Grid.Sees(v.Pos(), p) {
			return true
		}
	}
	return false
}
