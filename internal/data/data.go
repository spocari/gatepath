// Package data loads the numbers and lists the game is made of: rules, unit
// stats, heroes and maps. Nothing here is code to balance in; change the
// JSON files next to it (and the maps folder) instead.
package data

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"reflect"
	"strconv"
	"strings"
)

//go:embed patch.json rules.json units.json pickups.json heroes
var files embed.FS

// Rules are the numbers of the match itself. Times are in seconds,
// distances in tiles.
type Rules struct {
	TickRate     int     `json:"tickRate"`     // simulation steps a second
	SnapshotRate int     `json:"snapshotRate"` // snapshots a second to each client
	TeamSize     int     `json:"teamSize"`
	PickTime     float64 `json:"pickTime"`     // seconds to pick a hero before a match
	ARAMChoices  int     `json:"aramChoices"`  // heroes dealt to each player to pick from in ARAM
	WarmUp       float64 `json:"warmUp"`       // seconds behind shut gates before the match begins; 0 for none
	SplashRadius float64 `json:"splashRadius"` // how far around a target basic attacks that splash reach
	NoticeRadius float64 `json:"noticeRadius"` // how close heroes and buildings notice someone hidden
	ShoveSpeed   float64 `json:"shoveSpeed"`   // of being pushed or pulled, tiles a second

	ImproveLevels []int   `json:"improveLevels"` // levels that improve one ability
	UltimateLevel int     `json:"ultimateLevel"` // pick one of two ultimates
	FinalLevel    int     `json:"finalLevel"`    // pick an ultimate upgrade or a feature
	XPBase        float64 `json:"xpBase"`        // for level 2
	XPStep        float64 `json:"xpStep"`        // more for each level after
	XPPassive     float64 `json:"xpPassive"`     // a second, to every hero
	XPHeroBase    float64 `json:"xpHeroBase"`    // for beating a hero, plus XPHeroLevel for each of its levels
	XPHeroLevel   float64 `json:"xpHeroLevel"`
	// A death's experience: this share goes to every hero of the other team,
	// wherever they are; the rest to each who is within XPRadius or helped
	// beat a hero, times the number in XPSplit for how many they are.
	XPShared      float64   `json:"xpShared"`
	XPRadius      float64   `json:"xpRadius"`
	XPSplit       []float64 `json:"xpSplit"`
	AbilityGrowth float64   `json:"abilityGrowth"` // more damage, healing and shield per level

	RespawnBase      float64 `json:"respawnBase"`
	RespawnPerLevel  float64 `json:"respawnPerLevel"`
	RespawnPerMinute float64 `json:"respawnPerMinute"` // of the match, after the first RespawnGrowsFrom
	RespawnGrowsFrom float64 `json:"respawnGrowsFrom"` // minutes
	RespawnMax       float64 `json:"respawnMax"`
	RecallTime       float64 `json:"recallTime"` // seconds of standing still that bring a hero back to spawn
	RecapTime        float64 `json:"recapTime"`  // how many seconds before a death its recap goes back
	FountainRadius   float64 `json:"fountainRadius"`
	FountainHeal     float64 `json:"fountainHeal"` // share of health a second

	TowersToOpenGate   int     `json:"towersToOpenGate"`  // fallen towers that open a gatepath
	DefendersToOpen    int     `json:"defendersToOpen"`   // fallen core defenders that expose the core
	SpellToStructures  float64 `json:"spellToStructures"` // share of spell damage structures take
	TowerHeat          float64 `json:"towerHeat"`         // more damage for each hit in a row on one hero
	TowerHeatMax       float64 `json:"towerHeatMax"`
	RevealTime         float64 `json:"revealTime"`         // hurting someone shows you to them this long
	AttackBuildingsGap float64 `json:"attackBuildingsGap"` // how big a structure is to walk up to

	Pings   Pings       `json:"pings"`
	Jeers   Jeers       `json:"taunts"`
	Points  Points      `json:"points"`
	Pickups PickupRules `json:"pickups"`
	Springs SpringRules `json:"springs"`
	Orbs    OrbRules    `json:"orbs"`
	Mount   MountRules  `json:"mount"`

	WaveFirst float64  `json:"waveFirst"`
	WaveEvery float64  `json:"waveEvery"`
	Wave      []string `json:"wave"`    // creeps in each lane
	BigWave   []string `json:"bigWave"` // instead, every BigEvery waves
	BigEvery  int      `json:"bigEvery"`
	CreepGrow float64  `json:"creepGrow"` // share stronger each minute
}

