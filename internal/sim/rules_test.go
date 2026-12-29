package sim

import (
	"math"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/maps"
)

// arena is a match with a hero for each id, team 0's then team 1's, placed
// a little apart in the middle of the west lane.
func arena(t *testing.T, team0, team1 []string) *World {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := mapfile.Load(maps.FS, maps.Default)
	if err != nil {
		t.Fatal(err)
	}
	var seats []Seat
	for team, ids := range [][]string{team0, team1} {
		for _, id := range ids {
			seats = append(seats, Seat{Team: team, Hero: set.Hero(id)})
		}
	}
	w, err := New(set, m, seats, 1)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	for i, u := range w.Heroes {
		y := 42.0
		if u.Team == 1 {
			y = 38
		}
		u.Move.Place(Vec{X: 6 + float64(i%3)*1.5, Y: y})
		u.Hero.Order = nav.Order{Kind: nav.Stop}
	}
	w.look()
	return w
}

func run(w *World, seconds float64) (all []Event) {
	for range int(math.Round(seconds / w.Dt)) {
		w.BeginStep()
		w.Step()
		all = append(all, w.Events...)
	}
	return all
}

func count(es []Event, k EventKind) (n int) {
	for _, e := range es {
		if e.Kind == k {
			n++
		}
	}
	return n
}

func (w *World) find(k Kind, team, lane int) (out []*Unit) {
	for _, u := range w.Units {
		if u.Kind == k && u.Team == team && u.Lane == lane {
			out = append(out, u)
		}
	}
	return out
}

func TestStructures(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	for team := range 2 {
		for lane := range 2 {
			if n := len(w.find(Tower, team, lane)); n != 4 {
				t.Errorf("team %d lane %d has %d towers, not two gatepaths of two", team, lane, n)
			}
			if n := len(w.find(Defender, team, lane)); n != 1 {
				t.Errorf("team %d lane %d has %d core defenders", team, lane, n)
			}
		}
	}
	me := w.Heroes[0]
	core := w.find(Core, 1, -1)[0]
	if w.damage(me, core, 1e6, basic) != 0 {
		t.Fatal("hurt a core with both its defenders up")
	}
	ts := w.find(Tower, 1, 0)
	g := ts[0].Gate
	w.damage(me, ts[0], 1e6, basic)
	if w.Grid.Gates[g].Open {
		t.Error("the gate opened with one tower still up")
	}
	for _, x := range ts[1:] {
		if x.Gate == g {
			w.damage(me, x, 1e6, basic)
		}
	}
	if !w.Grid.Gates[g].Open {
		t.Error("the gate stayed shut with both towers down")
	}
	w.damage(me, w.find(Defender, 1, 1)[0], 1e6, basic)
	if !w.Exposed[1] || w.Exposed[0] {
		t.Errorf("after one core defender fell, exposed = %v", w.Exposed)
	}
	w.damage(me, core, 1e6, basic)
	if w.Winner != 0 {
		t.Errorf("winner %d after team 1's core fell", w.Winner)
	}
}

func TestLevels(t *testing.T) {
	w := arena(t, []string{"wick"}, []string{"wick"})
	u := w.Heroes[0]
	kinds := map[int]PickKind{}
	for u.Hero.Level < 16 {
		before := len(u.Hero.Picks)
		w.gain(u, w.Need(u.Hero.Level)-u.Hero.XP)
		if len(u.Hero.Picks) > before {
			kinds[u.Hero.Level] = u.Hero.Picks[len(u.Hero.Picks)-1].Kind
		}
	}
	want := map[int]PickKind{2: PickImprove, 4: PickImprove, 6: PickUltimate, 8: PickImprove, 10: PickImprove, 12: PickFinal}
	if len(kinds) != len(want) {
		t.Errorf("picks at %v", kinds)
	}
	for l, k := range want {
		if kinds[l] != k {
			t.Errorf("level %d gives pick %v, not %v", l, kinds[l], k)
		}
	}
	if w.Cast(0, 3, Vec{}, 0) != NoSuch {
		t.Error("cast an ultimate that wasn't picked")
	}
	for len(u.Hero.Picks) > 0 {
		cs := w.Choices(u, u.Hero.Picks[0])
		if u.Hero.Picks[0].Kind != PickImprove && len(cs) != 2 {
			t.Errorf("pick %v has %d options", u.Hero.Picks[0], len(cs))
		}
		if !w.Choose(0, 0) {
			t.Fatal("pick refused")
		}
	}
	if w.Choose(0, 0) {
		t.Error("took a pick that wasn't there")
	}
	if r := w.Cast(0, 3, u.Pos(), 0); r != OK {
		t.Errorf("ultimate: %s", r)
	}
}

