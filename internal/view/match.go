package view

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

var (
	usCol    = color.RGBA{74, 163, 255, 255}
	themCol  = color.RGBA{255, 138, 60, 255}
	meCol    = color.RGBA{126, 230, 120, 255}
	healCol  = color.RGBA{126, 240, 130, 255}
	spellCol = color.RGBA{206, 150, 255, 255}
	basicCol = color.RGBA{255, 240, 220, 255}
	painCol  = color.RGBA{255, 92, 84, 255}
	goldCol  = color.RGBA{255, 214, 102, 255}
	homeCol  = color.RGBA{150, 230, 255, 255} // of returning to spawn
	mountCol = color.RGBA{232, 196, 120, 255} // of mounting up
)

// heroCol is the colour of a hero's magic.
func heroCol(set *data.Set, i int) color.RGBA {
	if i < 0 || i >= len(set.Heroes) {
		return color.RGBA{220, 220, 220, 255}
	}
	c, _ := strconv.ParseUint(set.Heroes[i].Color, 16, 24) // checked when loaded
	return color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}
}

// aiming is an ability button being held, or a key.
type aiming struct {
	slot   int
	p      *pointer // nil for keys
	cancel bool
}

// matchScene is a match being played.
type matchScene struct {
	a      *App
	c      *netclient.Client
	cam    camera
	ground terrain
	fog    fog
	fx     effects
	hud    *hud
	film   *film // a replay is being watched

	order    nav.Order
	stick    *pointer
	aim      *aiming
	attack   *pointer // the attack button being held
	peek     *nav.Vec // looking elsewhere through the minimap
	roam     roaming  // looking about while dead
	lookFor  uint16   // whom the attack button chose
	ticks    int
	half     bool
	shake    float64
	units    []proto.Unit
	names    map[uint16]string
	homing   uint16          // the last try to return to spawn or to mount up
	homeAt   int             // and the tick it began on
	hauls    map[uint16]haul // who hangs on a hook
	over     int             // winner, -1 before the end
	gunAt    nav.Vec         // what the map's cannon last fired at, for whoever has it now
	gears    map[int]float64 // how far round the wheels under points are,
	gearTick int             // and when they last went on
	overFor  int
	said     []saying
	feed     []saying
	wheel    *wheel    // a ping being chosen
	armed    int       // the ping button was pressed: ticks left to say where
	marks    []mark    // pings on the map
	tops     []float64 // how high each tile is drawn, as the camera sees the map
	cover    []bool    // tiles that hide something behind them now
	nods     []nod
	jeers    map[uint16]jeer // taunts over heroes, by unit
	mutes    map[uint16]bool // players not to hear from, by unit; see mute
}

type saying struct {
	signs []sign
	left  float64
	by    uint16 // whose ping or taunt it tells of, or 0
	jeer  bool   // it is a taunt
}

func newMatch(a *App, c *netclient.Client) *matchScene {
	m := &matchScene{a: a, c: c, over: -1, names: map[uint16]string{}, hauls: map[uint16]haul{}, jeers: map[uint16]jeer{}, mutes: map[uint16]bool{}, homing: uint16(rand.Uint32())}
	v := c.Welcome.Map.View
	turns := v.Turns
	if v.Flip && c.Team == 1 {
		turns += 2
	}
	m.cam = camera{mw: float64(c.Grid.W), mh: float64(c.Grid.H), turns: turns & 3}
	m.cam.lift = func(p nav.Vec) float64 { return up(m.level(p)) }
	for i := range c.Grid.Height {
		m.cam.top = max(m.cam.top, m.cam.lift(nav.Vec{X: float64(i%c.Grid.W) + 0.5, Y: float64(i/c.Grid.W) + 0.5}))
	}
	vw, vh := m.cam.size()
	for y := range int(vh) {
		for x := range int(vw) {
			m.tops = append(m.tops, up(c.Grid.At(m.cam.unturn(nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5}))))
		}
	}
	night := c.Welcome.Map.Night
	m.ground = terrain{g: c.Grid, cam: &m.cam, night: night, look: c.Welcome.Map.Look}
	m.ground.roads(laneVecs(c.Welcome.Map))
	m.fog = fog{g: c.Grid, cam: &m.cam, night: night}
	for _, s := range c.Welcome.Seats {
		m.names[s.Unit] = s.Name
	}
	m.hud = newHUD(m)
	return m
}

// say puts signs in the middle of the screen for a while, news at its edge.
func (m *matchScene) say(ss ...sign) {
	m.said = append(m.said, saying{signs: ss, left: 2.6})
	if len(m.said) > 3 {
		m.said = m.said[1:]
	}
}

func (m *matchScene) news(ss ...sign) {
	m.feed = append(m.feed, saying{signs: ss, left: 6})
	if len(m.feed) > 4 {
		m.feed = m.feed[1:]
	}
}

// emblem is a player's hero in the colour of their team.
func (m *matchScene) emblem(s *proto.Seat) sign {
	c := themCol
	if s.Team == m.c.Team {
		c = usCol
	}
	return sign{icon: m.a.icons.ofHero(&m.c.Set.Heroes[s.Hero]), col: &c}
}

// update runs at 60 a second; the match goes at its own tick rate, half
// that.
func (m *matchScene) update() {
	m.cam.fit(m.a.w, m.a.h)
	m.hud.update()
	m.control()
	m.half = !m.half
	if m.film != nil {
		m.roll()
	} else if m.half {
		m.tick()
		m.c.Between(0)
	} else {
		m.c.Between(0.5)
	}
	m.units = m.c.Units()
	at := m.c.MeDrawn()
	if m.peek != nil {
		at = *m.peek
	}
	if m.roam.on {
		if m.peek != nil {
			m.roam.to = m.peek // and stay there
		}
		if m.roam.to != nil {
			m.cam.follow(*m.roam.to, false)
		}
	} else {
		m.cam.follow(at, m.ticks <= 2)
	}
	dt := m.pace() / 60
	m.fx.update(dt)
	m.agePings(dt)
	m.ageJeers(dt)
	m.shake *= 0.86
	for _, l := range []*[]saying{&m.said, &m.feed} {
		keep := (*l)[:0]
		for _, s := range *l {
			if s.left -= dt; s.left > 0 {
				keep = append(keep, s)
			}
		}
		*l = keep
	}
}

func (m *matchScene) tick() {
	m.ticks++
	c := m.c
	if m.order.Kind == nav.Point && c.Me().Dist(m.order.At) < 0.15 {
		m.order = nav.Order{}
	}
	if m.order.Kind == nav.Attack && m.unit(m.order.Target) == nil {
		m.order = nav.Order{}
	}
	if m.order.Kind == nav.Home && m.ticks > m.homeAt+30 && m.returning() == 0 {
		m.order = nav.Order{} // there, or broken off
	}
	if t := m.mounting(); m.order.Kind == nav.Mount && m.ticks > m.homeAt+30 && (t == 0 || t == 1) {
		m.order = nav.Order{}
	}
	was := math.Ceil(m.wait())
	c.Update(m.order)
	if t := math.Ceil(m.wait()); t > 0 && t < was && t <= 3 {
		m.a.snd.play("click", 0.7)
	}
	for _, e := range c.Events() {
		m.event(&e)
	}
	if c.Refused != "" {
		m.say(sign{icon: refusals[c.Refused], col: &painCol})
		m.a.snd.play("no", 0.6)
		c.Refused = ""
	}
	if m.over >= 0 {
		m.overFor++
	}
	last := c.Last()
	if last == nil {
		return
	}
	if m.ticks%6 == 0 {
		m.lightUp()
	}
	if m.ticks%300 == 0 {
		m.a.models.forget(m.ticks)
	}
}

// lightUp lifts the fog from what the player's team sees now.
func (m *matchScene) lightUp() {
	c := m.c
	var eyes []eye
	foes := 0
	for i := range m.units {
		u := &m.units[i]
		if int(u.Team) != c.Team {
			if u.Kind == uint8(sim.Hero) && u.Pos.Dist(c.Me()) < 10 {
				foes++
			}
			continue
		}
		s := 0.0
		switch {
		case u.ID == m.me():
			s = c.Abil.Base.Sight
		case u.Kind == uint8(sim.Hero):
			s = c.Set.Heroes[u.Type].Stats.Sight
		default:
			s = c.Set.Units[u.Type].Sight
		}
		eyes = append(eyes, eye{u.Pos, s})
	}
	m.fog.update(eyes)
	m.a.snd.intensity(min(1, float64(foes)*0.5))
}