// MountRules are how heroes mount up to get about faster.
type MountRules struct {
	Calm    float64 `json:"calm"`    // seconds out of combat before a hero can
	Channel float64 `json:"channel"` // seconds of standing still it takes
	Speed   float64 `json:"speed"`   // share faster it goes then; of this and other haste the strongest counts
}

// Points are the rules for places that teams take by standing on them.
type Points struct {
	Take float64 `json:"take"` // seconds for one hero alone
	More float64 `json:"more"` // this much faster for each other one
	Fade float64 `json:"fade"` // seconds a taking broken off takes to be forgotten
}

// PickupRules say when pickups appear at the map's spots and how they are
// taken.
type PickupRules struct {
	First  float64 `json:"first"`  // seconds into the match
	Every  float64 `json:"every"`  // seconds from one time to the next
	Take   float64 `json:"take"`   // seconds of standing still, unhurt
	Radius float64 `json:"radius"` // how close to the spot
}

// OrbRules are for the healing orbs that some creeps leave.
type OrbRules struct {
	Heal  float64 `json:"heal"`  // share of their full health that heroes get
	Reach float64 `json:"reach"` // how far from whoever takes it
	Touch float64 `json:"touch"` // how close to its edge a hero takes it
	Own   float64 `json:"own"`   // seconds it is for the killers' side only
	Free  float64 `json:"free"`  // seconds it is anybody's after that, before it is gone
}

// SpringRules say how a map's springs throw a hero.
type SpringRules struct {
	Wait   float64 `json:"wait"`   // seconds of standing still on one
	Radius float64 `json:"radius"` // how close to it
	Speed  float64 `json:"speed"`  // through the air, in tiles a second
}

// Pings are the marks players put on the map for their team.
type Pings struct {
	Burst float64 `json:"burst"` // as many as this at once,
	Every float64 `json:"every"` // then one in so many seconds
	Shown float64 `json:"shown"` // seconds on the map
	// How long bots act on each kind, once they are there.
	Look    float64 `json:"look"`
	Help    float64 `json:"help"`
	Defend  float64 `json:"defend"`
	Attack  float64 `json:"attack"`
	Retreat float64 `json:"retreat"`
}

// Jeers are the taunts players show everybody.
type Jeers struct {
	Burst float64 `json:"burst"` // as many as this at once,
	Every float64 `json:"every"` // then one in so many seconds
	Shown float64 `json:"shown"` // seconds over the hero
	// What bots do about them: how likely they taunt for a takedown, answer an
	// enemy's or fall for it; for how many seconds they are after them then, and
	// how many go by before they take notice of another.
	Boast float64 `json:"boast"`
	Reply float64 `json:"reply"`
	Bait  float64 `json:"bait"`
	Mad   float64 `json:"mad"`
	Cool  float64 `json:"cool"`
}

// Stats are what a unit has before any effect on it.
type Stats struct {
	Health    float64 `json:"health"`
	Regen     float64 `json:"regen"`  // health a second
	Armor     float64 `json:"armor"`  // against basic damage: x takes 100/(100+x)
	Ward      float64 `json:"ward"`   // against spell damage
	Damage    float64 `json:"damage"` // of a basic attack
	Range     float64 `json:"range"`
	Every     float64 `json:"every"`  // seconds between basic attacks
	Windup    float64 `json:"windup"` // of them before the hit or shot
	Shot      float64 `json:"shot"`   // projectile speed; 0 hits at once
	Speed     float64 `json:"speed"`
	Sight     float64 `json:"sight"`
	Vamp      float64 `json:"vamp"`      // share of basic damage dealt that heals
	SpellVamp float64 `json:"spellVamp"` // the same for spells
}

