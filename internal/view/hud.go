package view

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// hud is what lies over the match: ability buttons, minimap, scores, the
// choices a level brings. The boxes are a spocari/ui document; the round
// things are painted into its elements.
type hud struct {
	m     *matchScene
	doc   *ui.Document
	open  bool   // the talents are showing
	tab   int    // which of them
	board bool   // the scoreboard is showing
	side  int    // which of its sides: sideScores and so on
	shown string // what the scoreboard was last filled with
	peek  [2]int // the one there being read about: seat and column; -1 for none
	picks int    // choices taken when the list was last built
	list  string
	sel   int // the choice being read about, -1 for none
	mini  *ebiten.Image
	drag  *pointer // on the minimap
	sent  int      // ticks since a choice was sent
}

const hudMarkup = `
<div id="top">
	<div id="us" class="side"></div>
	<div id="clock" data-act="board"></div>
	<div id="them" class="side"></div>
</div>
<div id="points"></div>
<div id="mini" data-act="mini"></div>
<div id="net"></div>
<div id="menu" class="small" data-act="menu" data-hint="Menu and scores"></div>
<div id="levelup" data-act="open" data-hint="Level up"></div>
<div id="picks"></div>
<div id="attack" data-act="attack"></div>
<div id="b0" class="ab" data-slot="0"></div>
<div id="b1" class="ab" data-slot="1"></div>
<div id="b2" class="ab" data-slot="2"></div>
<div id="b3" class="ab" data-slot="3"></div>
<div id="b4" class="ab" data-slot="4"></div>
<div id="ping" data-act="ping" data-hint="Ping"></div>
<div id="taunt" data-hint="Taunt: everybody sees it. Press and slide"></div>
<div id="recall" data-act="recall" data-hint="Return to spawn: stand still, unhurt"></div>
<div id="mount" data-act="mount" data-hint="Mount up, a while after combat: stand still. Faster until you are hurt, stunned, rooted, thrown, attack or cast"></div>
<div id="tip"></div>
<div id="me"></div>
<div id="level" data-act="talents" data-hint="Talents"></div>
<div id="drop"></div>
` + filmMarkup + `
<div id="board"></div>
<div id="hint"></div>`

const hudCSS = `
#top { position: absolute; left: 50%; top: 6px; translate: -50% 0px; width: 172px; display: flex; gap: 4px; }
#points { position: absolute; left: 50%; translate: -50% 0px; display: flex; gap: 0px; background: #10141c99; }
.point { width: 26px; height: 20px; }
.side { width: 44px; text-align: center; padding: 3px 0px; background: #10141ccc; }
#us { color: #4aa3ff; }
#them { color: #ff8a3c; }
#clock { width: 76px; text-align: center; padding: 3px 0px; background: #10141ccc; color: #f0ecdc; }
#mini { position: absolute; left: 6px; top: 6px; background: #0c0f14; border: 1px solid #39424f; }
#net { position: absolute; right: 52px; top: 10px; width: 18px; height: 14px; }
.small { position: absolute; right: 6px; top: 6px; width: 44px; height: 30px; background: #10141ccc; border: 1px solid #39424f; }
#levelup { position: absolute; }
.ab, #attack, #ping, #recall, #mount, #taunt { position: absolute; }
#tip { position: absolute; background: #10141cee; border: 1px solid #46536a; padding: 6px; width: 230px; pointer-events: none; }
#me { position: absolute; pointer-events: none; }
#drop { position: absolute; left: 50%; translate: -50% 0px; width: 64px; height: 64px; background: #5a1c1ccc; border: 1px solid #ff5c54; }
#board { position: absolute; left: 50%; top: 50%; translate: -50% -50%; background: #10141cf4; border: 1px solid #46536a; padding: 10px; display: flex; flex-direction: column; gap: 5px; }
.row { display: flex; gap: 4px; padding: 3px 4px; background: #1a212c; }
.row.me { background: #23402c; }
.head { color: #8b95a3; display: flex; gap: 4px; padding: 0px 4px; }
.n { width: 104px; }
.v { width: 34px; text-align: right; }
.wide { width: 62px; text-align: right; }
.i { width: 20px; height: 14px; }` + filmCSS + `
.blows { display: flex; gap: 4px; justify-content: center; }
.blow:hover { background: #232c3a; }` + actCSS + talentCSS

func newHUD(m *matchScene) *hud {
	doc, err := ui.NewDocument(hudMarkup, hudCSS)
	if err != nil {
		panic(err) // our own markup
	}
	h := &hud{m: m, doc: doc, picks: -1, sel: -1, peek: [2]int{-1, -1}}
	for i := range 4 {
		doc.ByID(fmt.Sprintf("b%d", i)).Paint = func(dst *ebiten.Image, r image.Rectangle) { h.paintAbility(dst, r, i) }
	}
	doc.ByID("b4").Paint = h.paintHeld
	doc.ByID("attack").Paint = h.paintAttack
	doc.ByID("mini").Paint = h.paintMini
	doc.ByID("ping").Paint = h.paintPing
	doc.ByID("taunt").Paint = h.paintJeer
	doc.ByID("recall").Paint = h.paintRecall
	doc.ByID("mount").Paint = h.paintMount
	doc.ByID("me").Paint = h.paintMe
	doc.ByID("level").Paint = h.paintLevel
	doc.ByID("levelup").Paint = h.paintLevelUp
	doc.ByID("net").Paint = h.paintNet
	h.newPoints()
	h.newFilmBar()
	doc.ByID("menu").Paint = m.a.painted("menu", 1, nil)
	doc.ByID("drop").Paint = m.a.painted("cross", 3, nil)
	return h
}