// refusals are the icons for why a cast didn't happen.
var refusals = map[string]string{"not ready": "clock", "no target": "target", "out of range": "reach", "can't act": "lock", "not learned": "lock", "not yet": "hourglass"}

// wait is how many seconds are left until the match begins, 0 once it has.
func (m *matchScene) wait() float64 {
	if l := m.c.Last(); l != nil {
		return l.Wait
	}
	return 0
}

func (m *matchScene) me() uint16 { return m.c.Welcome.Seats[m.c.Welcome.Seat].Unit }

func (m *matchScene) unit(id uint16) *proto.Unit {
	for i := range m.units {
		if m.units[i].ID == id {
			return &m.units[i]
		}
	}
	return nil
}

// loud is how loud something is from how far off it is.
func (m *matchScene) loud(p nav.Vec) float64 { return max(0, 1-p.Dist(m.c.Me())/13) }

func (m *matchScene) event(e *proto.Event) {
	me := m.me()
	snd := m.a.snd
	u := m.unit(e.Unit)
	seat := func(id uint16) *proto.Seat {
		for i := range m.c.Welcome.Seats {
			if s := &m.c.Welcome.Seats[i]; s.Unit == id {
				return s
			}
		}
		return nil
	}
	switch sim.EventKind(e.Kind) {
	case sim.EvHit:
		col, n := basicCol, 3
		if e.Arg == 1 {
			col, n = spellCol, 6
		}
		if e.Unit == me {
			m.fx.number(e.Pos, fmt.Sprintf("-%.0f", e.Value), painCol, e.Value >= 150)
			m.shake = min(6, m.shake+e.Value/60)
		} else if e.Src == me {
			m.fx.number(e.Pos, fmt.Sprintf("%.0f", e.Value), col, e.Value >= 150)
		}
		m.fx.burst(e.Pos, n, 2, col)
		if e.Unit == me || e.Src == me {
			snd.play("hit", 0.6)
		} else {
			snd.play("hit", 0.25*m.loud(e.Pos))
		}
	case sim.EvHeal:
		if e.Value >= 1 {
			m.fx.number(e.Pos, fmt.Sprintf("+%.0f", e.Value), healCol, false)
			snd.play("heal", 0.5*m.loud(e.Pos))
		}
	case sim.EvSwing:
		name := "swing"
		if u != nil {
			switch {
			case u.Kind >= uint8(sim.Tower):
				name = "tower"
			case u.Kind == uint8(sim.Hero) && m.c.Set.Heroes[u.Type].Stats.Shot > 0:
				name = "shot"
			}
		}
		snd.play(name, 0.6*m.loud(e.Pos))
	case sim.EvCast:
		if s := seat(e.Unit); s != nil && u != nil {
			m.fx.ring(u.Pos, 0.9, heroCol(m.c.Set, s.Hero), 0.3, false)
			name := "cast"
			if e.Arg == 2 {
				name = "dash"
			} else if e.Arg == 3 {
				name = "ult"
			}
			snd.play(name, 0.8*m.loud(u.Pos))
		}
	case sim.EvBlast:
		hero := -1
		if s := seat(e.Src); s != nil {
			hero = s.Hero
		}
		if e.Value > 100 { // everybody on its side, wherever they are
			for i := range m.units {
				if u, s := &m.units[i], seat(e.Src); s != nil && int(u.Team) == s.Team && u.Kind == uint8(sim.Hero) {
					m.fx.ring(u.Pos, 1.8, heroCol(m.c.Set, hero), 0.7, true)
					m.fx.burst(u.Pos, 14, 3, heroCol(m.c.Set, hero))
				}
			}
			snd.play("quest", 0.7*m.loud(e.Pos))
			break
		}
		m.fx.ring(e.Pos, e.Value, heroCol(m.c.Set, hero), 0.45, true)
		m.fx.burst(e.Pos, 8, e.Value*1.5, heroCol(m.c.Set, hero))
		snd.play("blast", 0.6*m.loud(e.Pos))
	case sim.EvDeath:
		if s := seat(e.Unit); s != nil {
			if k := seat(e.Src); k != nil {
				m.news(m.emblem(k), sign{icon: "sword"}, m.emblem(s))
			} else {
				m.news(sign{icon: "skull"}, m.emblem(s))
			}
			if e.Unit == me {
				snd.play("death", 1)
				m.order, m.aim = nav.Order{}, nil
			} else if e.Src == me {
				snd.play("kill", 1)
				m.say(sign{icon: "skull", col: &goldCol}, m.emblem(s))
			}
		}
		if e.Pos != (nav.Vec{}) {
			m.fx.burst(e.Pos, 14, 3, color.RGBA{230, 220, 200, 255})
			if m.wasWork(e.Unit) {
				m.fx.burst(e.Pos, 50, 5, color.RGBA{150, 145, 140, 255})
				m.shake = min(8, m.shake+6*m.loud(e.Pos))
				snd.play("fall", max(0.35, m.loud(e.Pos)))
			}
		}
	case sim.EvLevel:
		if u != nil {
			m.fx.ring(u.Pos, 1.2, goldCol, 0.6, true)
		}
		if e.Unit == me {
			snd.play("level", 0.8)
		}
	case sim.EvQuest:
		if e.Unit == me {
			if q := m.c.Upgrade(e.Text); q != nil {
				base, _, cs := m.a.icons.about(m.c.Hero, m.c.Kit.Ult, q)
				ss := []sign{{icon: "quest"}, {icon: "check"}, {icon: base}}
				for _, c := range cs {
					ss = append(ss, sign{icon: "b-" + c.kind}, sign{text: c.by})
				}
				m.say(ss...)
			}
			snd.play("quest", 1)
		}
	case sim.EvGate:
		if g := m.c.Welcome.Map.Gatepaths; int(e.Arg) < len(g) {
			c := goldCol
			if g[e.Arg].Team == m.c.Team {
				c = painCol
			}
			m.say(sign{icon: "gate", col: &c})
		}
		snd.play("gate", 0.8)
	case sim.EvBegin:
		m.say(sign{icon: "gate", col: &goldCol}, sign{icon: "sword", col: &goldCol})
		snd.play("gate", 0.8)
	case sim.EvExposed:
		if int(e.Arg) == m.c.Team {
			m.say(sign{icon: "breach", col: &painCol})
		} else {
			m.say(sign{icon: "sword", col: &goldCol}, sign{icon: "breach", col: &themCol})
		}
		snd.play("ult", 0.8)
	case sim.EvAnnounce:
		m.say(sign{text: e.Text}) // a map script's own words
	case sim.EvEnd:
		m.over = int(e.Arg)
	case sim.EvLink:
		col := heroCol(m.c.Set, int(e.Value))
		if from := m.unit(e.Src); from != nil {
			m.fx.trail(from.Pos, e.Pos, col)
		}
		m.fx.ring(e.Pos, 0.7, col, 0.3, true)
		if a := m.ability(uint8(e.Value), e.Arg); a != nil && reels(a) {
			m.hauls[e.Unit] = haul{e.Src, m.ticks + 40}
			snd.play("blast", 0.5*m.loud(e.Pos))
		}
	case sim.EvCaught:
		m.fx.burst(e.Pos, 6, 2.5, color.RGBA{230, 236, 245, 255})
		snd.play("hit", 0.5*m.loud(e.Pos))
	case sim.EvSaved:
		m.fx.ring(e.Pos, 1.8, healCol, 0.7, true)
		m.fx.burst(e.Pos, 24, 3, healCol)
		snd.play("quest", 0.8*m.loud(e.Pos))
	case sim.EvRespawn:
		m.fx.ring(e.Pos, 1.5, usCol, 0.6, true)
	case sim.EvRecall:
		m.fx.ring(e.Pos, 1.4, homeCol, 0.6, e.Arg == 1)
		if e.Arg == 1 {
			m.fx.burst(e.Pos, 22, 3, homeCol)
			snd.play("dash", 0.7*m.loud(e.Pos))
		} else {
			snd.play("cast", 0.4*m.loud(e.Pos))
		}
	case sim.EvMount:
		switch e.Arg {
		case 1:
			m.fx.ring(e.Pos, 1.3, mountCol, 0.5, true)
			m.fx.burst(e.Pos, 16, 2.5, mountCol)
			snd.play("mount", 0.8*m.loud(e.Pos))
		case 2:
			m.fx.burst(e.Pos, 14, 3, dustCol)
		default:
			snd.play("cast", 0.3*m.loud(e.Pos))
		}
	case sim.EvSpring:
		m.sprung(e)
	case sim.EvOrb:
		m.fx.ring(e.Pos, m.c.Set.Rules.Orbs.Reach, healCol, 0.7, false)
		m.fx.ring(e.Pos, 1.2, healCol, 0.4, true)
		m.fx.burst(e.Pos, 18, 3, healCol)
	case sim.EvFire:
		m.fired(e)
	case sim.EvShell:
		m.shellFell(e)
	case sim.EvPoint:
		m.tookPoint(e)
	case sim.EvLaid:
		m.laid(e)
	case sim.EvTook:
		m.took(e, seat(e.Unit))
	case sim.EvJeer:
		if s := seat(e.Unit); s != nil && e.Arg < uint8(sim.JeerKinds) && !m.mutes[e.Unit] {
			m.jeered(s, sim.JeerKind(e.Arg))
		}
	case sim.EvCall:
		if s := seat(e.Unit); s != nil && e.Arg < uint8(sim.CallKinds) && !m.mutes[e.Unit] {
			m.pinged(s, sim.CallKind(e.Arg), e.Pos, e.Src)
		}
	case sim.EvAnswer:
		if s := seat(e.Unit); s != nil && e.Arg < uint8(sim.CallKinds) && !m.mutes[e.Unit] {
			m.nods = append(m.nods, nod{unit: e.Unit, kind: sim.CallKind(e.Arg)})
			m.news(m.emblem(s), sign{icon: "check"}, pings[e.Arg].sign())
			m.feed[len(m.feed)-1].by = e.Unit
		}
	}
}