// Unit is a creep, a structure or something a pickup summons.
type Unit struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"` // creep, tower, defender, core or turret
	Model string  `json:"model"`
	Size  float64 `json:"size"`           // radius to be hit
	XP    float64 `json:"xp"`             // to each enemy hero near its death
	Mend  float64 `json:"mend,omitempty"` // turret: healing a second for its side's heroes within Range
	Tend  float64 `json:"tend,omitempty"` // creep: healing a second for each other creep and summoned unit of its side within Range
	Orb   bool    `json:"orb,omitempty"`  // creep: leaves a healing orb when killed
	Stats
}

// Effect is something that happens to a unit: at once (Damage, Heal,
// Push) or for Dur seconds (all the rest). Shares are 0..1.
type Effect struct {
	Damage float64 `json:"damage,omitempty"` // spell damage
	Heal   float64 `json:"heal,omitempty"`
	Push   float64 `json:"push,omitempty"` // tiles away from the source; negative pulls, but never past it
	// Missing is spell damage: this share of the health the target has lost.
	Missing float64 `json:"missing,omitempty"`
	Reel    bool    `json:"reel,omitempty"`    // Push goes over cliffs too, though not through walls and shut gates
	Slam    float64 `json:"slam,omitempty"`    // pushed against something, it is stunned for so many seconds
	Cleanse bool    `json:"cleanse,omitempty"` // ends everything harmful on it
	Hurry   float64 `json:"hurry,omitempty"`   // seconds off what its abilities still have to wait

	Dur         float64 `json:"dur,omitempty"`
	Shield      float64 `json:"shield,omitempty"`
	Stun        bool    `json:"stun,omitempty"`
	Root        bool    `json:"root,omitempty"`
	Taunt       bool    `json:"taunt,omitempty"` // must attack the source
	Slow        float64 `json:"slow,omitempty"`
	Haste       float64 `json:"haste,omitempty"`
	Mitigate    float64 `json:"mitigate,omitempty"`   // takes this much less damage
	Vulnerable  float64 `json:"vulnerable,omitempty"` // takes this much more
	HealCut     float64 `json:"healCut,omitempty"`    // is healed this much less
	Vamp        float64 `json:"vamp,omitempty"`
	SpellVamp   float64 `json:"spellVamp,omitempty"`
	AttackSpeed float64 `json:"attackSpeed,omitempty"`
	Power       float64 `json:"power,omitempty"`      // deals this much more damage
	SpellPower  float64 `json:"spellPower,omitempty"` // its abilities do, heal and shield this much more
	OnHit       float64 `json:"onHit,omitempty"`      // spell damage added to basic attacks
	Regen       float64 `json:"regen,omitempty"`      // healing a second
	Burn        float64 `json:"burn,omitempty"`       // spell damage a second
	Share       float64 `json:"share,omitempty"`      // damage the source takes for it
	Thorns      float64 `json:"thorns,omitempty"`     // share of each basic attack that goes back to who struck, as spell damage
	Silence     bool    `json:"silence,omitempty"`    // can't cast
	Hide        bool    `json:"hide,omitempty"`       // unseen by the enemy except close up, until it strikes or casts
	Undying     bool    `json:"undying,omitempty"`    // stops at 1 health
	Sleep       bool    `json:"sleep,omitempty"`      // a stun that ends with the next damage
	Reach       float64 `json:"reach,omitempty"`      // tiles further for basic attacks
	Splash      float64 `json:"splash,omitempty"`     // share of each basic attack that hits those around the target too
	Rebirth     float64 `json:"rebirth,omitempty"`    // dying uses it up instead, and leaves this share of health
	Wind        float64 `json:"wind,omitempty"`       // each basic attack that hits adds this to AttackSpeed, up to Cap
	Fuse        float64 `json:"fuse,omitempty"`       // when Dur is over it goes off: spell damage to the source's enemies within Blast of whoever has it
	Store       float64 `json:"store,omitempty"`      // this share of the damage taken is added to Fuse, up to Cap
	Cap         float64 `json:"cap,omitempty"`        // the most that Wind or Store fill up to
	Blast       float64 `json:"blast,omitempty"`      // how far Fuse reaches
}