func show(e *ui.Element, on bool) {
	if on {
		e.SetStyle("display", "block")
	} else {
		e.SetStyle("display", "none")
	}
}

func showFlex(e *ui.Element, on bool) {
	if on {
		e.SetStyle("display", "flex")
	} else {
		e.SetStyle("display", "none")
	}
}

func px(x int) string { return fmt.Sprintf("%dpx", x) }

// place puts an element by its middle.
func place(e *ui.Element, x, y, size int) {
	e.SetStyle("left", px(x-size/2))
	e.SetStyle("top", px(y-size/2))
	e.SetStyle("width", px(size))
	e.SetStyle("height", px(size))
}

// update lays the HUD out for the screen it is on. With fingers the
// buttons sit in an arc under the right thumb; with a mouse they are a
// smaller row in the middle.
func (h *hud) update() {
	m, a := h.m, h.m.a
	w, ht := a.w, a.h-a.bottom
	if h.sent++; h.sent == 0 {
		h.sent = 46 // put off for long enough
	}
	touch := a.in.touch
	h.layFilmBar()
	if m.film != nil {
		touch, ht = false, ht-filmHigh
	}
	show(h.doc.ByID("b4"), m.carried() != nil && m.over < 0)
	if touch {
		place(h.doc.ByID("b4"), w-186, ht-98, 50)
		place(h.doc.ByID("attack"), w-52, ht-54, 76)
		at := [4][2]int{{130, 38}, {118, 104}, {52, 138}, {198, 38}}
		for i, p := range at {
			place(h.doc.ByID(fmt.Sprintf("b%d", i)), w-p[0], ht-p[1], 58)
		}
		show(h.doc.ByID("attack"), true)
		place(h.doc.ByID("ping"), w-52, ht-196, 44)
		place(h.doc.ByID("recall"), w-112, ht-164, 44)
		place(h.doc.ByID("mount"), w-166, ht-150, 44)
		place(h.doc.ByID("taunt"), w-100, ht-212, 44)
	} else {
		show(h.doc.ByID("attack"), false)
		place(h.doc.ByID("b4"), max(22, w/2-78-52), ht-26, 40)
		for i := range 4 {
			place(h.doc.ByID(fmt.Sprintf("b%d", i)), w/2-78+i*52, ht-32, 48)
		}
		x, y := w/2-78+4*52, ht-28
		for _, id := range []string{"ping", "recall", "mount", "taunt"} {
			if x+20 > w { // no more room in this row: on top of it, clear of the health
				x, y = w/2-78+4*52+8, y-44
			}
			place(h.doc.ByID(id), x, y, 40)
			x += 44
		}
	}
	me := h.doc.ByID("me")
	mw := min(w-20, 230)
	x, y := w/2-mw/2, ht-76
	if touch {
		mw = min(150, w-230)
		x, y = 10, ht-22
	}
	if touch {
		place(h.doc.ByID("level"), 28, ht-50, 46)
	} else {
		place(h.doc.ByID("level"), x-22, y+8, 40)
	}
	me.SetStyle("left", px(x))
	me.SetStyle("top", px(y))
	me.SetStyle("width", px(mw))
	me.SetStyle("height", px(16))

	// The minimap keeps the map's shape and never takes much of a phone.
	vw, vh := m.cam.size()
	k := min(float64(a.h)*0.2/vh, float64(a.w)*0.24/vw)
	mini := h.doc.ByID("mini")
	mini.SetStyle("top", px(6+a.top))
	mini.SetStyle("width", px(int(vw*k)+2))
	mini.SetStyle("height", px(int(vh*k)+2))
	h.doc.ByID("top").SetStyle("top", px(6+a.top))
	h.doc.ByID("points").SetStyle("top", px(30+a.top))
	h.doc.ByID("menu").SetStyle("top", px(6+a.top))
	h.doc.ByID("net").SetStyle("top", px(40+a.top))
	h.doc.ByID("net").SetStyle("right", "6px")
	if a.w < 420 {
		// Beside the minimap, clear of the menu button.
		h.doc.ByID("top").SetStyle("translate", "-46% 0px")
		h.doc.ByID("points").SetStyle("translate", "-40% 0px")
	}
	if touch {
		place(h.doc.ByID("levelup"), w/2, ht*64/100, 72)
	} else {
		place(h.doc.ByID("levelup"), w/2, ht-118, 60)
	}
	h.doc.ByID("picks").SetStyle("top", px(a.top+max(44, (ht-260)*38/100)))
	h.doc.ByID("drop").SetStyle("top", px(a.top+ht*20/100))

	c := m.c
	s := &c.Scores
	kills := [2]int{}
	for i, x := range s.Seats {
		kills[c.Welcome.Seats[i].Team] += x.Kills
	}
	h.doc.ByID("us").Text = fmt.Sprint(kills[c.Team])
	h.doc.ByID("them").Text = fmt.Sprint(kills[1-c.Team])
	secs := 0
	if l := c.Last(); l != nil {
		secs = int(s.Time)
	}
	h.doc.ByID("clock").Text = fmt.Sprintf("%d:%02d", secs/60, secs%60)

	if len(c.Kit.Taken) != h.picks {
		h.picks = len(c.Kit.Taken)
		h.sent = 1000
	}
	h.board = h.board && m.over < 0
	showBoard := h.board || m.over >= 0 && m.overFor > 45 || !touch && ebiten.IsKeyPressed(ebiten.KeyTab)
	if m.over >= 0 {
		h.open = false
	}
	due := h.due()
	nag := due >= 0 && h.sent >= 0 // not just put off
	show(h.doc.ByID("levelup"), nag && !h.open && !showBoard && m.aim == nil)
	if h.open {
		h.buildPicks()
	}
	showFlex(h.doc.ByID("picks"), h.open && !showBoard)
	if due >= 0 && !touch && (!h.open || h.tab == due) {
		for i, k := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3} {
			if i < len(h.talents()[due].Options) && key(k) {
				h.take(i)
				break
			}
		}
	}
	show(h.doc.ByID("drop"), m.aim != nil && m.aim.p != nil && m.aim.p.far >= 14)
	showFlex(h.doc.ByID("board"), showBoard)
	if showBoard {
		if key(ebiten.KeyT) {
			h.flip(sideTalents)
		}
		if key(ebiten.KeyD) {
			h.flip(sideRecap)
		}
		h.buildBoard()
	}
	h.tooltip()
	a.hint(h.doc)
	h.doc.Update(a.w, a.h, a.in.mx, a.in.my)
}