// wasWork reports whether an id is one of the buildings, whose snapshot
// entry may be gone by now.
func (m *matchScene) wasWork(id uint16) bool {
	u := m.unit(id)
	return u != nil && u.Kind >= uint8(sim.Tower) && u.Kind != uint8(sim.Turret)
}

// Controls. Fingers: the left thumb is a stick wherever it lands, the
// buttons on the right cast; dragging from one aims it. Tapping the ground
// walks there, tapping an enemy attacks it. Mouse: the right button walks
// and attacks, Q W E R cast at the cursor, F uses a pickup there, A attacks
// along the way. G or the
// middle button pings, as does the ping button and then a place. V or the
// taunt button taunts. What walks
// moves the camera while the hero is dead; see roam.go.

func (m *matchScene) alive() bool {
	l := m.c.Last()
	return l != nil && l.Self.Alive && m.over < 0 && m.film == nil
}

func (m *matchScene) control() {
	if m.film != nil {
		m.direct()
		return
	}
	in := &m.a.in
	if m.stick != nil && m.stick.up {
		if m.stick.tap() && m.alive() {
			m.goTo(m.stick.x, m.stick.y, false)
		} else {
			m.order = nav.Order{}
		}
		m.stick = nil
	}
	for _, p := range in.pointers {
		if p.down && p.use == nil {
			if m.armed > 0 && m.openWheel(p.x, p.y, p) {
				p.use = m.wheel
				continue
			}
			if m.openJeers(p.x, p.y, p) {
				p.use = m.wheel
				continue
			}
			if m.hud.press(p) {
				continue
			}
			p.use = m
			if p.id != mouseID && p.x < m.a.w/2 && m.stick == nil {
				m.stick = p
			}
			continue
		}
		if p.use == m && p != m.stick && p.up && p.tap() && p.id != mouseID && m.alive() {
			m.goTo(p.x, p.y, false)
		}
	}
	m.hud.held()
	m.turnWheel()
	if !m.alive() {
		m.aim, m.attack = nil, nil
		m.order = nav.Order{}
		if l := m.c.Last(); l != nil && !l.Self.Alive && m.over < 0 {
			m.lookAbout()
		} else {
			m.stick, m.roam = nil, roaming{}
		}
		return
	}
	m.roam = roaming{}
	if s := m.stick; s != nil && s.far >= 12 {
		dx, dy := float64(s.x-s.x0), float64(s.y-s.y0)
		if l := math.Hypot(dx, dy); l > 8 {
			m.order = nav.Order{Kind: nav.Dir, At: m.cam.dir(dx, dy).Norm()}
			// The stick's foot follows a thumb that strays, so turning back
			// takes effect at once.
			if l > 56 {
				s.x0, s.y0 = s.x-int(dx/l*56), s.y-int(dy/l*56)
			}
		} else {
			m.order = nav.Order{}
		}
	}
	if m.attack != nil {
		if m.attack.up {
			m.attack = nil
		} else if m.stick == nil || m.stick.far < 12 {
			m.attackNearest()
		}
	}
	if in.touch {
		return
	}
	over := m.hud.over(in.mx, in.my)
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) && !over {
		first := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
		if first || m.order.Kind == nav.Point && m.ticks%4 == 0 {
			m.goTo(in.mx, in.my, first)
		}
	}
	for i, k := range []ebiten.Key{ebiten.KeyQ, ebiten.KeyW, ebiten.KeyE, ebiten.KeyR, ebiten.KeyF} {
		if key(k) {
			m.castAt(i, m.cam.place(in.mx, in.my))
		}
	}
	if key(ebiten.KeyA) {
		m.order = nav.Order{Kind: nav.AttackMove, At: m.cam.place(in.mx, in.my)}
		m.fx.ring(m.order.At, 0.5, painCol, 0.3, false)
	}
	if key(ebiten.KeyB) {
		m.goHome()
	}
	if key(ebiten.KeyZ) {
		m.mountUp()
	}
	if key(ebiten.KeyS) {
		m.order = nav.Order{Kind: nav.Stop}
	}
}

// goHome starts a return to spawn. The server counts the seconds.
func (m *matchScene) goHome() {
	if !m.alive() || m.returning() > 0 {
		return
	}
	m.homing++
	m.homeAt = m.ticks
	m.order = nav.Order{Kind: nav.Home, Target: m.homing}
}

// returning is how much of a return to spawn is done, 0 to 1.
func (m *matchScene) returning() float64 {
	if l := m.c.Last(); l != nil && l.Self.Alive {
		return l.Self.Home
	}
	return 0
}

// mountUp starts mounting up, if the hero has been out of combat for long
// enough.
func (m *matchScene) mountUp() {
	if !m.alive() || m.mounting() > 0 {
		return
	}
	if m.fray() > 0 {
		m.say(sign{icon: "sword", col: &painCol}, sign{icon: "hourglass", col: &painCol})
		m.a.snd.play("no", 0.6)
		return
	}
	m.homing++
	m.homeAt = m.ticks
	m.order = nav.Order{Kind: nav.Mount, Target: m.homing}
}

// mounting is how much of mounting up is done, 0 to 1, and 1 while mounted.
func (m *matchScene) mounting() float64 {
	if l := m.c.Last(); l != nil && l.Self.Alive {
		return l.Self.Mount
	}
	return 0
}

// fray is how much of the time is left until the hero is out of combat.
func (m *matchScene) fray() float64 {
	if l := m.c.Last(); l != nil && l.Self.Alive {
		return l.Self.Fray
	}
	return 0
}

// under is the enemy at a point of the screen, or nil. Fingers are blunt,
// so slack makes targets bigger.
func (m *matchScene) under(x, y int, slack float64, ok func(*proto.Unit) bool) *proto.Unit {
	var best *proto.Unit
	bd := math.Inf(1)
	for i := range m.units {
		u := &m.units[i]
		if !ok(u) {
			continue
		}
		sx, sy := m.cam.screen(u.Pos, 0.45)
		r := (m.c.Size(u) + 0.35) * m.cam.tile * slack
		d := math.Hypot(sx-float64(x), sy-float64(y))
		if d < r && d < bd {
			best, bd = u, d
		}
	}
	return best
}