// Ability is one thing a hero casts.
type Ability struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Text     string  `json:"text"`
	Kind     string  `json:"kind"`  // direct, support, mobility or ultimate
	Shape    string  `json:"shape"` // bolt, area, around, unit, dash or trap
	Range    float64 `json:"range"` // how far it is aimed, flies or dashes
	Cooldown float64 `json:"cooldown"`
	Windup   float64 `json:"windup"` // standing still before it goes off

	Speed    float64 `json:"speed,omitempty"`    // bolt, dash
	Radius   float64 `json:"radius,omitempty"`   // area, around; a bolt's or dash's half width
	Pierce   bool    `json:"pierce,omitempty"`   // a bolt or dash goes on through units
	Leap     bool    `json:"leap,omitempty"`     // a dash crosses walls and cliffs
	Delay    float64 `json:"delay,omitempty"`    // area: before the first pulse
	Pulses   int     `json:"pulses,omitempty"`   // area, around: how many times (0 is once)
	Interval float64 `json:"interval,omitempty"` // between pulses
	Land     float64 `json:"land,omitempty"`     // dash: radius Foe and Friend reach where it ends; trap: the same when it springs
	Back     bool    `json:"back,omitempty"`     // a bolt comes back to the caster, reaching everyone again
	Bounce   int     `json:"bounce,omitempty"`   // a bolt goes back off this many walls
	Through  bool    `json:"through,omitempty"`  // a bolt goes on through walls
	Far      float64 `json:"far,omitempty"`      // a bolt does this much more, as a share, for each tile it has flown
	Hops     int     `json:"hops,omitempty"`     // unit: goes on to this many more of the same side,
	Hop      float64 `json:"hop,omitempty"`      // each within this far of the last
	Join     bool    `json:"join,omitempty"`     // unit: the caster springs to an ally's side, at Speed
	Swap     bool    `json:"swap,omitempty"`     // unit: the caster and an ally change places
	Leave    float64 `json:"leave,omitempty"`    // dash: Foe and Friend are for those within this far of where it began, Pulses times
	Catch    bool    `json:"catch,omitempty"`    // around: for Life, stops what enemies shoot into it, but for towers
	Life     float64 `json:"life,omitempty"`     // trap: seconds it lies there for an enemy hero to come within Radius
	Recoil   float64 `json:"recoil,omitempty"`   // a bolt throws the caster this far the other way
	Carry    bool    `json:"carry,omitempty"`    // a dash takes enemies it hits along to its end
	Tow      float64 `json:"tow,omitempty"`      // a dash takes allied heroes along who are this close when it begins

	Summon *Summon `json:"summon,omitempty"` // area: puts units where it is aimed

	Foe    []Effect `json:"foe,omitempty"`    // to enemies it reaches
	Friend []Effect `json:"friend,omitempty"` // to allies it reaches, the caster too for area and around
	Caster []Effect `json:"caster,omitempty"` // to the caster, when it goes off
}

// Mod changes one number of an ability, adds an effect to it, or changes
// one of the hero's stats.
type Mod struct {
	Slot   int     `json:"slot"` // ability 0..2, 3 the ultimate, -1 the hero's stats
	Path   string  `json:"path"` // such as cooldown, foe.0.damage, health; or foe, friend, caster to add Effect
	Add    float64 `json:"add,omitempty"`
	Mul    float64 `json:"mul,omitempty"` // 1.2 is a fifth more; 0 leaves it
	Set    *bool   `json:"set,omitempty"` // for yes or no fields
	Effect *Effect `json:"effect,omitempty"`
}

// Quest is something to do before an upgrade gives the rest of what it has.
type Quest struct {
	Count string  `json:"count"` // damage, spellDamage, healing, blocked, kills, takedowns, creeps, basics, casts
	Goal  float64 `json:"goal"`
	Text  string  `json:"text"` // what finishing it gives
	Mods  []Mod   `json:"mods"`
}

// Upgrade is one choice at a level.
type Upgrade struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Text  string `json:"text"`
	Mods  []Mod  `json:"mods"`
	Quest *Quest `json:"quest,omitempty"`
}

// Ultimate is one of a hero's two ultimates, with its last upgrade.
type Ultimate struct {
	Ability
	Final Upgrade `json:"final"`
}