func (h *hud) paintLevelUp(dst *ebiten.Image, r image.Rectangle) {
	x, y := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	beat := (1 + math.Sin(float64(h.m.ticks)/7)) / 2
	rad := float64(r.Dx())/2 - 6
	vector.FillCircle(dst, float32(x), float32(y), float32(rad+5*beat), color.NRGBA{255, 214, 102, uint8(70 - 40*beat)}, true)
	vector.FillCircle(dst, float32(x), float32(y), float32(rad), color.NRGBA{74, 54, 12, 240}, true)
	vector.StrokeCircle(dst, float32(x), float32(y), float32(rad), 2, goldCol, true)
	h.m.a.icons.draw(dst, "levelup", x, y-2*beat, 2, look{})
	if n := len(h.m.c.Kit.Picks); n > 1 {
		label(dst, fmt.Sprint(n), x+rad*0.75, y+rad*0.35, 1, color.NRGBA{255, 246, 220, 255})
	}
}

// paintNet shows how good the connection is as bars.
func (h *hud) paintNet(dst *ebiten.Image, r image.Rectangle) {
	n, col := 3, color.RGBA{110, 220, 140, 255}
	switch rtt := h.m.c.Rtt * 1000; {
	case h.m.c.Err != nil || rtt > 220:
		n, col = 1, painCol
	case rtt > 110:
		n, col = 2, goldCol
	}
	for i := range 3 {
		c := color.RGBA{60, 68, 80, 255}
		if i < n {
			c = col
		}
		t := float32(4 + i*4)
		vector.FillRect(dst, float32(r.Min.X+i*6), float32(r.Max.Y)-t, 4, t, c, false)
	}
}

func (h *hud) take(i int) {
	h.m.c.Pick(i)
	h.open, h.sel = false, -1
	h.sent = 0
	h.m.a.snd.play("click", 0.8)
}

// The sides of the scoreboard, in the order of their buttons.
const (
	sideScores = iota
	sideTalents
	sideRecap
)

// flip turns the scoreboard to a side, or from it back to the scores.
func (h *hud) flip(side int) {
	if h.side == side {
		side = sideScores
	}
	h.side = side
}