func TestTeamExperience(t *testing.T) {
	w := arena(t, []string{"cinder", "basalt", "wick"}, []string{"wick"})
	r := &w.Data.Rules
	a, b, c, v := w.Heroes[0], w.Heroes[1], w.Heroes[2], w.Heroes[3]
	a.Move.Place(Vec{X: 8, Y: 40})
	v.Move.Place(Vec{X: 8, Y: 41})
	b.Move.Place(Vec{X: 8, Y: 41 + r.XPRadius + 5}) // too far, but it helps
	c.Move.Place(Vec{X: 24, Y: 70})
	w.damage(b, v, 1, basic)
	w.damage(a, v, 1e6, basic)
	xp := r.XPHeroBase + r.XPHeroLevel
	own := xp * (1 - r.XPShared) * r.XPSplit[1]
	for i, want := range []float64{xp*r.XPShared + own, xp*r.XPShared + own, xp * r.XPShared} {
		if got := w.Heroes[i].Hero.XPAll; math.Abs(got-want) > 1e-9 {
			t.Errorf("hero %d got %v, not %v", i, got, want)
		}
	}
	// The dead get the team's part too.
	w.damage(v, c, 1e6, basic)
	was := c.Hero.XPAll
	id := w.SpawnCreep("blade", 1, 0, 0)
	w.damage(a, w.Unit(id), 1e6, basic)
	if got, want := c.Hero.XPAll-was, w.Data.Units[w.Data.Unit("blade")].XP*r.XPShared; math.Abs(got-want) > 1e-9 {
		t.Errorf("a dead hero got %v, not %v", got, want)
	}
}

func TestQuest(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	u, v := w.Heroes[0], w.Heroes[1]
	w.gain(u, w.Need(1))
	if !w.Choose(0, 1) { // Practice: 40 basic attacks
		t.Fatal("no pick")
	}
	before := u.Stats.Damage
	for range 39 {
		w.strike(u, v, 1)
	}
	if u.Stats.Damage != before {
		t.Error("rewarded early")
	}
	w.strike(u, v, 1)
	if u.Stats.Damage <= before || !u.Hero.Quests[0].Done {
		t.Errorf("damage %g after the quest, %g before", u.Stats.Damage, before)
	}
}

func TestDamageKinds(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	u, v := w.Heroes[0], w.Heroes[1]
	v.Stats.Armor, v.Stats.Ward = 100, 0
	if d := w.damage(u, v, 100, basic); math.Abs(d-50) > 1e-9 {
		t.Errorf("basic damage through 100 armor: %g", d)
	}
	if d := w.damage(u, v, 100, spell); math.Abs(d-100) > 1e-9 {
		t.Errorf("armor stopped spell damage: %g", d)
	}
	// Tinder adds spell damage to basic attacks.
	w.apply(u, u, []data.Effect{{OnHit: 30, Dur: 5}}, 1, 0, u.Pos())
	hp := v.HP
	w.strike(u, v, 100)
	if d := hp - v.HP; math.Abs(d-80) > 1e-9 {
		t.Errorf("a basic attack with 30 spell damage on it took %g, not 50+30", d)
	}
}

