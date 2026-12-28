package view

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// hud is what lies over the match: ability buttons, minimap, scores, the
// choices a level brings. The boxes are a spocari/ui document; the round
// things are painted into its elements.
type hud struct {
	m     *matchScene
	doc   *ui.Document
	open  bool // the choices are showing
	board bool // the scoreboard is showing
	picks int  // choices taken when the list was last built
	list  string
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
<div id="mini" data-act="mini"></div>
<div id="net"></div>
<div id="menu" class="small" data-act="menu">II</div>
<div id="levelup" data-act="open">LEVEL UP</div>
<div id="picks"></div>
<div id="attack" data-act="attack"></div>
<div id="b0" class="ab" data-slot="0"></div>
<div id="b1" class="ab" data-slot="1"></div>
<div id="b2" class="ab" data-slot="2"></div>
<div id="b3" class="ab" data-slot="3"></div>
<div id="tip"></div>
<div id="me"></div>
<div id="drop">Cancel</div>
<div id="board"></div>`

const hudCSS = `
#top { position: absolute; left: 50%; top: 6px; translate: -50% 0px; width: 172px; display: flex; gap: 4px; }
.side { width: 44px; text-align: center; padding: 3px 0px; background: #10141ccc; }
#us { color: #4aa3ff; }
#them { color: #ff8a3c; }
#clock { width: 76px; text-align: center; padding: 3px 0px; background: #10141ccc; color: #f0ecdc; }
#mini { position: absolute; left: 6px; top: 6px; background: #0c0f14; border: 1px solid #39424f; }
#net { position: absolute; right: 52px; top: 10px; width: 60px; text-align: right; color: #8b95a3; pointer-events: none; }
.small { position: absolute; right: 6px; top: 6px; width: 44px; height: 30px; text-align: center; padding: 8px 0px; background: #10141ccc; border: 1px solid #39424f; color: #c8d0da; }
#levelup { position: absolute; left: 50%; translate: -50% 0px; width: 120px; height: 44px; padding: 15px 0px; text-align: center; background: #7a5a10; border: 2px solid #ffd666; color: #fff6d8; }
#picks { position: absolute; left: 50%; top: 50%; translate: -50% -50%; background: #10141cee; border: 1px solid #ffd666; padding: 8px; display: flex; flex-direction: column; gap: 6px; }
.title { color: #ffd666; text-align: center; padding: 0px 0px 2px 0px; }
.pick { background: #232c3a; border: 1px solid #46536a; padding: 7px 8px; }
.pick:hover { background: #31405a; border: 1px solid #ffd666; }
.name { color: #f6efd9; pointer-events: none; }
.text { color: #b7c1cf; pointer-events: none; }
.later { text-align: center; color: #8b95a3; padding: 8px; }
.ab, #attack { position: absolute; }
#tip { position: absolute; background: #10141cee; border: 1px solid #46536a; padding: 6px; width: 230px; pointer-events: none; }
#me { position: absolute; pointer-events: none; }
#drop { position: absolute; left: 50%; translate: -50% 0px; width: 110px; height: 44px; padding: 15px 0px; text-align: center; background: #5a1c1ccc; border: 1px solid #ff5c54; color: #ffd8d4; }
#board { position: absolute; left: 50%; top: 50%; translate: -50% -50%; background: #10141cf4; border: 1px solid #46536a; padding: 10px; display: flex; flex-direction: column; gap: 5px; }
.row { display: flex; gap: 4px; padding: 3px 4px; background: #1a212c; }
.row.me { background: #23402c; }
.head { color: #8b95a3; display: flex; gap: 4px; padding: 0px 4px; }
.n { width: 116px; }
.v { width: 40px; text-align: right; }
.wide { width: 62px; text-align: right; }
.button { background: #2b4a7a; border: 1px solid #4aa3ff; padding: 15px 10px; text-align: center; color: #eaf2ff; }
.button:hover { background: #38609c; }
.quiet { background: #232c3a; border: 1px solid #46536a; }`

func newHUD(m *matchScene) *hud {
	doc, err := ui.NewDocument(hudMarkup, hudCSS)
	if err != nil {
		panic(err) // our own markup
	}
	h := &hud{m: m, doc: doc, picks: -1}
	for i := range 4 {
		doc.ByID(fmt.Sprintf("b%d", i)).Paint = func(dst *ebiten.Image, r image.Rectangle) { h.paintAbility(dst, r, i) }
	}
	doc.ByID("attack").Paint = h.paintAttack
	doc.ByID("mini").Paint = h.paintMini
	doc.ByID("me").Paint = h.paintMe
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
	h.sent++
	touch := a.in.touch
	if touch {
		place(h.doc.ByID("attack"), w-52, ht-54, 76)
		at := [4][2]int{{130, 38}, {118, 104}, {52, 138}, {198, 38}}
		for i, p := range at {
			place(h.doc.ByID(fmt.Sprintf("b%d", i)), w-p[0], ht-p[1], 58)
		}
		show(h.doc.ByID("attack"), true)
	} else {
		show(h.doc.ByID("attack"), false)
		for i := range 4 {
			place(h.doc.ByID(fmt.Sprintf("b%d", i)), w/2-78+i*52, ht-32, 48)
		}
	}
	me := h.doc.ByID("me")
	mw := min(w-20, 230)
	x, y := w/2-mw/2, ht-76
	if touch {
		mw = min(150, w-230)
		x, y = 10, ht-22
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
	h.doc.ByID("menu").SetStyle("top", px(6+a.top))
	h.doc.ByID("net").SetStyle("top", px(40+a.top))
	h.doc.ByID("net").SetStyle("right", "6px")
	if a.w < 420 {
		// Beside the minimap, clear of the menu button.
		h.doc.ByID("top").SetStyle("translate", "-46% 0px")
	}
	h.doc.ByID("levelup").SetStyle("top", px(ht*62/100))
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
	net := fmt.Sprintf("%.0f ms", c.Rtt*1000)
	h.doc.ByID("net").Text = net

	choices := c.Choices()
	if len(c.Kit.Taken) != h.picks {
		h.picks = len(c.Kit.Taken)
		h.sent = 1000
	}
	if len(choices) == 0 || m.over >= 0 {
		h.open = false
	}
	waiting := len(choices) > 0 && h.sent > 45 && m.over < 0
	show(h.doc.ByID("levelup"), waiting && !h.open && !h.board && m.aim == nil && (m.ticks/12%4 != 3))
	h.buildPicks(choices)
	showFlex(h.doc.ByID("picks"), h.open && waiting)
	if waiting && !touch {
		for i, k := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3} {
			if i < len(choices) && key(k) {
				h.take(i)
			}
		}
	}
	show(h.doc.ByID("drop"), m.aim != nil && m.aim.p != nil && m.aim.p.far >= 14)
	h.board = h.board && m.over < 0
	showBoard := h.board || m.over >= 0 && m.overFor > 45 || !touch && ebiten.IsKeyPressed(ebiten.KeyTab)
	showFlex(h.doc.ByID("board"), showBoard)
	if showBoard {
		h.buildBoard()
	}
	h.tooltip()
	h.doc.Update(a.w, a.h, a.in.mx, a.in.my)
}

func (h *hud) buildPicks(cs []data.Upgrade) {
	k := ""
	for _, c := range cs {
		k += c.ID + ","
	}
	if k == h.list {
		return
	}
	h.list = k
	e := h.doc.ByID("picks")
	e.Clear()
	e.SetStyle("width", px(min(h.m.a.w-24, 300)))
	t := ui.New("div", "title")
	t.Text = "Choose one"
	if len(h.m.c.Kit.Picks) > 0 {
		switch h.m.c.Kit.Picks[0].Kind {
		case int(sim.PickUltimate):
			t.Text = "Choose your ultimate"
		case int(sim.PickFinal):
			t.Text = "Last choice"
		default:
			t.Text = "Improve an ability"
		}
	}
	e.Append(t)
	for i, c := range cs {
		b := ui.New("div", "pick")
		b.Attrs = map[string]string{"data-pick": fmt.Sprint(i)}
		n, x := ui.New("div", "name"), ui.New("div", "text")
		n.Text, x.Text = c.Name, c.Text
		if !h.m.a.in.touch {
			n.Text = fmt.Sprintf("%d  %s", i+1, c.Name)
		}
		b.Append(n, x)
		if c.Quest != nil {
			q := ui.New("div", "text")
			q.SetStyle("color", "#ffd666")
			q.Text = "Reward: " + c.Quest.Text
			b.Append(q)
		}
		e.Append(b)
	}
	l := ui.New("div", "later")
	l.Attrs = map[string]string{"data-act": "later"}
	l.Text = "Later"
	e.Append(l)
}

func (h *hud) take(i int) {
	h.m.c.Pick(i)
	h.open = false
	h.sent = 0
	h.m.a.snd.play("click", 0.8)
}

func (h *hud) buildBoard() {
	m := h.m
	c := m.c
	e := h.doc.ByID("board")
	e.Clear()
	cell := func(class, text string) *ui.Element {
		x := ui.New("div", class)
		x.Text = text
		return x
	}
	wide := m.a.w >= 460
	if m.over >= 0 {
		t := cell("title", "Defeat")
		if m.over == c.Team {
			t.Text = "Victory"
		}
		e.Append(t)
	}
	hd := ui.New("div", "head")
	hd.Append(cell("n", "Player"), cell("v", "Lvl"), cell("wide", "K/D/A"))
	if wide {
		hd.Append(cell("wide", "Creeps"), cell("wide", "Damage"), cell("wide", "Healing"))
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
			name := s.Name
			if s.Bot || x.Gone {
				name += " (bot)"
			}
			n := cell("n", ui.Truncate(name, 112))
			if team == c.Team {
				n.SetStyle("color", "#8cc4ff")
			} else {
				n.SetStyle("color", "#ffb27d")
			}
			r.Append(n, cell("v", fmt.Sprint(x.Level)), cell("wide", fmt.Sprintf("%d/%d/%d", x.Kills, x.Deaths, x.Assists)))
			if wide {
				r.Append(cell("wide", fmt.Sprint(x.Creeps)), cell("wide", fmt.Sprint(x.Damage)), cell("wide", fmt.Sprint(x.Healing)))
			}
			e.Append(r)
		}
	}
	act := func(text, what, class string) {
		b := cell("button", text)
		b.SetClass(class, class != "")
		b.Attrs = map[string]string{"data-act": what}
		e.Append(b)
	}
	if m.over >= 0 {
		act("Continue", "leave", "")
	} else if h.board {
		sound := "Sound: on"
		if m.a.snd.muted {
			sound = "Sound: off"
		}
		act("Back to the match", "board", "")
		act(sound, "sound", "quiet")
		act("Leave the match", "leave", "quiet")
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
	if slot < 0 {
		show(tip, false)
		return
	}
	a := &m.c.Abil.Abilities[slot]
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
	tip.SetStyle("left", px(max(6, min(m.a.w-236, r.Min.X-90))))
	tip.SetStyle("top", px(max(40, r.Min.Y-112)))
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
	if k := e.Closest("data-pick"); k != nil {
		p.use = k
		return true
	}
	if k := e.Closest("data-act"); k != nil {
		switch k.Attr("data-act") {
		case "attack":
			m.attack = p
			m.lookFor = 0
		case "mini":
			h.drag = p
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
		r := h.doc.ByID("mini").Rect.Inset(1)
		if d.up {
			h.drag, m.peek = nil, nil
		} else if r.Dx() > 0 && r.Dy() > 0 {
			vw, vh := m.cam.size()
			v := nav.Vec{X: float64(d.x-r.Min.X) / float64(r.Dx()) * vw, Y: float64(d.y-r.Min.Y) / float64(r.Dy()) * vh}
			p := m.cam.unturn(nav.Vec{X: max(0, min(vw, v.X)), Y: max(0, min(vh, v.Y))})
			m.peek = &p
		}
	}
	for _, p := range m.a.in.pointers {
		e, ok := p.use.(*ui.Element)
		if !ok || !p.up || !image.Pt(p.x, p.y).In(e.Rect) {
			continue
		}
		if k := e.Attr("data-pick"); k != "" {
			h.take(int(k[0] - '0'))
			continue
		}
		m.a.snd.play("click", 0.6)
		switch e.Attr("data-act") {
		case "open":
			h.open = true
		case "later":
			h.open = false
			h.sent = -300 // don't nag for a while
		case "board", "menu":
			h.board = !h.board
		case "sound":
			m.a.setMuted(!m.a.snd.muted)
		case "leave":
			m.leave()
			return
		}
	}
	if key(ebiten.KeyEscape) {
		h.board = !h.board
	}
}

func (h *hud) draw(dst *ebiten.Image) {
	m := h.m
	if s := m.stick; s != nil && s.far >= 12 {
		vector.StrokeCircle(dst, float32(s.x0), float32(s.y0), 50, 2, color.NRGBA{255, 255, 255, 70}, true)
		vector.FillCircle(dst, float32(s.x), float32(s.y), 22, color.NRGBA{255, 255, 255, 60}, true)
	}
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
	y := float64(m.a.top + 44)
	for _, s := range m.said {
		label(dst, s.text, float64(m.a.w)/2, y+20, 1, fade(s.col, s.left))
		y += 16
	}
	for i, s := range m.feed {
		w := float64(ui.TextWidth(s.text))
		label(dst, s.text, float64(m.a.w)-w/2-8, float64(m.a.top+56+i*15), 1, fade(s.col, s.left))
	}
	if l := m.c.Last(); l != nil && !l.Self.Alive && m.over < 0 {
		label(dst, fmt.Sprintf("Back in %d", int(math.Ceil(l.Self.Respawn))), float64(m.a.w)/2, float64(m.a.h)*0.4, 2, color.NRGBA{255, 220, 210, 255})
	}
	if m.over >= 0 && m.overFor < 75 {
		t, col := "DEFEAT", themCol
		if m.over == m.c.Team {
			t, col = "VICTORY", goldCol
		}
		label(dst, t, float64(m.a.w)/2, float64(m.a.h)*0.16, 4, fade(col, 1))
	}
	if m.c.Err != nil && m.over < 0 {
		label(dst, "Connection lost. Reconnecting...", float64(m.a.w)/2, float64(m.a.h)*0.45, 1, color.NRGBA{255, 200, 190, 255})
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
		label(dst, fmt.Sprintf("Lv %d", m.c.Set.Rules.UltimateLevel), float64(cx), float64(cy)-6, 1, color.NRGBA{140, 150, 165, 255})
		return
	}
	back := shade(col, 0.75)
	if left > 0 {
		back = shade(col, 0.3)
	}
	vector.FillCircle(dst, cx, cy, rad, back, true)
	icon(dst, a, cx, cy, rad*0.55, left > 0)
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

// icon draws what an ability does from its shape and effects, so new ones
// need no artwork.
func icon(dst *ebiten.Image, a *data.Ability, x, y, r float32, dim bool) {
	c := color.NRGBA{255, 248, 230, 255}
	if dim {
		c.A = 90
	}
	line := func(x0, y0, x1, y1, w float32) { vector.StrokeLine(dst, x+x0*r, y+y0*r, x+x1*r, y+y1*r, w, c, true) }
	switch a.Shape {
	case "bolt":
		line(-0.9, 0.9, 0.7, -0.7, 3)
		line(0.8, -0.8, 0.1, -0.7, 3)
		line(0.8, -0.8, 0.7, -0.1, 3)
		if len(a.Friend) > 0 {
			line(-0.9, -0.5, -0.1, -0.5, 3)
			line(-0.5, -0.9, -0.5, -0.1, 3)
		}
	case "dash":
		for _, k := range []float32{-0.7, 0, 0.7} {
			line(k-0.3, -0.6, k+0.3, 0, 3)
			line(k+0.3, 0, k-0.3, 0.6, 3)
		}
	case "area":
		vector.StrokeCircle(dst, x, y, r*0.9, 2.5, c, true)
		vector.FillCircle(dst, x, y, r*0.35, c, true)
		if len(a.Friend) > 0 {
			line(-0.6, 0, 0.6, 0, 3)
			line(0, -0.6, 0, 0.6, 3)
		}
	case "around":
		if a.Radius > 0 {
			line(-0.8, -0.6, 0, -0.9, 3)
			line(0, -0.9, 0.8, -0.6, 3)
			line(-0.8, -0.6, -0.6, 0.4, 3)
			line(0.8, -0.6, 0.6, 0.4, 3)
			line(-0.6, 0.4, 0, 1, 3)
			line(0.6, 0.4, 0, 1, 3)
			return
		}
		line(0.2, -1, -0.5, 0.1, 3)
		line(-0.5, 0.1, 0.5, -0.1, 3)
		line(0.5, -0.1, -0.2, 1, 3)
	case "unit":
		vector.StrokeCircle(dst, x-r*0.4, y, r*0.45, 2.5, c, true)
		vector.StrokeCircle(dst, x+r*0.4, y, r*0.45, 2.5, c, true)
	}
}

func (h *hud) paintAttack(dst *ebiten.Image, r image.Rectangle) {
	cx, cy, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-1
	back := color.NRGBA{120, 40, 36, 220}
	if h.m.attack != nil {
		back = color.NRGBA{190, 64, 54, 240}
	}
	vector.FillCircle(dst, cx, cy, rad, back, true)
	vector.StrokeCircle(dst, cx, cy, rad, 2, color.NRGBA{255, 150, 130, 255}, true)
	c := color.NRGBA{255, 244, 230, 255}
	k := rad * 0.5
	vector.StrokeLine(dst, cx-k, cy+k, cx+k, cy-k, 4, c, true)
	vector.StrokeLine(dst, cx-k*0.9, cy+k*0.2, cx-k*0.2, cy+k*0.9, 4, c, true)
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
	label(dst, fmt.Sprint(l.Self.Level), float64(x+w)+8, float64(y)+2, 1, color.NRGBA{255, 230, 160, 255})
	// Quests under way, over the bar.
	for i, q := range m.c.Kit.Quests {
		if q.Done {
			continue
		}
		if q2 := m.c.Upgrade(q.ID); q2 != nil {
			t := fmt.Sprintf("%s %.0f/%.0f", q2.Name, q.Have, q.Goal)
			tw := float64(ui.TextWidth(t))
			label(dst, t, max(float64(x)+tw/2, float64(x+w/2)), float64(y)-15*float64(i+1), 1, color.NRGBA{255, 214, 102, 230})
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
				k := color.RGBA{62, 80, 56, 255}
				if c.Grid.At(p) == nav.Wall {
					k = color.RGBA{26, 28, 34, 255}
				} else if m.ground.path[int(p.Y)*c.Grid.W+int(p.X)] {
					k = color.RGBA{110, 98, 76, 255}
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
			case u.Kind >= uint8(sim.Defender):
				size = 5
			case u.Kind == uint8(sim.Tower):
				size = 3
			default:
				col = shade(col, 0.8)
			}
			if hero {
				dot(u.Pos, size+2, color.RGBA{10, 10, 14, 255})
			}
			dot(u.Pos, size, col)
		}
	}
	// What the screen shows.
	w, ht := float64(m.a.w)/m.cam.tile*sx, float64(m.a.h)/(m.cam.tile*squash)*sy
	x0, y0 := float64(r.Min.X)+m.cam.at.X*sx-w/2, float64(r.Min.Y)+m.cam.at.Y*sy-ht/2
	x1, y1 := min(x0+w, float64(r.Max.X)), min(y0+ht, float64(r.Max.Y))
	x0, y0 = max(x0, float64(r.Min.X)), max(y0, float64(r.Min.Y))
	vector.StrokeRect(dst, float32(x0), float32(y0), float32(x1-x0), float32(y1-y0), 1, color.NRGBA{255, 255, 255, 110}, false)
}