// buildBoard fills the scoreboard, anew only when something on it changed.
func (h *hud) buildBoard() {
	m := h.m
	c := m.c
	if x := h.doc.Hover(); h.side == sideTalents && !m.a.in.touch {
		h.peek = [2]int{-1, -1}
		if x != nil && x.Attr("data-talent") != "" {
			fmt.Sscan(x.Attr("data-talent"), &h.peek[0], &h.peek[1])
		}
	}
	k := fmt.Sprint(m.a.w, m.a.h, m.a.top, m.a.bottom, m.a.in.touch, m.a.snd.muted, m.mutes, m.over, h.board, h.side, h.peek, c.Scores, c.Recap, m.a.last.saved)
	if k == h.shown {
		return
	}
	h.shown = k
	e := h.doc.ByID("board")
	e.Clear()
	wide, w := m.a.w >= 460, 294
	if wide {
		w = 492
	}
	rows := w // how wide the talents' rows are
	if h.side == sideTalents {
		w = min(m.a.w-32, 370)
		if rows = w; m.a.w >= 640 {
			w += aboutWide + 8
		}
	}
	// The words that come and go under the talents mustn't move the rows.
	e.SetStyle("top", "50%")
	if m.film != nil {
		e.SetStyle("top", px((m.a.h-m.a.bottom-filmHigh)/2)) // clear of the bar
	}
	e.SetStyle("translate", "-50% -50%")
	if h.side == sideTalents && m.a.w < 640 {
		e.SetStyle("top", px(m.a.top+max(4, (m.a.h-m.a.top-m.a.bottom-430)/2)))
		e.SetStyle("translate", "-50% 0px")
	}
	if m.over >= 0 {
		name := "broken"
		if m.over == c.Team {
			name = "trophy"
		}
		t := ui.New("div")
		t.SetStyle("height", px(40))
		t.Paint = m.a.painted(name, 2, nil)
		e.Append(t)
	}
	sides := ui.New("div", "pair")
	for i, b := range []button{{"sword", "scores", "", "Scores"}, {"levelup", "others", "", "Everyone's talents"}, {"skull", "recap", "", "Your last death"}} {
		x := m.a.button(b.icon, b.act, "low", b.hint, (w-12)/3)
		x.SetClass("main", h.side == i)
		x.Paint = m.a.painted(b.icon, 1, nil)
		sides.Append(x)
	}
	e.Append(sides)
	switch h.side {
	case sideTalents:
		h.buildTalents(e, rows)
	case sideRecap:
		h.buildRecap(e, w)
	default:
		h.buildScores(e, wide)
	}
	if m.over >= 0 {
		h.endButtons(e, w)
	} else if h.board {
		sound := "sound"
		if m.a.snd.muted {
			sound = "mute"
		}
		row := ui.New("div", "pair")
		row.Append(m.a.button("back", "board", "main", "Back to the match", (w-12)/3), m.a.button(sound, "sound", "", "Sound", (w-12)/3),
			m.a.button("door", "leave", "", "Leave the match", (w-12)/3))
		e.Append(row)
	}
}

// buildScores is the side of the scoreboard with the numbers.
func (h *hud) buildScores(e *ui.Element, wide bool) {
	m, c := h.m, h.m.c
	cell := func(class, text string) *ui.Element {
		x := ui.New("div", class)
		x.Text = text
		return x
	}
	icon := func(class, name string, col *color.RGBA) *ui.Element {
		x := ui.New("div", class)
		x.Paint = m.a.painted(name, 1, col)
		return x
	}
	head := func(class, hint string, names ...string) *ui.Element {
		x := ui.New("div", class)
		x.SetStyle("height", px(16))
		x.Attrs = map[string]string{"data-hint": hint}
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			for i, n := range names {
				m.a.icons.draw(dst, n, float64(r.Max.X-9-20*(len(names)-1-i)), float64(r.Min.Y+r.Max.Y)/2, 1, look{})
			}
		}
		return x
	}
	hd := ui.New("div", "head")
	hd.Append(cell("i", ""), cell("n", ""), cell("i", ""), head("v", "Level", "levelup"), head("wide", "Kills, deaths, assists", "sword", "skull", "people"))
	if wide {
		hd.Append(head("wide", "Creeps", "helmet"), head("wide", "Damage", "burst"), head("wide", "Healing", "cure"))
	}
	e.Append(hd)
	for _, team := range []int{c.Team, 1 - c.Team} {
		for i, s := range c.Welcome.Seats {
			if s.Team != team || i >= len(c.Scores.Seats) {
				continue
			}
			x := c.Scores.Seats[i]
			r := ui.New("div", "row")
			if i == c.Welcome.Seat {
				r.SetClass("me", true)
			}
			em := m.emblem(&c.Welcome.Seats[i])
			n := cell("n", ui.Truncate(s.Name, 100))
			n.SetStyle("color", teamCSS(team == c.Team))
			bot := cell("i", "")
			if s.Bot || x.Gone {
				bot = icon("i", "robot", nil)
			}
			r.Append(icon("i", em.icon, em.col), n, bot, cell("v", fmt.Sprint(x.Level)), cell("wide", fmt.Sprintf("%d/%d/%d", x.Kills, x.Deaths, x.Assists)))
			if wide {
				r.Append(cell("wide", fmt.Sprint(x.Creeps)), cell("wide", fmt.Sprint(x.Damage)), cell("wide", fmt.Sprint(x.Healing)))
			}
			hush := cell("i", "")
			finger := m.a.in.touch && m.over < 0 // which needs the whole row to mute somebody
			if finger {
				r.SetStyle("padding", "6px 4px")
			}
			if m.canMute(i) {
				hint := "Mute their taunts"
				if team == c.Team {
					hint = "Mute their pings and taunts"
				}
				hush = icon("i", "sound", nil)
				if m.mutes[s.Unit] {
					hint, hush = "Muted. Hear them again", icon("i", "mute", &painCol)
				}
				on := hush
				if finger {
					on = r
				}
				on.Attrs = map[string]string{"data-act": "hush", "data-seat": fmt.Sprint(i), "data-hint": hint}
			}
			r.Append(hush)
			e.Append(r)
		}
	}
}