// Hero is a character.
type Hero struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Role      string      `json:"role"` // tank, support or damage
	Text      string      `json:"text"`
	Model     string      `json:"model"`
	Color     string      `json:"color"` // of its magic, as rrggbb
	Size      float64     `json:"size"`
	Stats     Stats       `json:"stats"`
	Growth    Stats       `json:"growth"` // added each level
	Abilities [3]Ability  `json:"abilities"`
	Tiers     [][]Upgrade `json:"tiers"` // one row for each of Rules.ImproveLevels
	Ultimates [2]Ultimate `json:"ultimates"`
	Feature   Upgrade     `json:"feature"` // the other choice at Rules.FinalLevel
}

// Pickup is an ability that lies on the map for whoever takes it, to be cast
// once. Its shape is area or around; radius 0 reaches nobody but the caster.
type Pickup struct {
	Ability
	Home bool `json:"home,omitempty"` // takes the caster to spawn
}

// Summon is units that fight for whoever called them. A creep follows its
// hero, a turret stays.
type Summon struct {
	Unit  string  `json:"unit"`
	Count int     `json:"count"`
	Life  float64 `json:"life"` // seconds until they are gone
}

// MaxPickups is the most kinds of pickup there can be.
const MaxPickups = 8

// Set is everything a match needs.
type Set struct {
	Patch   string `json:"-"` // what this state of the game is called, for internal/stats
	Rules   Rules
	Units   []Unit
	Heroes  []Hero
	Pickups []Pickup
}

// Load reads and checks the built-in data.
func Load() (*Set, error) { return LoadFS(files) }

// LoadFS reads and checks data laid out as the built-in data is.
func LoadFS(fsys fs.FS) (*Set, error) {
	s := &Set{}
	var patch struct {
		Name string `json:"name"`
	}
	if err := read(fsys, "patch.json", &patch); err != nil {
		return nil, err
	}
	if s.Patch = patch.Name; s.Patch == "" {
		return nil, fmt.Errorf("patch.json: the patch has no name")
	}
	if err := read(fsys, "rules.json", &s.Rules); err != nil {
		return nil, err
	}
	if err := read(fsys, "units.json", &s.Units); err != nil {
		return nil, err
	}
	if err := read(fsys, "pickups.json", &s.Pickups); err != nil {
		return nil, err
	}
	names, err := fs.Glob(fsys, "heroes/*.json") // sorted, so indexes agree everywhere
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		var h Hero
		if err := read(fsys, n, &h); err != nil {
			return nil, err
		}
		s.Heroes = append(s.Heroes, h)
	}
	return s, s.Check()
}