func (m *matchScene) enemy(u *proto.Unit) bool { return int(u.Team) != m.c.Team && m.c.CanHurt(u) }

func (m *matchScene) goTo(x, y int, show bool) {
	slack := 1.0
	if m.a.in.touch {
		slack = 1.35
	}
	if u := m.under(x, y, slack, m.enemy); u != nil {
		m.order = nav.Order{Kind: nav.Attack, Target: u.ID}
		return
	}
	at := m.cam.place(x, y)
	at.X, at.Y = max(0, min(m.cam.mw, at.X)), max(0, min(m.cam.mh, at.Y))
	m.order = nav.Order{Kind: nav.Point, At: at}
	if show || m.a.in.touch {
		m.fx.ring(at, 0.45, meCol, 0.35, false)
	}
}

// attackNearest is the attack button: the closest enemy, heroes first, and
// the same one until it is gone.
func (m *matchScene) attackNearest() {
	if u := m.unit(m.lookFor); u == nil || !m.enemy(u) || u.Pos.Dist(m.c.Me()) > 9 {
		m.lookFor = 0
	}
	if m.lookFor == 0 {
		if u := m.nearest(m.c.Range()+3, m.enemy); u != nil {
			m.lookFor = u.ID
		}
	}
	if m.lookFor != 0 {
		m.order = nav.Order{Kind: nav.Attack, Target: m.lookFor}
	}
}

func (m *matchScene) nearest(r float64, ok func(*proto.Unit) bool) *proto.Unit {
	var best *proto.Unit
	bd := math.Inf(1)
	for i := range m.units {
		u := &m.units[i]
		d := u.Pos.Dist(m.c.Me()) - m.c.Size(u)
		if u.ID == m.me() || d > r || !ok(u) {
			continue
		}
		if u.Kind == uint8(sim.Hero) {
			d -= 50
		}
		if d < bd {
			best, bd = u, d
		}
	}
	return best
}

// reach is how far an ability can be aimed.
func reach(a *data.Ability) float64 {
	if a.Shape == "around" {
		return a.Radius
	}
	return a.Range
}

// allies reports whether an ability is for one's own side first.
func allies(a *data.Ability) bool { return len(a.Friend) > 0 && a.Shape != "dash" }

// reels reports whether an ability pulls whom it catches.
func reels(a *data.Ability) bool {
	return slices.ContainsFunc(a.Foe, func(e data.Effect) bool { return e.Reel })
}

func (m *matchScene) ready(slot int) bool {
	if slot == heldSlot {
		return m.carried() != nil
	}
	l := m.c.Last()
	return l != nil && l.Wait == 0 && m.c.Abil.Abilities[slot].ID != "" && l.Self.Ready[slot] <= 0.15
}

// castAt casts at a place, finding whom it is meant for if it needs
// somebody.
func (m *matchScene) castAt(slot int, at nav.Vec) {
	if !m.alive() {
		return
	}
	if slot == heldSlot {
		m.useHeld(at)
		return
	}
	a := &m.c.Abil.Abilities[slot]
	target := uint16(0)
	if a.Shape == "unit" {
		if u := m.pickFor(a, at); u != nil {
			target = u.ID
		}
	}
	m.c.Cast(slot, at, target)
	if m.order.Kind == nav.Point && (a.Shape == "dash" || a.Recoil > 0) {
		m.order = nav.Order{}
	}
}

// pickFor is whom an ability on a unit is for: the one nearest to where it
// was pointed, in reach.
func (m *matchScene) pickFor(a *data.Ability, at nav.Vec) *proto.Unit {
	var best *proto.Unit
	bd := math.Inf(1)
	for i := range m.units {
		u := &m.units[i]
		friend := int(u.Team) == m.c.Team
		switch {
		case u.ID == m.me() || u.Kind >= uint8(sim.Tower):
			continue
		case friend && (len(a.Friend) == 0 || u.Kind != uint8(sim.Hero) && !a.Join && !a.Swap):
			continue
		case !friend && (len(a.Foe) == 0 || !m.enemy(u)):
			continue
		}
		if u.Pos.Dist(m.c.Me())-m.c.Size(u) > a.Range+0.4 {
			continue
		}
		if d := u.Pos.Dist(at); d < bd {
			best, bd = u, d
		}
	}
	return best
}

// quick is where an ability goes when its button is only tapped: at the
// best target around, else straight ahead.
func (m *matchScene) quick(slot int) nav.Vec {
	me := m.c.Me()
	if slot == heldSlot { // all of them are good to have close by
		return me
	}
	a := &m.c.Abil.Abilities[slot]
	r := reach(a) + 0.5
	if reels(a) { // a hook is for the enemy, unless there is none
		if u := m.nearest(r, m.enemy); u != nil {
			return u.Pos
		}
	}
	if allies(a) {
		// The friend who needs it most, if one is hurt.
		var worst *proto.Unit
		low := 0.95
		for i := range m.units {
			u := &m.units[i]
			if int(u.Team) == m.c.Team && u.Kind == uint8(sim.Hero) && u.ID != m.me() && u.Pos.Dist(me) <= r && u.HP/u.Max < low {
				worst, low = u, u.HP/u.Max
			}
		}
		if worst != nil {
			return worst.Pos
		}
		if a.Summon != nil { // of use where one stands oneself
			return me
		}
	}
	if a.Shape != "dash" && !a.Join && !a.Swap {
		if u := m.nearest(r, m.enemy); u != nil {
			return u.Pos
		}
	}
	if m.order.Kind == nav.Dir {
		if a.Recoil > 0 { // that way is where it throws the hero
			return me.Sub(m.order.At.Mul(a.Range))
		}
		return me.Add(m.order.At.Mul(a.Range))
	}
	if u := m.unit(m.me()); u != nil {
		return me.Add(nav.Vec{X: math.Cos(u.Face), Y: math.Sin(u.Face)}.Mul(a.Range))
	}
	return me
}

// aimPoint is where a held ability button points: as far along the drag as
// the thumb is along its travel.
func (m *matchScene) aimPoint() (nav.Vec, bool) {
	p := m.aim.p
	if p == nil || p.far < 14 {
		return m.quick(m.aim.slot), false
	}
	dx, dy := float64(p.x-p.x0), float64(p.y-p.y0)
	l := math.Hypot(dx, dy)
	a := m.abil(m.aim.slot)
	far := min(1, l/70) * a.Range
	if a.Shape == "bolt" || a.Shape == "dash" && !a.Leap {
		far = a.Range
	}
	return m.c.Me().Add(m.cam.dir(dx, dy).Norm().Mul(far)), true
}

func (m *matchScene) drawAim(dst *ebiten.Image) {
	if m.aim == nil {
		return
	}
	a := m.abil(m.aim.slot)
	me := m.c.MeDrawn()
	at, _ := m.aimPoint()
	col := color.NRGBA{140, 200, 255, 90}
	if m.aim.cancel {
		col = color.NRGBA{255, 80, 80, 60}
	}
	line := col
	line.A = 200
	d := at.Sub(me)
	switch a.Shape {
	case "bolt", "dash":
		w := max(a.Radius, 0.3)
		if a.Tow > 0 { // whom it takes along
			m.cam.circle(dst, ring, me, a.Tow, line)
		}
		if a.Leap {
			m.cam.circle(dst, ring, me, a.Range, col)
			m.cam.circle(dst, disc, at, max(a.Land, 0.5), col)
			m.cam.circle(dst, ring, at, max(a.Land, 0.5), line)
			return
		}
		m.path(me, d.Norm().Mul(a.Range), a, func(from, d nav.Vec) { m.cam.strip(dst, from, d, w, col) })
		if a.Recoil > 0 { // where it throws the hero
			back := d.Norm().Mul(-a.Recoil)
			m.cam.strip(dst, me, back, 0.12, line)
			m.cam.circle(dst, ring, me.Add(back), m.c.Hero.Size, line)
		}
		if a.Leave > 0 {
			m.cam.circle(dst, disc, me, a.Leave, col)
			m.cam.circle(dst, ring, me, a.Leave, line)
		}
		if a.Land > 0 {
			m.cam.circle(dst, ring, me.Add(d.Norm().Mul(a.Range)), a.Land, line)
		}
	case "area", "trap":
		m.cam.circle(dst, ring, me, a.Range, col)
		if d.Len() > a.Range {
			at = me.Add(d.Norm().Mul(a.Range))
		}
		r := max(a.Radius, 0.5)
		m.cam.circle(dst, disc, at, r, col)
		m.cam.circle(dst, ring, at, r, line)
		if s := a.Summon; s != nil {
			if u := &m.c.Set.Units[m.c.Set.Unit(s.Unit)]; u.Kind == "turret" && u.Range > r { // how far it will shoot
				m.cam.circle(dst, ring, at, u.Range, col)
			}
		}
	case "around":
		if a.Radius > 100 { // everyone, wherever they are
			for i := range m.units {
				if u := &m.units[i]; int(u.Team) == m.c.Team && u.Kind == uint8(sim.Hero) {
					m.cam.circle(dst, ring, u.Pos, 0.9, line)
				}
			}
			return
		}
		r := max(a.Radius, 0.8)
		m.cam.circle(dst, disc, me, r, col)
		m.cam.circle(dst, ring, me, r, line)
	case "unit":
		m.cam.circle(dst, ring, me, a.Range, col)
		if u := m.pickFor(a, at); u != nil {
			m.cam.circle(dst, ring, u.Pos, 0.9, line)
		}
	}
}