// tooltip says what an ability does while the mouse is on it, or while a
// finger rests on it without aiming.
func (h *hud) tooltip() {
	m := h.m
	tip := h.doc.ByID("tip")
	slot := -1
	if m.aim != nil && m.aim.p != nil && m.aim.p.far < 14 && m.aim.p.ticks > 24 {
		slot = m.aim.slot
	} else if e := h.doc.Hover(); e != nil && !m.a.in.touch && e.Attr("data-slot") != "" {
		slot = int(e.Attr("data-slot")[0] - '0')
	}
	if slot < 0 || slot == heldSlot && m.carried() == nil {
		p, x, y := m.spotAt()
		show(tip, p != nil)
		if p != nil {
			h.tell(&p.Ability, "Stand still on it, unhurt, to take it.", x, y-20)
		}
		return
	}
	a := m.abil(slot)
	tip.Clear()
	n, x := ui.New("div", "name"), ui.New("div", "text")
	if a.ID == "" {
		n.Text, x.Text = "Ultimate", fmt.Sprintf("Choose one of two at level %d.", m.c.Set.Rules.UltimateLevel)
	} else {
		n.Text, x.Text = a.Name, a.Text
		y := ui.New("div", "text")
		y.Text = fmt.Sprintf("%g s cooldown", math.Round(a.Cooldown*10)/10)
		tip.Append(n, x, y)
	}
	if a.ID == "" {
		tip.Append(n, x)
	}
	show(tip, true)
	r := h.doc.ByID(fmt.Sprintf("b%d", slot)).Rect
	if slot == heldSlot {
		h.tell(a, "Once", r.Min.X, r.Min.Y)
		return
	}
	tip.SetStyle("left", px(max(6, min(m.a.w-236, r.Min.X-90))))
	tip.SetStyle("top", px(max(40, r.Min.Y-112)))
}

// tell fills the tip about a pickup, over a point of the screen.
func (h *hud) tell(a *data.Ability, more string, x, y int) {
	tip := h.doc.ByID("tip")
	tip.Clear()
	for _, l := range [][2]string{{"name", a.Name}, {"text", a.Text}, {"text", more}} {
		e := ui.New("div", l[0])
		e.Text = l[1]
		tip.Append(e)
	}
	tip.SetStyle("left", px(max(6, min(h.m.a.w-236, x-90))))
	tip.SetStyle("top", px(max(40, y-112)))
}

// over reports whether a point is on the HUD rather than on the match.
func (h *hud) over(x, y int) bool { return h.doc.At(x, y) != nil }

// press takes a new press if it is on the HUD.
func (h *hud) press(p *pointer) bool {
	m := h.m
	e := h.doc.At(p.x, p.y)
	if e == nil {
		return false
	}
	p.use = h
	if s := e.Closest("data-slot"); s != nil && m.alive() {
		slot := int(s.Attr("data-slot")[0] - '0')
		if m.ready(slot) {
			m.aim = &aiming{slot: slot, p: p}
		} else {
			m.a.snd.play("no", 0.4)
		}
		return true
	}
	for _, what := range []string{"data-pick", "data-tab", "data-talent", "data-blow"} {
		if k := e.Closest(what); k != nil {
			p.use = k
			return true
		}
	}
	if k := e.Closest("data-act"); k != nil {
		switch k.Attr("data-act") {
		case "attack":
			m.attack = p
			m.lookFor = 0
		case "mini":
			h.drag = p
		case "ftrack":
			m.film.scrub = p
		case "ping":
			m.arm()
			p.use = k
		default:
			p.use = k
		}
	}
	return true
}

// held runs the presses the HUD has taken.
func (h *hud) held() {
	m := h.m
	if a := m.aim; a != nil && a.p != nil {
		drop := h.doc.ByID("drop")
		a.cancel = a.p.far >= 14 && image.Pt(a.p.x, a.p.y).In(drop.Rect.Inset(-12))
		if a.p.up {
			if !a.cancel && a.p.ticks < 24 || a.p.far >= 14 && !a.cancel {
				at, _ := m.aimPoint()
				m.castAt(a.slot, at)
			}
			m.aim = nil
		}
	}
	if d := h.drag; d != nil {
		if d.up {
			h.drag, m.peek = nil, nil
		} else {
			p := h.miniPlace(d.x, d.y)
			m.peek = &p
		}
	}
	for _, p := range m.a.in.pointers {
		e, ok := p.use.(*ui.Element)
		if !ok || !p.up || !image.Pt(p.x, p.y).In(e.Rect) {
			continue
		}
		if held(p) {
			continue // that was to read what it says
		}
		if k := e.Attr("data-pick"); k != "" {
			switch i := int(k[0] - '0'); {
			case h.tab == h.due() && (!m.a.in.touch || h.sel == i):
				h.take(i)
			case m.a.in.touch:
				h.sel = i
				m.a.snd.play("click", 0.6)
			}
			continue
		}
		if e.Attr("data-blow") != "" {
			continue // only there to be read
		}
		m.a.snd.play("click", 0.6)
		if k := e.Attr("data-tab"); k != "" {
			h.turnTo(int(k[0] - '0'))
			continue
		}
		if k := e.Attr("data-talent"); k != "" {
			fmt.Sscan(k, &h.peek[0], &h.peek[1])
			continue
		}
		switch e.Attr("data-act") {
		case "recall":
			m.goHome()
		case "mount":
			m.mountUp()
		case "open":
			h.openTalents()
		case "talents":
			if h.open {
				h.open = false
			} else {
				h.openTalents()
			}
		case "scores":
			h.side = sideScores
		case "others":
			h.side = sideTalents
		case "recap":
			h.side = sideRecap
		case "fplay":
			m.pause()
		case "fspeed":
			m.faster()
		case "ftie":
			m.film.tied = true
		case "save":
			m.a.saveReplay()
		case "take":
			if h.sel >= 0 {
				h.take(h.sel)
			}
		case "later":
			h.open, h.sel = false, -1
			if h.due() >= 0 {
				h.sent = -300 // don't nag for a while
			}
		case "board", "menu":
			h.board = !h.board
		case "hush":
			var i int
			if _, err := fmt.Sscan(e.Attr("data-seat"), &i); err == nil {
				m.mute(i)
			}
		case "sound":
			m.a.setMuted(!m.a.snd.muted)
		case "leave":
			m.leave()
			return
		}
	}
	if m.a.in.back {
		if m.wheel != nil || m.armed > 0 {
			m.wheel, m.armed = nil, 0
		} else if h.open {
			h.open = false
		} else {
			h.board = !h.board
		}
	}
}