func read(fsys fs.FS, name string, v any) error {
	f, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields() // a typo in a balance change must not pass silently
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// Unit returns the index of a unit by id, or -1.
func (s *Set) Unit(id string) int {
	for i := range s.Units {
		if s.Units[i].ID == id {
			return i
		}
	}
	return -1
}

// Hero returns the index of a hero by id, or -1.
func (s *Set) Hero(id string) int {
	for i := range s.Heroes {
		if s.Heroes[i].ID == id {
			return i
		}
	}
	return -1
}

// Check looks for mistakes in the data. Clients run it on what a server sends.
func (s *Set) Check() error {
	r := &s.Rules
	if r.TickRate <= 0 || r.SnapshotRate <= 0 || r.TickRate%r.SnapshotRate != 0 {
		return fmt.Errorf("rules: tickRate must be a multiple of snapshotRate")
	}
	if r.PickTime <= 0 || r.ShoveSpeed <= 0 {
		return fmt.Errorf("rules: pickTime and shoveSpeed must be above 0")
	}
	if r.ARAMChoices < 1 || r.ARAMChoices > len(s.Heroes) {
		return fmt.Errorf("rules: aramChoices must be from 1 to the number of heroes")
	}
	if r.WarmUp < 0 || r.WarmUp > 600 {
		return fmt.Errorf("rules: warmUp must be from 0 to 600")
	}
	if r.RecapTime <= 0 {
		return fmt.Errorf("rules: recapTime must be above 0")
	}
	if r.RecallTime <= 0 {
		return fmt.Errorf("rules: recallTime must be above 0")
	}
	if m := r.Mount; m.Calm <= 0 || m.Channel <= 0 || m.Speed <= 0 {
		return fmt.Errorf("rules: mount needs calm, channel and speed above 0")
	}
	if r.Pings.Burst < 1 || r.Pings.Every <= 0 {
		return fmt.Errorf("rules: pings need a burst of 1 or more, and every above 0")
	}
	if j := r.Jeers; j.Burst < 1 || j.Every <= 0 || j.Shown <= 0 {
		return fmt.Errorf("rules: taunts need a burst of 1 or more, and every and shown above 0")
	}
	if j := r.Jeers; min(j.Boast, j.Reply, j.Bait, j.Mad, j.Cool) < 0 || j.Boast > 1 || j.Reply+j.Bait > 1 {
		return fmt.Errorf("rules: taunts need boast, and reply and bait together, from 0 to 1, and mad and cool not below 0")
	}
	if r.Points.Take <= 0 || r.Points.Fade <= 0 {
		return fmt.Errorf("rules: points need take and fade above 0")
	}
	if p := r.Pickups; p.First <= 0 || p.Every <= 0 || p.Take <= 0 || p.Radius <= 0 {
		return fmt.Errorf("rules: pickups need first, every, take and radius above 0")
	}
	if o := &r.Orbs; min(o.Heal, o.Reach, o.Touch, o.Own, o.Free) <= 0 || o.Heal > 1 {
		return fmt.Errorf("rules: orbs need all their numbers above 0, and heal at most 1")
	}
	if r.XPShared < 0 || r.XPShared > 1 {
		return fmt.Errorf("rules: xpShared must be from 0 to 1")
	}
	if len(r.XPSplit) == 0 {
		return fmt.Errorf("rules: xpSplit is empty")
	}
	for _, id := range append(append([]string{}, r.Wave...), r.BigWave...) {
		if i := s.Unit(id); i < 0 || s.Units[i].Kind != "creep" {
			return fmt.Errorf("rules: wave has %q, which is not a creep", id)
		}
	}
	for _, id := range []string{"tower", "defender", "core"} {
		if s.Unit(id) < 0 {
			return fmt.Errorf("units: no %q", id)
		}
	}
	if len(s.Heroes) == 0 || len(s.Units) > 255 {
		return fmt.Errorf("need at least one hero and at most 255 units")
	}
	if len(s.Pickups) > MaxPickups {
		return fmt.Errorf("%d pickups; the most is %d", len(s.Pickups), MaxPickups)
	}
	for i := range s.Pickups {
		if err := s.checkPickup(&s.Pickups[i]); err != nil {
			return fmt.Errorf("pickup %s: %w", s.Pickups[i].ID, err)
		}
	}
	for i := range s.Heroes {
		if err := s.Heroes[i].check(r); err != nil {
			return fmt.Errorf("hero %s: %w", s.Heroes[i].ID, err)
		}
		for _, a := range s.Heroes[i].all() {
			if a.Summon != nil && a.Shape != "area" {
				return fmt.Errorf("hero %s: %s summons, so it needs the shape area", s.Heroes[i].ID, a.ID)
			}
			if err := s.checkSummon(&a); err != nil {
				return fmt.Errorf("hero %s: %s: %w", s.Heroes[i].ID, a.ID, err)
			}
		}
	}
	return nil
}

func (s *Set) checkPickup(p *Pickup) error {
	if p.ID == "" || p.Shape != "area" && p.Shape != "around" {
		return fmt.Errorf("it needs an id, and the shape area or around, not %q", p.Shape)
	}
	if len(p.Foe)+len(p.Friend) > 0 && p.Radius <= 0 {
		return fmt.Errorf("foe and friend need a radius")
	}
	if len(p.Caster) > 0 && len(p.Foe)+len(p.Friend) > 0 {
		return fmt.Errorf("it can't have caster beside foe or friend") // they would renew each other
	}
	return s.checkSummon(&p.Ability)
}

func (s *Set) checkSummon(a *Ability) error {
	if a.Summon == nil {
		return nil
	}
	i := s.Unit(a.Summon.Unit)
	if i < 0 || s.Units[i].Kind != "creep" && s.Units[i].Kind != "turret" {
		return fmt.Errorf("summons %q, which is neither a creep nor a turret", a.Summon.Unit)
	}
	if a.Summon.Count < 1 || a.Summon.Count > 10 || a.Summon.Life <= 0 {
		return fmt.Errorf("it needs a count from 1 to 10, and life")
	}
	return nil
}

var counts = map[string]bool{"damage": true, "spellDamage": true, "healing": true, "blocked": true,
	"kills": true, "takedowns": true, "creeps": true, "basics": true, "casts": true}

// all lists a hero's abilities, both ultimates too.
func (h *Hero) all() []Ability {
	return []Ability{h.Abilities[0], h.Abilities[1], h.Abilities[2], h.Ultimates[0].Ability, h.Ultimates[1].Ability}
}

func (h *Hero) check(r *Rules) error {
	if h.Role != "tank" && h.Role != "support" && h.Role != "damage" {
		return fmt.Errorf("role %q", h.Role)
	}
	if _, err := strconv.ParseUint(h.Color, 16, 24); err != nil || len(h.Color) != 6 {
		return fmt.Errorf("color %q is not rrggbb", h.Color)
	}
	want := [3]string{"direct", "support", "mobility"}
	for i, a := range h.Abilities {
		if a.Kind != want[i] {
			return fmt.Errorf("ability %d is %q, not %q", i+1, a.Kind, want[i])
		}
	}
	for _, a := range h.all() {
		switch a.Shape {
		case "bolt", "area", "around", "unit", "dash":
		case "trap":
			if a.Life <= 0 || a.Radius <= 0 || a.Land <= 0 {
				return fmt.Errorf("trap %s needs life, radius and land", a.ID)
			}
		default:
			return fmt.Errorf("ability %s has shape %q", a.ID, a.Shape)
		}
		if a.Leave > 0 && a.Land > 0 {
			return fmt.Errorf("dash %s can't both leave and land", a.ID)
		}
		if a.Catch && (a.Shape != "around" || a.Life <= 0 || a.Radius <= 0) {
			return fmt.Errorf("%s catches: it needs to be around, with life and radius", a.ID)
		}
		if (a.Shape == "bolt" || a.Shape == "dash" || a.Join) && a.Speed <= 0 {
			return fmt.Errorf("ability %s needs speed", a.ID)
		}
		if a.Recoil > 0 && a.Shape != "bolt" || (a.Carry || a.Tow > 0) && a.Shape != "dash" {
			return fmt.Errorf("%s: recoil is for bolts, carry and tow are for dashes", a.ID)
		}
		if a.Carry && (a.Land > 0 || a.Leave > 0) {
			return fmt.Errorf("dash %s hits nobody on its way, so it can't carry them", a.ID)
		}
		for _, es := range [][]Effect{a.Foe, a.Friend, a.Caster} {
			for _, e := range es {
				if (e.Fuse > 0 || e.Store > 0) && (e.Blast <= 0 || e.Dur <= 0) {
					return fmt.Errorf("%s: what goes off needs blast and dur", a.ID)
				}
				if (e.Wind > 0 || e.Store > 0) && (e.Cap <= 0 || e.Dur <= 0) || e.Wind > 0 && e.Store > 0 {
					return fmt.Errorf("%s: wind or store, not both, need cap and dur", a.ID)
				}
			}
		}
	}
	if len(h.Tiers) != len(r.ImproveLevels) {
		return fmt.Errorf("%d tiers for %d levels", len(h.Tiers), len(r.ImproveLevels))
	}
	// Try every upgrade on a copy, so a wrong path is found here and not in
	// the middle of a match.
	try := func(u Upgrade, ult int) error {
		mods := u.Mods
		if u.Quest != nil {
			if !counts[u.Quest.Count] || u.Quest.Goal <= 0 {
				return fmt.Errorf("upgrade %s: quest counts %q to %g", u.ID, u.Quest.Count, u.Quest.Goal)
			}
			mods = append(append([]Mod{}, mods...), u.Quest.Mods...)
		}
		k := NewKit(h)
		k.Abilities[3] = h.Ultimates[ult].Ability.Clone()
		for _, m := range mods {
			if err := k.Apply(m); err != nil {
				return fmt.Errorf("upgrade %s: %w", u.ID, err)
			}
		}
		return nil
	}
	for _, t := range h.Tiers {
		if len(t) < 2 || len(t) > 3 {
			return fmt.Errorf("a tier has %d choices, not 2 or 3", len(t))
		}
		for _, u := range t {
			if err := try(u, 0); err != nil {
				return err
			}
		}
	}
	for i := range h.Ultimates {
		if err := try(h.Ultimates[i].Final, i); err != nil {
			return err
		}
	}
	return try(h.Feature, 0)
}

// Clone copies an ability so that upgrades to it stay with one hero.
func (a Ability) Clone() Ability {
	a.Foe = append([]Effect(nil), a.Foe...)
	a.Friend = append([]Effect(nil), a.Friend...)
	a.Caster = append([]Effect(nil), a.Caster...)
	if a.Summon != nil {
		s := *a.Summon
		a.Summon = &s
	}
	return a
}

// Kit is one player's own copy of a hero, as upgraded so far.
type Kit struct {
	Base      Stats
	Growth    Stats
	Abilities [4]Ability // the fourth is the ultimate, once picked
}

// NewKit copies a hero's stats and abilities.
func NewKit(h *Hero) *Kit {
	k := &Kit{Base: h.Stats, Growth: h.Growth}
	for i, a := range h.Abilities {
		k.Abilities[i] = a.Clone()
	}
	return k
}

// Apply makes one change to the kit.
func (k *Kit) Apply(m Mod) error {
	var root reflect.Value
	switch {
	case m.Slot == -1:
		root = reflect.ValueOf(&k.Base).Elem()
	case m.Slot >= 0 && m.Slot < len(k.Abilities):
		root = reflect.ValueOf(&k.Abilities[m.Slot]).Elem()
	default:
		return fmt.Errorf("slot %d", m.Slot)
	}
	v := root
	for part := range strings.SplitSeq(m.Path, ".") {
		switch v.Kind() {
		case reflect.Struct:
			f, ok := byTag(v, part)
			if !ok {
				return fmt.Errorf("no %q in %q", part, m.Path)
			}
			v = f
		case reflect.Slice:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= v.Len() {
				return fmt.Errorf("no %q in %q", part, m.Path)
			}
			v = v.Index(i)
		case reflect.Pointer:
			if v.IsNil() {
				return fmt.Errorf("nothing at %q", m.Path)
			}
			f, ok := byTag(v.Elem(), part)
			if !ok {
				return fmt.Errorf("no %q in %q", part, m.Path)
			}
			v = f
		default:
			return fmt.Errorf("%q goes too deep", m.Path)
		}
	}
	switch v.Kind() {
	case reflect.Float64:
		x := v.Float() + m.Add
		if m.Mul != 0 {
			x *= m.Mul
		}
		v.SetFloat(x)
	case reflect.Int:
		v.SetInt(v.Int() + int64(m.Add))
	case reflect.Bool:
		if m.Set == nil {
			return fmt.Errorf("%q needs set", m.Path)
		}
		v.SetBool(*m.Set)
	case reflect.Slice:
		if m.Effect == nil {
			return fmt.Errorf("%q needs an effect", m.Path)
		}
		v.Set(reflect.Append(v, reflect.ValueOf(*m.Effect)))
	default:
		return fmt.Errorf("%q can't be changed", m.Path)
	}
	return nil
}

func byTag(v reflect.Value, name string) (reflect.Value, bool) {
	t := v.Type()
	for i := range t.NumField() {
		tag, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if tag == name {
			return v.Field(i), true
		}
	}
	return reflect.Value{}, false
}

// At is the kit's stats at a level.
func (k *Kit) At(level int) Stats {
	s, g, n := k.Base, k.Growth, float64(level-1)
	s.Health += g.Health * n
	s.Regen += g.Regen * n
	s.Armor += g.Armor * n
	s.Ward += g.Ward * n
	s.Damage += g.Damage * n
	s.Every /= 1 + g.Every*n // growth of Every is attack speed
	s.Speed += g.Speed * n
	return s
}