// path goes along the way of something flying from a place, which for what
// bounces has corners.
func (m *matchScene) path(from, d nav.Vec, a *data.Ability, part func(from, d nav.Vec)) {
	if a.Bounce == 0 {
		part(from, d)
		return
	}
	g := m.c.Grid
	const step = 0.25
	at, left := from, d.Len()
	d = d.Norm().Mul(step)
	for n := a.Bounce; left > 0; left -= step {
		to := at.Add(d)
		if g.At(to) != nav.Wall {
			at = to
			continue
		}
		if n == 0 {
			break
		}
		n--
		part(from, at.Sub(from))
		from, d = at, g.Bounce(at, d)
	}
	part(from, at.Sub(from))
}

// Drawing.

func (m *matchScene) model(u *proto.Unit) string {
	side := "_them"
	if int(u.Team) == m.c.Team {
		side = "_us"
	}
	if u.Kind == uint8(sim.Hero) {
		return m.c.Set.Heroes[int(u.Type)%len(m.c.Set.Heroes)].Model + side
	}
	return m.c.Set.Units[int(u.Type)%len(m.c.Set.Units)].Model + side
}

// thing is anything drawn between the rows of the ground.
type thing struct {
	y    float64
	draw func()
}

func (m *matchScene) draw(dst *ebiten.Image) {
	c, cam := m.c, &m.cam
	dst.Fill(color.RGBA{36, 40, 44, 255})
	if m.shake > 0.3 {
		at := cam.at
		cam.at.X += math.Sin(float64(m.ticks)*2.3) * m.shake * 0.012
		cam.at.Y += math.Cos(float64(m.ticks)*3.1) * m.shake * 0.012
		defer func() { cam.at = at }()
	}
	vw, vh := cam.size()
	top := cam.at.Y - float64(cam.h)/(2*cam.tile*squash)
	bottom := cam.at.Y + float64(cam.h)/(2*cam.tile*squash) + head
	left, right := cam.at.X-float64(cam.w)/(2*cam.tile), cam.at.X+float64(cam.w)/(2*cam.tile)
	in := func(v nav.Vec, slack float64) bool {
		return v.X > left-slack && v.X < right+slack && v.Y > top-slack && v.Y < bottom+slack
	}

	var things []thing
	m.cover = append(m.cover[:0], make([]bool, len(m.tops))...)
	add := func(p nav.Vec, slack float64, f func(x, y float64)) {
		v := cam.turn(p)
		if in(v, slack) {
			high := up(m.level(p))
			m.hidden(v, high)
			x, y := cam.view(v, high)
			things = append(things, thing{v.Y, func() { f(x, y) }})
		}
	}
	for i := range m.units {
		u := &m.units[i]
		add(u.Pos, 3, func(x, y float64) { m.drawUnit(dst, u, x, y) })
	}
	for _, s := range c.Shots() {
		add(s.Pos, 1, func(x, y float64) { m.drawShot(dst, &s, x, y) })
	}
	last := c.Last()
	for i, g := range c.Welcome.Map.Gatepaths {
		if last != nil && last.Gates>>i&1 != 0 {
			continue
		}
		side := "_them"
		if g.Team == c.Team {
			side = "_us"
		}
		x0, y0, x1, y1 := float64(g.Gate[0]), float64(g.Gate[1]), float64(g.Gate[2]+1), float64(g.Gate[3]+1)
		across, n := nav.Vec{X: 1}, x1-x0
		if y1-y0 > n {
			across, n = nav.Vec{Y: 1}, y1-y0
		}
		mid := nav.Vec{X: (x0 + x1) / 2, Y: (y0 + y1) / 2}
		for k := 0.5; k < n/2; k++ {
			p := mid.Add(across.Mul((k*2 - n/2)))
			add(p, 3, func(x, y float64) {
				m.a.models.work(dst, "gate"+side, x, y, cam.angle(across.Angle())+math.Pi/2, 1, cam.tile)
			})
		}
	}
	for i, p := range c.Welcome.Map.Points {
		add(p.At.Vec(), 3, func(x, y float64) {
			m.drawPoint(dst, i, x, y)
		})
	}
	for _, s := range c.Welcome.Map.Springs {
		n := len(things)
		add(s.At.Vec(), 2, func(x, y float64) { m.drawSpring(dst, s, x, y) })
		for i := range things[n:] { // under whoever stands on it
			things[n+i].y -= 0.8
		}
	}
	for i, p := range c.Welcome.Map.Pickups {
		if x := m.lies(i); x != nil {
			add(p.Vec(), 2, func(sx, sy float64) { m.drawPickup(dst, x, sx, sy) })
		}
	}
	for i, o := range m.orbs() {
		add(o.Pos, 1, func(x, y float64) { m.drawOrb(dst, i, o, x, y) })
	}
	for _, f := range c.Fields() {
		if name := m.wardAt(&f); name != "" {
			add(f.Pos, 2, func(x, y float64) { m.a.models.work(dst, name, x, y, 0.4, 0.8, cam.tile) })
		}
	}
	for y := range c.Grid.H {
		for x := range c.Grid.W {
			i := y*c.Grid.W + x
			if c.Grid.Height[i] != nav.Wall || (x*7+y*13)%11 > 2 {
				continue
			}
			p := nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5}
			if !m.solid(x, y) {
				continue
			}
			add(p, 2, func(sx, sy float64) {
				name := "tree"
				if (x*3+y*5)%4 == 0 {
					name = "rock"
				}
				if m.ground.look == clockwork {
					name = [...]string{"cog", "chimney", "cog", "boiler"}[(x*3+y*5)%4]
				}
				if m.ground.night {
					m.a.models.dim.Scale(0.42, 0.5, 0.8, 1)
				}
				m.a.models.work(dst, name, sx, sy, float64((x*5+y*3)%7), 0.75, cam.tile)
				m.a.models.dim.Reset()
			})
		}
	}
	sort.SliceStable(things, func(a, b int) bool { return things[a].y < things[b].y })

	first, end := max(0, int(top)), min(int(vh), int(bottom)+1)
	// Everything flat lies on the ground before anything stands on it, so
	// the rows go first where nothing rises between them.
	k := 0
	for r := first; r < end; r++ {
		m.ground.row(dst, r)
	}
	m.drawFlat(dst)
	for r := first; r < end; r++ {
		if r >= 0 && m.rises(r, int(vw)) {
			m.wallRow(dst, r)
		}
		for ; k < len(things) && things[k].y < float64(r+1); k++ {
			things[k].draw()
		}
	}
	for ; k < len(things); k++ {
		things[k].draw()
	}
	m.fog.draw(dst)
	m.fx.over(dst, cam)
	for i := range m.units {
		if u := &m.units[i]; in(cam.turn(u.Pos), 2) {
			m.drawBar(dst, u)
		}
	}
	m.drawCountdowns(dst)
	m.drawPings(dst)
	m.drawJeers(dst)
	m.hud.draw(dst)
	m.drawWheel(dst)
}