// miniPlace is the place on the map under a point of the minimap.
func (h *hud) miniPlace(x, y int) nav.Vec {
	r := h.doc.ByID("mini").Rect.Inset(1)
	vw, vh := h.m.cam.size()
	v := nav.Vec{X: float64(x-r.Min.X) / float64(max(1, r.Dx())) * vw, Y: float64(y-r.Min.Y) / float64(max(1, r.Dy())) * vh}
	return h.m.cam.unturn(nav.Vec{X: max(0, min(vw, v.X)), Y: max(0, min(vh, v.Y))})
}

func (h *hud) draw(dst *ebiten.Image) {
	m := h.m
	if s := m.stick; s != nil && s.far >= 12 {
		vector.StrokeCircle(dst, float32(s.x0), float32(s.y0), 50, 2, color.NRGBA{255, 255, 255, 70}, true)
		vector.FillCircle(dst, float32(s.x), float32(s.y), 22, color.NRGBA{255, 255, 255, 60}, true)
	}
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
	ic := m.a.icons
	mid := float64(m.a.w) / 2
	out := func(left float64) float32 { return float32(1 - max(0, min(1, left))) }
	y := float64(m.a.top + 78)
	for _, s := range m.said {
		zoom := 2.0
		if len(s.signs) == 1 && s.signs[0].icon == "" {
			zoom = 1
		}
		ic.signs(dst, s.signs, mid, y, zoom, out(s.left))
		y += 20 * zoom
	}
	for i, s := range m.feed {
		ic.signs(dst, s.signs, float64(m.a.w)-36, float64(m.a.top+70+i*20), 1, out(s.left))
	}
	if l := m.c.Last(); l != nil && !l.Self.Alive && m.over < 0 {
		at, zoom := float64(m.a.h)*0.4, 3.0
		if p := h.doc.ByID("picks"); h.open { // there is something to read meanwhile
			at, zoom = float64(max(m.a.top+34, p.Rect.Min.Y-22)), 1
			if p.Rect.Min.Y > 120 {
				zoom = 2
			}
		}
		if h.doc.ByID("board").Inline["display"] == "none" {
			ic.signs(dst, []sign{{icon: "hourglass"}, {text: fmt.Sprint(int(math.Ceil(l.Self.Respawn)))}}, mid, at, zoom, 0)
		}
	}
	if t := m.wait(); t > 0 && m.over < 0 && !h.open && h.doc.ByID("board").Inline["display"] == "none" {
		ic.signs(dst, []sign{{icon: "gate", col: &goldCol}, {text: fmt.Sprint(int(math.Ceil(t)))}}, mid, float64(m.a.h)*0.3, 3, 0)
	}
	if m.over >= 0 && m.overFor < 75 {
		name := "broken"
		if m.over == m.c.Team {
			name = "trophy"
		}
		ic.draw(dst, name, mid, float64(m.a.h)*0.24, 6, look{})
	}
	if m.c.Err != nil && m.over < 0 && m.a.ticks/30%2 == 0 {
		ic.draw(dst, "plug", mid, float64(m.a.h)*0.42, 3, look{})
	}
}

var slotCols = [4]color.RGBA{{196, 84, 60, 255}, {66, 128, 176, 255}, {82, 150, 96, 255}, {150, 96, 190, 255}}