func TestSupportEffects(t *testing.T) {
	w := arena(t, []string{"cinder", "wick"}, []string{"cinder"})
	a, s, foe := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	for _, u := range w.Heroes {
		u.Stats.Armor, u.Stats.Ward = 0, 0
	}
	check := func(what string, e data.Effect, src *Unit, dealt, want float64) {
		t.Helper()
		a.Buffs, a.HP = nil, 500
		w.apply(src, a, []data.Effect{e}, 1, 0, a.Pos())
		w.damage(foe, a, dealt, basic)
		if d := 500 - a.HP; math.Abs(d-want) > 1e-9 {
			t.Errorf("%s: lost %g of %g, not %g", what, d, dealt, want)
		}
	}
	check("mitigation", data.Effect{Mitigate: 0.25, Dur: 5}, s, 100, 75)
	check("vulnerability", data.Effect{Vulnerable: 0.2, Dur: 5}, foe, 100, 120)
	check("shield", data.Effect{Shield: 60, Dur: 5}, s, 100, 40)
	sHP := s.HP
	check("life sharing", data.Effect{Share: 0.3, Dur: 5}, s, 100, 70)
	if d := sHP - s.HP; math.Abs(d-30) > 1e-9 {
		t.Errorf("life sharing cost the friend %g", d)
	}
	a.Buffs, a.HP = nil, 100
	w.apply(foe, a, []data.Effect{{HealCut: 0.8, Dur: 5}}, 1, 0, a.Pos())
	if got := w.heal(s, a, 100, false); math.Abs(got-20) > 1e-9 {
		t.Errorf("healed %g through a healing cut of 80%%", got)
	}
	a.Buffs, a.HP = nil, 100
	w.apply(s, a, []data.Effect{{Vamp: 0.5, Dur: 5}}, 1, 0, a.Pos())
	w.damage(a, foe, 60, basic)
	if math.Abs(a.HP-130) > 1e-9 {
		t.Errorf("vampirism: %g health, not 130", a.HP)
	}
	// Two linked supports must not pass damage back and forth for ever.
	w.apply(a, s, []data.Effect{{Share: 0.5, Dur: 5}}, 1, 0, a.Pos())
	w.apply(s, a, []data.Effect{{Share: 0.5, Dur: 5}}, 1, 0, a.Pos())
	w.damage(foe, a, 50, basic)
}

func TestStunStopsEverything(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt"})
	u := w.Heroes[0]
	w.apply(w.Heroes[1], u, []data.Effect{{Stun: true, Dur: 1}}, 1, 0, u.Pos())
	at := u.Pos()
	w.Order(0, nav.Order{Kind: nav.Dir, At: Vec{Y: 1}})
	if r := w.Cast(0, 0, Vec{}, 0); r != Busy {
		t.Errorf("cast while stunned: %q", r)
	}
	run(w, 0.8)
	if u.Pos() != at {
		t.Error("walked while stunned")
	}
	run(w, 0.5)
	if u.Pos() == at {
		t.Error("still stuck after the stun")
	}
}

func TestBasicAttackAndDeath(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"wick"})
	u, v := w.Heroes[0], w.Heroes[1]
	w.Order(0, nav.Order{Kind: nav.Attack, Target: v.ID})
	v.HP = 150
	es := run(w, 6)
	if v.Alive || count(es, EvDeath) != 1 {
		t.Fatalf("target has %g health after 6 seconds", v.HP)
	}
	if u.Hero.Score.Kills != 1 || v.Hero.Score.Deaths != 1 {
		t.Errorf("scores %+v, %+v", u.Hero.Score, v.Hero.Score)
	}
	es = run(w, 20)
	if !v.Alive || count(es, EvRespawn) != 1 || v.HP != v.Stats.Health {
		t.Error("didn't come back whole")
	}
}