func (m *matchScene) level(p nav.Vec) float64 {
	h := m.c.Grid.Smooth(p)
	if h == nav.Wall {
		// Buildings stand in the wall, on the ground.
		if m.solid(int(p.X), int(p.Y)) {
			return nav.Wall
		}
		return 0
	}
	return h
}

// solid reports whether a wall tile has no building in it.
func (m *matchScene) solid(x, y int) bool {
	p := nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5}
	near := func(q nav.Vec) bool { return math.Abs(q.X-p.X) < 1.4 && math.Abs(q.Y-p.Y) < 1.4 }
	mp := m.c.Welcome.Map
	for _, g := range mp.Gatepaths {
		for _, t := range g.Towers {
			if near(t.Vec()) {
				return false
			}
		}
	}
	for _, d := range mp.Defenders {
		if near(d.At.Vec()) {
			return false
		}
	}
	return !near(mp.Core.Vec()) && !near(mp.Core1.Vec())
}

// hidden marks the tiles in front of something that are so much higher that
// they hide some of it.
func (m *matchScene) hidden(v nav.Vec, high float64) {
	w, _ := m.cam.size()
	vw := int(w)
	x, y := int(v.X), int(v.Y)
	for k := 1; k <= 3; k++ {
		for c := max(0, x-1); c <= min(vw-1, x+1); c++ {
			if i := (y+k)*vw + c; y+k >= 0 && i < len(m.tops) && m.tops[i] > high+float64(k-1)*squash+0.05 {
				m.cover[i] = true
			}
		}
	}
}

// stands reports whether a tile, as the camera sees the map, is drawn again
// over what is behind it, and how high it is.
func (m *matchScene) stands(r, c, vw int) (float64, bool) {
	i := r*vw + c
	return m.tops[i], m.tops[i] == wallUp || m.cover[i]
}

// rises reports whether anything in a row stands up over what is behind.
func (m *matchScene) rises(r, vw int) bool {
	for c := range vw {
		if _, ok := m.stands(r, c, vw); ok {
			return true
		}
	}
	return false
}

// wallRow draws a row again, but only what stands up in it, over the units
// behind.
func (m *matchScene) wallRow(dst *ebiten.Image, r int) {
	vw, _ := m.cam.size()
	from, high := -1, 0.0
	flush := func(to int) {
		if from < 0 {
			return
		}
		x0, y0 := m.cam.view(nav.Vec{X: float64(from), Y: float64(r)}, high)
		x1, y1 := m.cam.view(nav.Vec{X: float64(to), Y: float64(r + 1)}, 0)
		clip := dst.Bounds()
		clip.Min.X, clip.Max.X = max(clip.Min.X, int(math.Round(x0))), min(clip.Max.X, int(math.Round(x1)))
		clip.Min.Y, clip.Max.Y = max(clip.Min.Y, int(y0)), min(clip.Max.Y, int(math.Ceil(y1)))
		if clip.Dx() > 0 && clip.Dy() > 0 {
			m.ground.row(dst.SubImage(clip).(*ebiten.Image), r)
		}
		from = -1
	}
	for c := range int(vw) + 1 {
		h, ok := 0.0, false
		if c < int(vw) {
			h, ok = m.stands(r, c, int(vw))
		}
		if !ok || h != high {
			flush(c)
		}
		if ok && from < 0 {
			from, high = c, h
		}
	}
}

// drawFlat draws what lies on the ground.
func (m *matchScene) drawFlat(dst *ebiten.Image) {
	c, cam := m.c, &m.cam
	if m.ground.night {
		m.drawLights(dst)
	}
	for _, p := range []nav.Vec{c.Welcome.Map.Spawn.Vec(), c.Welcome.Map.Spawn1.Vec()} {
		cam.circle(dst, ring, p, c.Set.Rules.FountainRadius, color.NRGBA{160, 230, 255, 70})
	}
	last := c.Last()
	for i := range m.units {
		u := &m.units[i]
		if u.Kind == uint8(sim.Core) && last != nil && last.Exposed>>u.Team&1 == 0 {
			cam.circle(dst, ring, u.Pos, 2, color.NRGBA{200, 220, 255, 120}) // shielded
		}
		if u.Kind == uint8(sim.Turret) && c.Set.Units[u.Type].Mend > 0 { // where it heals
			r := c.Set.Units[u.Type].Range
			t := math.Mod(float64(m.ticks)/60, 1)
			cam.circle(dst, disc, u.Pos, r, fade(healCol, 0.12))
			cam.circle(dst, ring, u.Pos, r, fade(m.sideCol(u.Team), 0.8))
			cam.circle(dst, ring, u.Pos, r*t, fade(healCol, 0.7*(1-t)))
		}
		// The reach of an enemy tower shows when the hero comes near it.
		if (u.Kind == uint8(sim.Tower) || u.Kind == uint8(sim.Defender) || u.Kind == uint8(sim.Turret) && c.Set.Units[u.Type].Mend == 0) && int(u.Team) != c.Team {
			r := c.Set.Units[u.Type].Range + c.Hero.Size
			if d := u.Pos.Dist(c.Me()); d < r+2.5 {
				cam.circle(dst, ring, u.Pos, r, color.NRGBA{255, 110, 80, uint8(150 * min(1, (r+2.5-d)/2))})
			}
		}
	}
	for _, f := range c.Fields() {
		if a := m.trap(&f); a != nil { // only one's own team is told of it
			v := cam.turn(f.Pos)
			x, y := cam.view(v, up(m.level(f.Pos)))
			cam.circle(dst, ring, f.Pos, f.Radius, fade(usCol, 0.5+0.2*math.Sin(float64(m.ticks)/9)))
			m.a.icons.draw(dst, m.a.icons.ofAbility(a), x, y, 2, look{faint: 0.25})
			continue
		}
		col := heroCol(c.Set, int(f.Hero))
		edge := usCol
		if int(f.Team) != c.Team {
			edge = themCol
		}
		cam.circle(dst, disc, f.Pos, f.Radius, fade(col, 0.22+0.05*math.Sin(float64(m.ticks)/5)))
		cam.circle(dst, ring, f.Pos, f.Radius, fade(edge, 0.8))
		if a := m.ability(f.Hero, f.Slot); a != nil && a.Catch {
			m.bars(dst, f.Pos, f.Radius, edge)
		}
	}
	m.drawPointsFlat(dst)
	m.drawSpotsFlat(dst)
	m.drawSpringsFlat(dst)
	m.drawOrbsFlat(dst)
	m.fx.under(dst, cam)
	m.drawPingsFlat(dst)
	if m.order.Kind == nav.Attack {
		if u := m.unit(m.order.Target); u != nil {
			cam.circle(dst, ring, u.Pos, c.Size(u)+0.35, fade(painCol, 0.9))
		}
	}
	m.drawAim(dst)
}

// drawLights lights the night up around whatever shines in it.
func (m *matchScene) drawLights(dst *ebiten.Image) {
	near := func(p nav.Vec, r float64) bool {
		x, y := m.cam.screen(p, 0)
		r *= m.cam.tile
		return x > -r && y > -r && x < float64(m.a.w)+r && y < float64(m.a.h)+r
	}
	for i, p := range m.c.Welcome.Map.Points {
		if at := p.At.Vec(); near(at, 7) {
			k := 0.2
			if m.opened(i) { // awake
				k = 0.45 + 0.1*math.Sin(float64(m.ticks)/14)
			}
			m.cam.light(dst, at, 7, fade(m.sideCol(m.point(i).Team), k))
		}
	}
	for i := range m.units {
		u := &m.units[i]
		r, k, col := 0.0, 0.3, usCol
		if int(u.Team) != m.c.Team {
			col = themCol
		}
		switch {
		case u.Flags&sim.FlagHide != 0: // no light on who hides
			continue
		case u.Kind == uint8(sim.Hero):
			r, col = 3.2, color.RGBA{190, 205, 255, 255}
		case u.Kind == uint8(sim.Tower) || u.Kind == uint8(sim.Turret):
			r = 4
		case u.Kind >= uint8(sim.Defender):
			r = 6
		case m.big(u):
			r, k, col = 5, 0.5, goldCol
		default:
			continue
		}
		if near(u.Pos, r) {
			m.cam.light(dst, u.Pos, r, fade(col, k))
		}
	}
}

// bigSize is from what size on a creep is one to watch out for.
const bigSize = 0.9