func (h *hud) paintAbility(dst *ebiten.Image, r image.Rectangle, slot int) {
	m := h.m
	a := &m.c.Abil.Abilities[slot]
	cx, cy, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-1
	col := slotCols[slot]
	l := m.c.Last()
	left := 0.0
	if l != nil {
		left = l.Self.Ready[slot]
	}
	if a.ID == "" {
		vector.FillCircle(dst, cx, cy, rad, color.NRGBA{20, 24, 32, 170}, true)
		vector.StrokeCircle(dst, cx, cy, rad, 1, color.NRGBA{90, 98, 112, 200}, true)
		m.a.icons.draw(dst, "lock", float64(cx), float64(cy)-6, 1, look{})
		label(dst, fmt.Sprint(m.c.Set.Rules.UltimateLevel), float64(cx), float64(cy)+6, 1, color.NRGBA{180, 190, 205, 255})
		return
	}
	back := shade(col, 0.75)
	off := left > 0 || m.wait() > 0
	if off {
		back = shade(col, 0.3)
	}
	vector.FillCircle(dst, cx, cy, rad, back, true)
	var l2 look
	if off {
		l2.faint = 0.6
	}
	m.a.icons.draw(dst, m.a.icons.ofAbility(a), float64(cx), float64(cy), 2, l2)
	edge := shade(col, 1.5)
	if m.aim != nil && m.aim.slot == slot {
		edge = color.RGBA{255, 255, 255, 255}
	}
	if left > 0 && a.Cooldown > 0 {
		sweep(dst, cx, cy, rad, 1-left/a.Cooldown, color.NRGBA{255, 255, 255, 40})
		t := fmt.Sprintf("%.0f", math.Ceil(left))
		label(dst, t, float64(cx), float64(cy)-12, 2, color.NRGBA{255, 255, 255, 255})
		edge = shade(col, 0.6)
	}
	vector.StrokeCircle(dst, cx, cy, rad, 2, edge, true)
	h.paintTaken(dst, slot, float64(cx), float64(cy), float64(rad))
	if !m.a.in.touch {
		label(dst, "QWER"[slot:slot+1], float64(r.Min.X)+6, float64(r.Max.Y)-13, 1, color.NRGBA{255, 246, 220, 255})
	}
}

// sweep fills the part of a circle that a cooldown has got through,
// clockwise from the top.
func sweep(dst *ebiten.Image, cx, cy, r float32, share float64, col color.NRGBA) {
	n := int(share * 40)
	if n <= 0 {
		return
	}
	a := float32(col.A) / 255
	v := []ebiten.Vertex{{DstX: cx, DstY: cy}}
	var ix []uint16
	for i := range n + 1 {
		s, c := math.Sincos(float64(i)/40*2*math.Pi - math.Pi/2)
		v = append(v, ebiten.Vertex{DstX: cx + r*float32(c), DstY: cy + r*float32(s)})
		if i > 0 {
			ix = append(ix, 0, uint16(i), uint16(i+1))
		}
	}
	for i := range v {
		v[i].SrcX, v[i].SrcY = 1, 1
		v[i].ColorR, v[i].ColorG, v[i].ColorB, v[i].ColorA = 1, 1, 1, a
	}
	dst.DrawTriangles(v, ix, white, nil)
}

// paintTaken puts the badges of what an ability has been improved by along
// its button's upper rim, newest last.
func (h *hud) paintTaken(dst *ebiten.Image, slot int, x, y, rad float64) {
	var kinds []string
	for _, id := range h.m.c.Kit.Taken {
		u := h.m.c.Upgrade(id)
		if u == nil {
			continue
		}
		mods := slices.Clone(u.Mods)
		if u.Quest != nil && h.questDone(id) {
			mods = append(mods, u.Quest.Mods...)
		}
		mods = slices.DeleteFunc(mods, func(m data.Mod) bool { return m.Slot != slot })
		for _, c := range changes(mods) {
			if !slices.Contains(kinds, c.kind) && len(kinds) < 4 {
				kinds = append(kinds, c.kind)
			}
		}
	}
	for i, k := range kinds {
		a := -math.Pi/2 + (float64(i)-float64(len(kinds)-1)/2)*0.62
		h.m.a.icons.badge(dst, k, x+rad*math.Cos(a), y+rad*math.Sin(a), 1)
	}
}

func (h *hud) questDone(id string) bool {
	return slices.ContainsFunc(h.m.c.Kit.Quests, func(q proto.Quest) bool { return q.ID == id && q.Done })
}

func (h *hud) paintAttack(dst *ebiten.Image, r image.Rectangle) {
	cx, cy, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-1
	back := color.NRGBA{120, 40, 36, 220}
	if h.m.attack != nil {
		back = color.NRGBA{190, 64, 54, 240}
	}
	vector.FillCircle(dst, cx, cy, rad, back, true)
	vector.StrokeCircle(dst, cx, cy, rad, 2, color.NRGBA{255, 150, 130, 255}, true)
	h.m.a.icons.draw(dst, "sword", float64(cx), float64(cy), 3, look{})
}

// paintMe draws the player's health and experience large.
func (h *hud) paintMe(dst *ebiten.Image, r image.Rectangle) {
	m := h.m
	u := m.unit(m.me())
	l := m.c.Last()
	if l == nil {
		return
	}
	x, y, w := float32(r.Min.X), float32(r.Min.Y), float32(r.Dx())
	vector.FillRect(dst, x-1, y-1, w+2, 18, color.RGBA{12, 12, 18, 230}, false)
	if u != nil {
		vector.FillRect(dst, x, y, w*float32(u.HP/max(u.Max, 1)), 12, shade(meCol, 0.75), false)
		label(dst, fmt.Sprintf("%.0f / %.0f", u.HP, u.Max), float64(x+w/2), float64(y), 1, color.NRGBA{255, 255, 255, 255})
	}
	vector.FillRect(dst, x, y+13, w*float32(l.Self.XP), 3, goldCol, false)
	// Quests under way, over the bar.
	at := float64(x) + 62
	if m.a.in.touch {
		at += 40 // clear of the level
	}
	for i, q := range m.c.Kit.Quests {
		if q.Done {
			continue
		}
		if q2 := m.c.Upgrade(q.ID); q2 != nil && q2.Quest != nil {
			m.a.icons.signs(dst, []sign{{icon: "quest"}, {icon: counts[q2.Quest.Count]}, {text: fmt.Sprintf("%.0f/%.0f", q.Have, q.Goal)}},
				at, float64(y)-12-18*float64(i), 1, 0.1)
		}
	}
}