// From some time on, the later in the match, the longer a hero is gone, up to
// a limit.
func TestRespawnGrows(t *testing.T) {
	last := 0.0
	for _, min := range []float64{0, 5, 11, 15} {
		w := arena(t, []string{"cinder"}, []string{"wick"})
		w.Time = min * 60
		v := w.Heroes[1]
		w.ScriptDamage(v.ID, 1e6)
		r := &w.Data.Rules
		if got, want := v.Hero.Respawn, r.RespawnBase+r.RespawnPerLevel*float64(v.Hero.Level)+r.RespawnPerMinute*max(0, min-r.RespawnGrowsFrom); v.Alive || math.Abs(got-want) > 0.1 || got < last || min > 10 && got == last {
			t.Errorf("after %g minutes gone for %g s, want %g", min, got, want)
		}
		last = v.Hero.Respawn
	}
	w := arena(t, []string{"cinder"}, []string{"wick"})
	w.Time = 3 * 3600
	v := w.Heroes[1]
	if w.ScriptDamage(v.ID, 1e6); v.Hero.Respawn != w.Data.Rules.RespawnMax {
		t.Errorf("after 3 hours gone for %g s", v.Hero.Respawn)
	}
}

func TestSkillshotStopsAtFirst(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"basalt", "wick"})
	u, a, b := w.Heroes[0], w.Heroes[1], w.Heroes[2]
	u.Move.Place(Vec{X: 8, Y: 43})
	a.Move.Place(Vec{X: 8, Y: 40})
	b.Move.Place(Vec{X: 8, Y: 38})
	ha, hb := a.HP, b.HP
	if r := w.Cast(0, 0, Vec{X: 8, Y: 30}, 0); r != OK {
		t.Fatal(r)
	}
	if r := w.Cast(0, 0, Vec{X: 8, Y: 30}, 0); r == OK {
		t.Error("cast again at once")
	}
	run(w, 1.5)
	if a.HP >= ha || b.HP < hb {
		t.Errorf("front lost %g, back lost %g", ha-a.HP, hb-b.HP)
	}
}

func TestLeapCrossesWalls(t *testing.T) {
	w := arena(t, []string{"cinder", "basalt"}, nil)
	u, v := w.Heroes[0], w.Heroes[1]
	u.Move.Place(Vec{X: 9.5, Y: 41.5})
	v.Move.Place(Vec{X: 9.5, Y: 41.5})
	w.Cast(0, 2, Vec{X: 13, Y: 41.5}, 0)
	w.Cast(1, 2, Vec{X: 13, Y: 41.5}, 0)
	run(w, 1.5)
	if u.Pos().X < 12 || !w.Grid.Fits(0, u.Pos()) {
		t.Errorf("the leap ended at %v", u.Pos())
	}
	if v.Pos().X > 11 {
		t.Errorf("the charge went through a wall to %v", v.Pos())
	}
}

func TestWallsHide(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	a, b := w.Heroes[0], w.Heroes[1]
	a.Move.Place(Vec{X: 9.5, Y: 41.5})
	b.Move.Place(Vec{X: 12.5, Y: 41.5})
	w.look()
	if a.Seen[1] || b.Seen[0] {
		t.Error("seen through a wall")
	}
	w.damage(b, a, 10, basic)
	w.look()
	if !b.Seen[0] {
		t.Error("shooting didn't give it away")
	}
}

func TestDefendersToOpenIsData(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	set := *w.Data
	set.Rules.DefendersToOpen = 2
	w.Data = &set
	w.damage(w.Heroes[0], w.find(Defender, 1, 0)[0], 1e6, basic)
	if w.Exposed[1] {
		t.Error("exposed after one of two")
	}
	w.damage(w.Heroes[0], w.find(Defender, 1, 1)[0], 1e6, basic)
	if !w.Exposed[1] {
		t.Error("not exposed after both")
	}
}