func (m *matchScene) big(u *proto.Unit) bool {
	return u.Kind == uint8(sim.Creep) && m.c.Set.Units[u.Type].Size >= bigSize
}

// trap is the ability behind a field that is a trap still waiting, or nil.
func (m *matchScene) trap(f *proto.Field) *data.Ability {
	if a := m.ability(f.Hero, f.Slot); a != nil && a.Shape == "trap" {
		return a
	}
	return nil
}

// ability is what a shot or field in a snapshot came from, before upgrades:
// 0 to 2 are a hero's abilities, 3 and 4 its ultimates, from sim.HeldSlot on
// the pickups. Nil for anything else.
func (m *matchScene) ability(hero, slot uint8) *data.Ability {
	if slot >= sim.HeldSlot {
		if p := m.pickup(slot - sim.HeldSlot); p != nil {
			return &p.Ability
		}
		return nil
	}
	if int(hero) >= len(m.c.Set.Heroes) || slot > 4 {
		return nil
	}
	h := &m.c.Set.Heroes[hero]
	if slot > 2 {
		return &h.Ultimates[slot-3].Ability
	}
	return &h.Abilities[slot]
}

// thrower is the unit a shot most likely came from: the hero of that kind and
// team that is right behind it.
func (m *matchScene) thrower(s *proto.Shot) *proto.Unit {
	var best *proto.Unit
	bd := math.Inf(1)
	for i := range m.units {
		u := &m.units[i]
		if u.Kind != uint8(sim.Hero) || u.Type != s.Hero || u.Team != s.Team {
			continue
		}
		to := s.Pos.Sub(u.Pos)
		off := math.Abs(to.X*math.Sin(s.Dir) - to.Y*math.Cos(s.Dir))
		if off < bd {
			best, bd = u, off
		}
	}
	return best
}

// haul is somebody on a hook.
type haul struct {
	by    uint16
	until int
}

// chain draws links from one place on the screen to another.
func (m *matchScene) chain(dst *ebiten.Image, x0, y0, x1, y1 float64) {
	n := int(math.Hypot(x1-x0, y1-y0)/5) + 1
	for i := range n {
		t := float64(i) / float64(n)
		x, y := float32(math.Round(x0+(x1-x0)*t)), float32(math.Round(y0+(y1-y0)*t))
		if i%2 == 0 {
			vector.FillRect(dst, x-2, y-2, 4, 4, color.RGBA{58, 64, 76, 255}, false)
			vector.FillRect(dst, x-1, y-1, 2, 2, color.RGBA{190, 198, 210, 255}, false)
		} else {
			vector.FillRect(dst, x-1, y-1, 3, 2, color.RGBA{128, 136, 150, 255}, false)
		}
	}
}

// bars draws the edge of a field that keeps shots out.
func (m *matchScene) bars(dst *ebiten.Image, at nav.Vec, r float64, col color.RGBA) {
	n := int(r * 7)
	z := m.level(at)
	for i := range n {
		t := 2 * math.Pi * float64(i) / float64(n)
		x, y := m.cam.view(m.cam.turn(at.Add(nav.Vec{X: math.Cos(t), Y: math.Sin(t)}.Mul(r))), up(z))
		h := m.cam.tile * 0.7
		vector.FillRect(dst, float32(x)-1, float32(y-h), 3, float32(h), color.RGBA{74, 82, 96, 255}, false)
		vector.FillRect(dst, float32(x)-1, float32(y-h), 1, float32(h), color.RGBA{170, 180, 196, 255}, false)
		vector.FillRect(dst, float32(x)-1, float32(y-h)-2, 3, 2, col, false)
	}
}

func (m *matchScene) drawUnit(dst *ebiten.Image, u *proto.Unit, x, y float64) {
	cam := &m.cam
	if u.Kind >= uint8(sim.Tower) {
		a := math.Pi / 8
		m.a.models.work(dst, m.model(u), x, y, a, 1, cam.tile)
		return
	}
	r := m.c.Size(u)
	if u.Flags&sim.FlagHide == 0 {
		cam.circle(dst, disc, u.Pos, r*1.1, color.NRGBA{0, 0, 0, 70})
	}
	if u.Kind == uint8(sim.Hero) {
		col := usCol
		if u.ID == m.me() {
			col = meCol
		} else if int(u.Team) != m.c.Team {
			col = themCol
		}
		cam.circle(dst, ring, u.Pos, r+0.18, fade(col, 0.9))
	}
	anim := "idle"
	switch {
	case u.Bits&(proto.BitSwing|proto.BitCast) != 0:
		anim = "strike"
	case u.Bits&(proto.BitWalk|proto.BitDash) != 0:
		anim = "walk"
	}
	if h, ok := m.hauls[u.ID]; ok {
		by := m.unit(h.by)
		if m.ticks > h.until || by == nil || by.Pos.Dist(u.Pos) < 1.2 {
			delete(m.hauls, u.ID)
		} else {
			x0, y0 := cam.view(cam.turn(by.Pos), up(m.level(by.Pos)))
			m.chain(dst, x0, y0-cam.tile*0.55, x, y-cam.tile*0.7)
		}
	}
	lift := m.aloft(u)
	if u.Bits&proto.BitDash == 0 {
		y -= cam.tile * lift
	} else {
		y -= cam.tile * max(0.5, lift)
		m.fx.burst(u.Pos, 1, 0.5, heroCol(m.c.Set, int(u.Type)))
	}
	tick, faint := m.ticks*2+btoi(!m.half), u.Flags&sim.FlagHide != 0
	if u.Bits&(proto.BitMounted|proto.BitMounting) != 0 {
		steed, there := "strider_them", u.Bits&proto.BitMounted != 0
		if int(u.Team) == m.c.Team {
			steed = "strider_us"
		}
		m.a.models.unit(dst, riding|uint32(u.ID), steed, anim, x, y, cam.angle(u.Face), cam.tile*steedSize, tick, faint || !there)
		if there {
			y -= cam.tile * saddle
			anim = "idle" // it sits
			if u.Bits&proto.BitWalk != 0 && m.ticks%5 == 0 {
				m.fx.burst(u.Pos, 1, 0.6, dustCol)
			}
		}
	}
	m.a.models.unit(dst, uint32(u.ID), m.model(u), anim, x, y, cam.angle(u.Face), cam.tile, tick, faint)
	if u.Kind == uint8(sim.Creep) && m.c.Set.Units[u.Type].Tend > 0 {
		m.drawTending(u)
	}
	if u.Flags&sim.FlagStun != 0 {
		for i := range 3 {
			t := float64(m.ticks)/6 + float64(i)*2.1
			vector.FillCircle(dst, float32(x+math.Cos(t)*cam.tile*0.4), float32(y-cam.tile*1.25+math.Sin(t)*4), 2, goldCol, false)
		}
	}
	if u.Flags&sim.FlagRecall != 0 { // sparks going up around it
		for i := range 7 {
			t := math.Mod(float64(m.ticks)/45+float64(i)/7, 1)
			a := float64(i)*2.4 + float64(m.ticks)/18
			px, py := x+math.Cos(a)*cam.tile*0.6, y+math.Sin(a)*cam.tile*0.3-t*cam.tile*1.7
			vector.FillRect(dst, float32(px)-1, float32(py)-2, 2, 5, fade(homeCol, 1-t), false)
		}
	}
	if u.Flags&sim.FlagTake != 0 { // drawing something up from the ground
		for i := range 5 {
			t := math.Mod(float64(m.ticks)/30+float64(i)/5, 1)
			a := float64(i) * 2.4
			px, py := x+math.Cos(a)*cam.tile*0.7*(1-t), y+math.Sin(a)*cam.tile*0.35*(1-t)-t*cam.tile*0.8
			vector.FillRect(dst, float32(px)-1, float32(py)-1, 3, 3, fade(goldCol, 1-t*0.6), false)
		}
	}
	if u.Flags&sim.FlagFuse != 0 { // puffs of steam and a red light
		for i := range 4 {
			t := math.Mod(float64(m.ticks)/26+float64(i)/4, 1)
			a := float64(i)*1.9 + 0.7
			px, py := x+math.Cos(a)*cam.tile*(0.25+0.35*t), y-cam.tile*(0.7+0.9*t)
			vector.FillCircle(dst, float32(px), float32(py), float32(2+4*t), fade(steamCol, 0.75*(1-t)), false)
		}
		if m.ticks/8%2 == 0 {
			vector.FillCircle(dst, float32(x), float32(y-cam.tile*0.75), 3, painCol, false)
		}
	}
	if u.Flags&sim.FlagSleep != 0 {
		for i := range 2 {
			t := math.Mod(float64(m.ticks)/70+float64(i)*0.5, 1)
			m.a.icons.draw(dst, "b-sleep", x+cam.tile*(0.3+0.35*t), y-cam.tile*(1.0+0.9*t), 1, look{faint: float32(t * t)})
		}
	}
}