func (h *hud) paintMini(dst *ebiten.Image, r image.Rectangle) {
	m := h.m
	c := m.c
	vw, vh := m.cam.size()
	iw, ih := int(vw), int(vh)
	if h.mini == nil {
		h.mini = ebiten.NewImage(iw, ih)
		pix := make([]byte, iw*ih*4)
		for y := range ih {
			for x := range iw {
				p := m.cam.unturn(nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5})
				k := chartCol(c.Grid.At(p), m.ground.path[int(p.Y)*c.Grid.W+int(p.X)], m.ground.look)
				if m.ground.night {
					k = dark(k)
				}
				o := (y*iw + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = k.R, k.G, k.B, 255
			}
		}
		h.mini.WritePixels(pix)
	}
	sx, sy := float64(r.Dx())/vw, float64(r.Dy())/vh
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(sx, sy)
	op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
	dst.DrawImage(h.mini, &op)
	dot := func(p nav.Vec, size float32, col color.Color) {
		v := m.cam.turn(p)
		vector.FillRect(dst, float32(float64(r.Min.X)+v.X*sx)-size/2, float32(float64(r.Min.Y)+v.Y*sy)-size/2, size, size, col, false)
	}
	for i, p := range c.Welcome.Map.Points {
		dot(p.At.Vec(), 7, color.RGBA{10, 10, 14, 255})
		dot(p.At.Vec(), 5, m.sideCol(m.point(i).Team))
		dot(p.At.Vec(), 1, color.RGBA{10, 10, 14, 255})
	}
	for i, p := range c.Welcome.Map.Pickups {
		if m.lies(i) != nil {
			dot(p.Vec(), 5, color.RGBA{10, 10, 14, 255})
			dot(p.Vec(), 3, goldCol)
		}
	}
	for _, s := range c.Welcome.Map.Springs {
		if s.Team == c.Team {
			dot(s.At.Vec(), 5, color.RGBA{10, 10, 14, 255})
			dot(s.At.Vec(), 3, homeCol)
		}
	}
	for pass := range 2 {
		for i := range m.units {
			u := &m.units[i]
			hero := u.Kind == uint8(sim.Hero)
			if hero != (pass == 1) {
				continue
			}
			col, size := usCol, float32(2)
			if int(u.Team) != c.Team {
				col = themCol
			}
			switch {
			case u.ID == m.me():
				col, size = color.RGBA{255, 255, 255, 255}, 5
			case hero:
				size = 5
			case u.Kind == uint8(sim.Turret):
				size = 3
			case u.Kind >= uint8(sim.Defender):
				size = 5
			case u.Kind == uint8(sim.Tower):
				size = 3
			case c.Set.Units[u.Type].Size >= bigSize:
				size = 5
				dot(u.Pos, 7, goldCol)
			default:
				col = shade(col, 0.8)
			}
			if hero {
				dot(u.Pos, size+2, color.RGBA{10, 10, 14, 255})
			}
			dot(u.Pos, size, col)
		}
	}
	for i := range m.marks {
		k := &m.marks[i]
		at, col := m.markAt(k), pings[k.kind].col
		if int(k.age*4)%2 == 0 {
			dot(at, 9, color.RGBA{10, 10, 14, 255})
			dot(at, 7, col)
		}
		v, d := m.cam.turn(at), float32(6+14*math.Mod(k.age, 1))
		vector.StrokeRect(dst, float32(float64(r.Min.X)+v.X*sx)-d/2, float32(float64(r.Min.Y)+v.Y*sy)-d/2, d, d, 1, fade(col, 1-math.Mod(k.age, 1)), false)
	}
	if m.wheel != nil && m.wheel.mini {
		dot(m.wheel.at, 7, color.RGBA{255, 246, 220, 255})
	}
	// What the screen shows.
	w, ht := float64(m.a.w)/m.cam.tile*sx, float64(m.a.h)/(m.cam.tile*squash)*sy
	x0, y0 := float64(r.Min.X)+m.cam.at.X*sx-w/2, float64(r.Min.Y)+m.cam.at.Y*sy-ht/2
	x1, y1 := min(x0+w, float64(r.Max.X)), min(y0+ht, float64(r.Max.Y))
	x0, y0 = max(x0, float64(r.Min.X)), max(y0, float64(r.Min.Y))
	vector.StrokeRect(dst, float32(x0), float32(y0), float32(x1-x0), float32(y1-y0), 1, color.NRGBA{255, 255, 255, 110}, false)
}
