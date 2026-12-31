package sim

import (
	"math"

	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// HeroState is what a hero has beyond other units.
type HeroState struct {
	Seat         int
	Kit          *data.Kit
	Level        int
	XP           float64    // towards the next level
	XPAll, XPOwn float64    // all it ever got, and the part for being in on kills
	Ready        [4]float64 // seconds until each ability can be cast
	Ult          int        // which ultimate was picked, -1 before
	Picks        []Pick     // choices the player still has to make, oldest first
	Taken        []string   // upgrades taken
	Quests       []QuestState
	Respawn      float64 // seconds left dead
	Order        nav.Order
	Score        Score
	Recap        Recap   // of its last death
	blows        []Blow  // since it came to life, the last of them
	Held         int     // the pickup it can cast, an index in Set.Pickups, or -1
	take         float64 // seconds it has been at taking one
	wind         float64 // seconds it has stood on a spring
	stood        Vec     // where it was a step ago
	cast         *casting
	dash         *dashing
	casts        int
	calls        float64  // pings it may make now
	jeers        float64  // taunts it may make now
	jeer         JeerKind // the one it is about to make, counted from 1, or 0
	JeerAt       float64  // when it last made one
	recall       float64  // seconds until it is back at spawn, 0 without a return under way
	mounting     float64  // seconds until it is mounted, 0 when not at it
	mounted      bool
	fray         float64 // seconds until it counts as out of combat
	tried        uint16  // the last Home or Mount order acted on: one broken off doesn't start again
}

// Score is what the scoreboard shows.
type Score struct {
	Kills, Deaths, Assists, Creeps int
	Damage, Healing                float64
}

// PickKind says what a level lets the player choose.
type PickKind uint8

const (
	PickImprove  PickKind = iota // Tier's upgrades
	PickUltimate                 // the two ultimates
	PickFinal                    // the ultimate's last upgrade, or the feature
)

// Pick is a choice waiting to be made.
type Pick struct {
	Kind PickKind
	Tier int
}

// QuestState is a quest under way.
type QuestState struct {
	ID    string
	Quest *data.Quest
	Have  float64
	Done  bool
}

type casting struct {
	slot   int
	ab     data.Ability // as it was when cast
	left   float64
	aim    Vec
	target uint16
}

type dashing struct {
	slot  int
	ab    data.Ability
	dir   Vec
	left  float64
	hit   []uint16
	with  []uint16 // whom it brings along
	scale float64
	flung bool // by a spring
}

// Order gives a seat's hero its order until the next one.
func (w *World) Order(seat int, o nav.Order) {
	if seat < 0 || seat >= len(w.Heroes) || !o.Valid() {
		return
	}
	w.Heroes[seat].Hero.Order = o
}

// Hold is how long the hero can't walk for: casting, stunned or striking.
// Negative means a dash is carrying it.
func (u *Unit) Hold() float64 {
	h := u.Hero
	if h.dash != nil || u.shove != (Vec{}) || u.hauler != 0 {
		return -1
	}
	t := 0.0
	if h.cast != nil {
		t = h.cast.left
	}
	t = max(t, u.Swing)
	for i := range u.Buffs {
		if b := &u.Buffs[i]; b.Stun || b.Sleep || b.Root || b.Taunt {
			t = max(t, b.Left)
		}
	}
	return t
}

func (w *World) stepHero(u *Unit) {
	h, dt := u.Hero, w.Dt
	for i := range h.Ready {
		h.Ready[i] = max(0, h.Ready[i]-dt)
	}
	if !w.Warming() {
		w.gain(u, w.Data.Rules.XPPassive*dt)
	}
	h.fray = max(0, h.fray-dt)
	if !u.Alive {
		h.recall = 0
		h.Respawn -= dt
		if h.Respawn <= 0 {
			w.revive(u)
		}
		return
	}
	if home := w.SpawnPoint(u.Team, h.Seat); u.Pos().Dist(home) <= w.Data.Rules.FountainRadius {
		w.heal(nil, u, u.Stats.Health*w.Data.Rules.FountainHeal*dt, true)
	}
	u.Walking = false
	moved := h.dash != nil || u.shove != (Vec{}) || u.hauler != 0
	held := u.eff.stun || u.eff.taunt != 0
	busy := moved || held || h.cast != nil
	if h.Order.Kind != nav.Home || busy {
		h.recall = 0
	}
	if h.Order.Kind != nav.Mount || busy {
		h.mounting = 0
	}
	if moved || held || u.eff.root {
		w.dismount(u)
	}
	if h.dash != nil {
		u.shove = Vec{}
		w.stepDash(u)
		return
	}
	if w.hauled(u) || w.stepShove(u) {
		return
	}
	if u.eff.stun {
		return
	}
	if u.eff.taunt != 0 {
		if v := w.byID[u.eff.taunt]; v != nil && v.Alive {
			w.stepSwing(u)
			if u.Swing <= 0 && !w.attack(u, v) {
				w.walk(u, v.Pos(), 0.5)
			}
			return
		}
	}
	if h.cast != nil {
		h.cast.left -= dt
		if h.cast.left <= 0 {
			c := *h.cast
			h.cast = nil
			w.release(u, c)
		}
		return
	}

	o := h.Order
	if u.Swing > 0 {
		// Walking somewhere else drops the arm; going on attacking doesn't.
		if o.Kind == nav.Dir || o.Kind == nav.Point || o.Kind == nav.Attack && o.Target != u.Target {
			u.Swing = 0
		} else {
			w.stepSwing(u)
			return
		}
	}
	switch o.Kind {
	case nav.Dir:
		if !u.eff.root {
			u.Move.Dir(w.Grid, u.Team, o.At, u.Speed()*dt)
			u.Face, u.Walking = o.At.Angle(), true
		}
	case nav.Point:
		w.walk(u, o.At, 0.05)
	case nav.Attack:
		v := w.byID[o.Target]
		if v == nil || !w.CanTarget(u, v) {
			h.Order = nav.Order{}
			return
		}
		if !w.attack(u, v) {
			w.walk(u, v.Pos(), 0.5)
		}
	case nav.AttackMove:
		if v := w.nearest(u, 0); v != nil {
			w.attack(u, v)
		} else {
			w.walk(u, o.At, 0.05)
		}
	case nav.Home, nav.Mount:
		if o.Kind == nav.Home && w.stepRecall(u) || o.Kind == nav.Mount && w.stepMount(u) {
			return
		}
		fallthrough // broken off: like any hero without an order
	case nav.Idle:
		u.Move.Clear()
		if h.mounted { // it gets off to attack only when told to
			return
		}
		if v := w.nearest(u, 0); v != nil {
			w.attack(u, v)
		}
	}
}

// stepRecall brings a hero ordered home nearer to it, and reports whether it
// is busy with that. Moving, acting, being hurt or held breaks it off; then it
// takes another order to start again.
func (w *World) stepRecall(u *Unit) bool {
	h, home := u.Hero, w.SpawnPoint(u.Team, u.Hero.Seat)
	if h.Order.Target != h.tried {
		h.tried = h.Order.Target
		if u.Pos().Dist(home) > w.Data.Rules.FountainRadius {
			h.recall = w.Data.Rules.RecallTime
			w.emit(Event{Kind: EvRecall, Unit: u.ID, Pos: u.Pos()})
		}
	}
	if h.recall <= 0 {
		return false
	}
	u.Move.Clear()
	if h.recall -= w.Dt; h.recall > 1e-9 {
		return true
	}
	h.recall, h.Order = 0, nav.Order{}
	w.emit(Event{Kind: EvRecall, Unit: u.ID, Arg: 1, Pos: u.Pos()})
	w.dismount(u)
	u.Move.Place(home)
	w.emit(Event{Kind: EvRecall, Unit: u.ID, Arg: 1, Pos: home})
	return true
}

// Returning is how much of its return to spawn a hero has done, 0 without one.
func (w *World) Returning(u *Unit) float64 {
	if u.Hero == nil || u.Hero.recall <= 0 {
		return 0
	}
	return max(0.004, 1-u.Hero.recall/w.Data.Rules.RecallTime)
}

// CanTarget reports whether u may attack v: an enemy that is alive, seen
// and able to be hurt.
func (w *World) CanTarget(u, v *Unit) bool {
	return v.Alive && v.Team != u.Team && v.Seen[u.Team] && w.Vulnerable(v)
}

// nearest picks whom u should attack without being told: the closest enemy
// within its reach and more, heroes before the rest.
func (w *World) nearest(u *Unit, more float64) *Unit {
	if v := w.byID[u.Target]; v != nil && w.CanTarget(u, v) && gap(u, v) <= w.reach(u, v) {
		return v // keep at it
	}
	var best *Unit
	bd := math.Inf(1)
	for _, v := range w.Units {
		if !w.CanTarget(u, v) {
			continue
		}
		d := gap(u, v)
		if d > w.reach(u, v)+more {
			continue
		}
		if v.Kind == Hero {
			d -= 100
		}
		if d < bd {
			best, bd = v, d
		}
	}
	return best
}

func (w *World) walk(u *Unit, to Vec, slack float64) {
	if u.eff.root || u.eff.stun {
		return
	}
	if u.Move.To(w.Grid, u.Team, to, u.Speed()*w.Dt, slack) {
		return
	}
	u.Walking = true
	if d, ok := u.Move.Heading(); ok && d.Len() > 0.01 {
		u.Face = d.Angle()
	}
}

func (w *World) revive(u *Unit) {
	u.Alive = true
	u.HP = u.Stats.Health
	u.Buffs, u.hurtBy, u.Hero.blows = nil, nil, nil
	u.Swing, u.Reload, u.Target, u.shove, u.carried, u.hauler = 0, 0, 0, Vec{}, false, 0
	u.Hero.Respawn, u.Hero.Order, u.Hero.fray = 0, nav.Order{}, 0
	u.Move.Place(w.SpawnPoint(u.Team, u.Hero.Seat))
	w.sum(u)
	w.emit(Event{Kind: EvRespawn, Unit: u.ID, Pos: u.Pos()})
}

// Need is the experience that leads from a level to the next.
func (w *World) Need(level int) float64 {
	return w.Data.Rules.XPBase + w.Data.Rules.XPStep*float64(level-1)
}

// gain gives a hero experience.
func (w *World) gain(u *Unit, xp float64) {
	h := u.Hero
	h.XPAll += xp
	h.XP += xp
	for h.XP >= w.Need(h.Level) {
		h.XP -= w.Need(h.Level)
		h.Level++
		old := u.Stats.Health
		w.restat(u)
		if u.Alive {
			u.HP += u.Stats.Health - old
		}
		r := &w.Data.Rules
		for i, l := range r.ImproveLevels {
			if l == h.Level {
				h.Picks = append(h.Picks, Pick{PickImprove, i})
			}
		}
		if h.Level == r.UltimateLevel {
			h.Picks = append(h.Picks, Pick{Kind: PickUltimate})
		}
		if h.Level == r.FinalLevel {
			h.Picks = append(h.Picks, Pick{Kind: PickFinal})
		}
		w.emit(Event{Kind: EvLevel, Unit: u.ID, Value: float64(h.Level), Pos: u.Pos()})
	}
}

func (w *World) restat(u *Unit) {
	u.Stats = u.Hero.Kit.At(u.Hero.Level)
	w.sum(u)
}

// Choices are what a pick offers a hero.
func (w *World) Choices(u *Unit, p Pick) []data.Upgrade {
	d := &w.Data.Heroes[u.Type]
	switch p.Kind {
	case PickImprove:
		return d.Tiers[p.Tier]
	case PickUltimate:
		var out []data.Upgrade
		for _, x := range d.Ultimates {
			out = append(out, data.Upgrade{ID: x.ID, Name: x.Name, Text: x.Text})
		}
		return out
	}
	if u.Hero.Ult < 0 {
		return nil
	}
	return []data.Upgrade{d.Ultimates[u.Hero.Ult].Final, d.Feature}
}

// Choose takes option i of the oldest pick waiting, and reports whether
// there was one.
func (w *World) Choose(seat, i int) bool {
	if seat < 0 || seat >= len(w.Heroes) {
		return false
	}
	u := w.Heroes[seat]
	h := u.Hero
	if len(h.Picks) == 0 {
		return false
	}
	p := h.Picks[0]
	cs := w.Choices(u, p)
	if i < 0 || i >= len(cs) {
		return false
	}
	h.Picks = h.Picks[1:]
	c := cs[i]
	h.Taken = append(h.Taken, c.ID)
	if p.Kind == PickUltimate {
		h.Ult = i
		h.Kit.Abilities[3] = w.Data.Heroes[u.Type].Ultimates[i].Ability.Clone()
		return true
	}
	w.improve(u, c.Mods)
	if c.Quest != nil {
		h.Quests = append(h.Quests, QuestState{ID: c.ID, Quest: c.Quest})
	}
	return true
}

func (w *World) improve(u *Unit, mods []data.Mod) {
	old := u.Stats.Health
	for _, m := range mods {
		_ = u.Hero.Kit.Apply(m) // checked when the data was loaded
	}
	w.restat(u)
	if u.Alive {
		u.HP += max(0, u.Stats.Health-old)
	}
}

// count moves a hero's quests on.
func (w *World) count(u *Unit, what string, n float64) {
	if u.Hero == nil {
		return
	}
	for i := range u.Hero.Quests {
		q := &u.Hero.Quests[i]
		if q.Done || q.Quest.Count != what {
			continue
		}
		q.Have += n
		if q.Have >= q.Quest.Goal {
			q.Have, q.Done = q.Quest.Goal, true
			w.improve(u, q.Quest.Mods)
			w.emit(Event{Kind: EvQuest, Unit: u.ID, Text: q.ID, Pos: u.Pos()})
		}
	}
}

// kill ends a unit and pays for it.
func (w *World) kill(src, u *Unit) {
	r := &w.Data.Rules
	u.Alive, u.HP, u.Swing = false, 0, 0
	u.Buffs = nil
	id := uint16(0)
	if src != nil {
		id = src.ID
	}
	w.emit(Event{Kind: EvDeath, Unit: u.ID, Src: id, Pos: u.Pos()})
	foe := 1 - u.Team

	xp := 0.0
	in := map[*Unit]bool{} // enemy heroes in on it
	if u.Kind == Hero {
		h := u.Hero
		h.Score.Deaths++
		w.settle(h)
		h.cast, h.dash = nil, nil
		h.mounted, h.mounting = false, 0
		h.Held, h.take = -1, 0
		h.Order = nav.Order{}
		h.Respawn = min(r.RespawnBase+r.RespawnPerLevel*float64(h.Level)+r.RespawnPerMinute*max(0, w.Time/60-r.RespawnGrowsFrom), r.RespawnMax)
		xp = r.XPHeroBase + r.XPHeroLevel*float64(h.Level)
		// The kill goes to whoever struck last, or else hurt it last.
		killer := id
		if v := w.byID[id]; v == nil || v.Hero == nil {
			killer = 0
			at := w.Time - 8
			for _, b := range u.hurtBy {
				if b.at > at {
					killer, at = b.by, b.at
				}
			}
		}
		if k := w.byID[killer]; k != nil && k.Hero != nil {
			in[k] = true
			k.Hero.Score.Kills++
			w.count(k, "kills", 1)
			w.count(k, "takedowns", 1)
		}
		for _, b := range u.hurtBy {
			if v := w.byID[b.by]; v != nil && b.by != killer && b.at > w.Time-8 {
				in[v] = true
				v.Hero.Score.Assists++
				w.count(v, "takedowns", 1)
			}
		}
		u.hurtBy = nil
	} else {
		xp = w.Data.Units[u.Type].XP
		if src != nil && src.Hero != nil && u.Kind == Creep {
			src.Hero.Score.Creeps++
			w.count(src, "creeps", 1)
		}
	}
	// Most of it goes to the whole team, near or far, dead or alive. The rest
	// is for those who stood by or helped.
	for _, v := range w.Heroes {
		if v.Team == foe {
			if v.Alive && v.Pos().Dist(u.Pos()) <= r.XPRadius {
				in[v] = true
			}
			w.gain(v, xp*r.XPShared)
		}
	}
	for _, v := range w.Heroes {
		if in[v] {
			own := xp * (1 - r.XPShared) * r.XPSplit[min(len(in), len(r.XPSplit))-1]
			v.Hero.XPOwn += own
			w.gain(v, own)
		}
	}

	switch u.Kind {
	case Creep:
		if w.Data.Units[u.Type].Orb {
			w.Orbs = append(w.Orbs, Orb{Pos: u.Pos(), Team: foe})
		}
	case Tower:
		w.Fallen[u.Team]++
		w.fallen[u.Gate]++
		if w.fallen[u.Gate] >= min(r.TowersToOpenGate, len(w.Map.Gatepaths[u.Gate].Towers)) {
			w.OpenGate(u.Gate)
		}
	case Defender:
		w.Fallen[u.Team]++
		lost := 0
		for _, d := range w.Map.Defenders {
			if d.Team == u.Team {
				lost++
			}
		}
		for _, v := range w.Units {
			if v.Kind == Defender && v.Team == u.Team && v.Alive {
				lost--
			}
		}
		if lost >= r.DefendersToOpen && !w.Exposed[u.Team] {
			w.Exposed[u.Team] = true
			w.emit(Event{Kind: EvExposed, Arg: uint8(u.Team)})
		}
	case Core:
		w.Win(foe)
	}
}

// OpenGate opens a gatepath for everyone.
func (w *World) OpenGate(i int) {
	if i < 0 || i >= len(w.Grid.Gates) || w.Grid.Gates[i].Open {
		return
	}
	w.Grid.Gates[i].Open = true
	w.emit(Event{Kind: EvGate, Arg: uint8(i)})
}

// Win ends the match.
func (w *World) Win(team int) {
	if w.Winner < 0 {
		w.Winner = team
		w.emit(Event{Kind: EvEnd, Arg: uint8(team)})
	}
}

// Casting reports whether a hero is winding an ability up.
func (u *Unit) Casting() bool { return u.Hero != nil && u.Hero.cast != nil }