// steedSize is how much bigger than heroes what they ride is drawn, and saddle
// how high up they sit on it, in tiles.
const steedSize, saddle = 1.65, 0.68

// dustCol is what a steed kicks up.
var dustCol = color.RGBA{196, 176, 140, 255}

// steamCol is what comes off somebody with something about to go off on them.
var steamCol = color.RGBA{236, 232, 222, 255}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *matchScene) drawShot(dst *ebiten.Image, s *proto.Shot, x, y float64) {
	col := basicCol
	r := 2.5
	switch {
	case s.Look == sim.ShellLook:
		col, r = color.RGBA{255, 160, 70, 255}, 8
		h := m.shellUp(s)
		m.cam.circle(dst, disc, s.Pos, 0.4, color.NRGBA{0, 0, 0, 90})
		m.fx.smoke(s.Pos, h)
		y -= h * m.cam.tile
	case s.Look == 1:
		col, r = usCol, 4.5
		if int(s.Team) != m.c.Team {
			col = themCol
		}
	case s.Look >= 2:
		col, r = heroCol(m.c.Set, int(s.Hero)), 5.5
		m.fx.burst(s.Pos, 1, 0.4, col)
		if ab := m.ability(s.Hero, s.Look-2); ab != nil {
			if ab.Radius > 0.8 { // a whole front of it
				for i := -3; i <= 3; i++ {
					k := float64(i) / 3
					side := nav.Vec{X: -math.Sin(s.Dir), Y: math.Cos(s.Dir)}.Mul(k * ab.Radius)
					back := nav.Vec{X: math.Cos(s.Dir), Y: math.Sin(s.Dir)}.Mul(-0.5 * k * k)
					px, py := m.cam.view(m.cam.turn(s.Pos.Add(side).Add(back)), up(m.level(s.Pos)))
					vector.FillCircle(dst, float32(px), float32(py-m.cam.tile*0.4), float32(6-2*math.Abs(k)), fade(col, 0.8), true)
				}
			}
			if reels(ab) {
				if u := m.thrower(s); u != nil { // the chain it hangs on
					x0, y0 := m.cam.view(m.cam.turn(u.Pos), up(m.level(u.Pos)))
					m.chain(dst, x0, y0-m.cam.tile*0.55, x, y-m.cam.tile*0.55)
				}
			}
		}
	case s.Hero != 255:
		col = heroCol(m.c.Set, int(s.Hero))
		r = 3
	}
	y -= m.cam.tile * 0.55
	a := m.cam.angle(s.Dir)
	for i := 3; i >= 0; i-- {
		k := float64(i) * r * 0.9
		vector.FillCircle(dst, float32(x-math.Cos(a)*k), float32(y-math.Sin(a)*k*squash), float32(r*(1-float64(i)*0.2)), fade(col, 1-float64(i)*0.24), true)
	}
	vector.FillCircle(dst, float32(x), float32(y), float32(r*0.5), color.White, true)
}

func (m *matchScene) drawBar(dst *ebiten.Image, u *proto.Unit) {
	t := m.cam.tile
	w, h, high := t*0.8, 3.0, 1.15
	switch sim.Kind(u.Kind) {
	case sim.Hero:
		w, h, high = t*1.6, 6, 1.75
	case sim.Creep:
		if m.big(u) {
			w, h, high = t*2.2, 5, 2.5
		} else if u.HP >= u.Max {
			return
		}
	case sim.Tower:
		w, h, high = t*1.8, 5, 2.3
	case sim.Turret:
		w, h, high = t*1.2, 4, 1.4
	case sim.Defender:
		w, h, high = t*2.6, 6, 2.9
	case sim.Core:
		w, h, high = t*3.2, 7, 3.3
	}
	if u.Bits&proto.BitMounted != 0 {
		high += saddle
	}
	x, y := m.cam.screen(u.Pos, high+m.aloft(u))
	x, y = math.Round(x-w/2), math.Round(y)
	col := usCol
	if u.ID == m.me() {
		col = meCol
	} else if int(u.Team) != m.c.Team {
		col = themCol
	}
	if !m.c.CanHurt(u) {
		col = color.RGBA{150, 160, 175, 255}
	}
	rect := func(x, y, w, h float64, c color.Color) {
		vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
	}
	rect(x-1, y-1, w+2, h+2, color.RGBA{12, 12, 18, 230})
	full := max(u.Max, u.HP+u.Shield)
	if full <= 0 {
		return
	}
	rect(x, y, w*u.HP/full, h, col)
	rect(x, y, w*u.HP/full, 1, shade(col, 1.3))
	if u.Shield > 0 {
		rect(x+w*u.HP/full, y, w*u.Shield/full, h, color.RGBA{235, 240, 250, 255})
	}
	if u.Kind != uint8(sim.Hero) {
		return
	}
	k, busy := m.returning(), homeCol
	if k == 0 {
		k, busy = m.taking(), goldCol
	}
	if t := m.mounting(); k == 0 && t < 1 {
		k, busy = t, mountCol
	}
	if u.ID == m.me() && k > 0 { // how far its return to spawn is, or taking a pickup, or mounting
		rect(x-1, y+h+7, w+2, 5, color.RGBA{12, 12, 18, 230})
		rect(x, y+h+8, w*k, 3, busy)
	}
	for hp := 250.0; hp < full; hp += 250 { // a notch each 250, to read at a glance
		rect(x+w*hp/full, y, 1, h*0.6, color.RGBA{12, 12, 18, 200})
	}
	label(dst, fmt.Sprint(u.Level), x-8, y-4, 1, color.NRGBA{255, 240, 200, 255})
	if n := m.names[u.ID]; n != "" && u.ID != m.me() {
		label(dst, n, x+w/2, y-15, 1, fade(color.RGBA{230, 230, 235, 255}, 0.85))
	}
	icons := []struct {
		f   uint16
		col color.RGBA
	}{{sim.FlagSlow, color.RGBA{120, 190, 255, 255}}, {sim.FlagRoot, color.RGBA{150, 110, 70, 255}}, {sim.FlagHaste, color.RGBA{180, 255, 180, 255}},
		{sim.FlagGuard, color.RGBA{220, 220, 230, 255}}, {sim.FlagWeak, painCol}, {sim.FlagRage, color.RGBA{255, 170, 60, 255}}, {sim.FlagLinked, color.RGBA{255, 236, 150, 255}},
		{sim.FlagSilence, color.RGBA{190, 120, 255, 255}}, {sim.FlagThorns, color.RGBA{90, 210, 200, 255}}, {sim.FlagSaved, color.RGBA{150, 255, 150, 255}}, {sim.FlagFuse, steamCol}}
	k = 0
	for _, i := range icons {
		if u.Flags&i.f != 0 {
			rect(x+k, y+h+2, 4, 4, color.RGBA{12, 12, 18, 230})
			rect(x+k+0.5, y+h+2.5, 3, 3, i.col)
			k += 5
		}
	}
}

// leave goes back to the menu.
func (m *matchScene) leave() {
	if m.film == nil {
		m.a.home.leftMatch()
	}
	m.shut()
}

// shut closes the match here without leaving it.
func (m *matchScene) shut() {
	m.c.Close()
	m.a.match = nil
	m.a.in.cancel()
}

// join connects to a match in the background.
func join(ctx context.Context, dial func(context.Context) (*netclient.Client, error)) <-chan joined {
	ch := make(chan joined, 1)
	go func() {
		c, err := dial(ctx)
		ch <- joined{c, err}
	}()
	return ch
}

type joined struct {
	c   *netclient.Client
	err error
}
