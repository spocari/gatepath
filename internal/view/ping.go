package view

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// Pings. Where the press starts is the place meant, on the map or on the
// minimap; which way it slides before it ends is what is said about it.

type pingLook struct {
	icon, word, sound string
	col               color.RGBA
	dx, dy            int // which way to slide for it
}

func (p pingLook) sign() sign { return sign{icon: p.icon, col: &p.col} }

var pings = [sim.CallKinds]pingLook{
	sim.Look:    {"ping", "Look here", "ping", color.RGBA{255, 214, 102, 255}, 0, 0},
	sim.Help:    {"help", "Help", "alarm", color.RGBA{255, 110, 130, 255}, -1, 0},
	sim.Defend:  {"shield", "Defend", "ping", color.RGBA{120, 196, 255, 255}, 1, 0},
	sim.Attack:  {"sword", "Attack", "ping", color.RGBA{255, 84, 70, 255}, 0, -1},
	sim.Retreat: {"retreat", "Retreat", "alarm", color.RGBA{200, 140, 255, 255}, 0, 1},
}

const (
	slideFar = 20  // pixels before a slide says anything
	slideOff = 130 // and after which it says never mind
)

// wheel is a ping being chosen.
type wheel struct {
	p      *pointer // nil for the key and the middle button
	x0, y0 int
	x, y   int
	at     nav.Vec
	on     uint16
	mini   bool // it began on the minimap
	jeer   bool // it is for a taunt: what kind gives is a sim.JeerKind, in the same order
}

// kind is what the slide says so far; off is that it went too far.
func (w *wheel) kind() (k sim.CallKind, off bool) {
	dx, dy := float64(w.x-w.x0), float64(w.y-w.y0)
	switch d := math.Hypot(dx, dy); {
	case d < slideFar:
		return sim.Look, false
	case d > slideOff:
		return sim.Look, true
	case math.Abs(dx) > math.Abs(dy) && dx < 0:
		return sim.Help, false
	case math.Abs(dx) > math.Abs(dy):
		return sim.Defend, false
	case dy < 0:
		return sim.Attack, false
	}
	return sim.Retreat, false
}

// mark is a ping on the map, nod somebody's answer to one.
type mark struct {
	kind sim.CallKind
	at   nav.Vec
	on   uint16
	by   uint16
	age  float64
}

type nod struct {
	unit uint16
	kind sim.CallKind
	age  float64
}

// arm is the ping button: the next press says where.
func (m *matchScene) arm() {
	if m.armed > 0 || m.over >= 0 {
		m.armed = 0
	} else {
		m.armed = 60 * 5
	}
}

// openWheel starts a ping at a point of the screen, unless it is on
// something else than the match or the minimap.
func (m *matchScene) openWheel(x, y int, p *pointer) bool {
	if m.over >= 0 {
		return false
	}
	w := &wheel{p: p, x0: x, y0: y, x: x, y: y}
	if e := m.hud.doc.At(x, y); e != nil {
		if e.ID != "mini" {
			return false
		}
		w.at, w.mini = m.hud.miniPlace(x, y), true
	} else {
		w.at = m.cam.place(x, y)
		if u := m.under(x, y, 1.3, func(u *proto.Unit) bool { return u.Kind != uint8(sim.Creep) && u.ID != m.me() }); u != nil {
			w.at, w.on = u.Pos, u.ID
		}
	}
	m.wheel, m.armed = w, 0
	return true
}

// turnWheel follows the slide and sends the ping when it ends.
func (m *matchScene) turnWheel() {
	in := &m.a.in
	m.armed = max(0, m.armed-1)
	if m.wheel == nil && !in.touch && (key(ebiten.KeyG) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle)) {
		m.openWheel(in.mx, in.my, nil)
	}
	if m.wheel == nil && !in.touch && key(ebiten.KeyV) {
		m.openJeers(in.mx, in.my, nil)
	}
	w := m.wheel
	if w == nil {
		return
	}
	var up bool
	if w.p != nil {
		w.x, w.y, up = w.p.x, w.p.y, w.p.up
	} else if w.x, w.y = in.mx, in.my; w.jeer {
		up = !ebiten.IsKeyPressed(ebiten.KeyV)
	} else {
		up = !ebiten.IsKeyPressed(ebiten.KeyG) && !ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)
	}
	if m.over >= 0 || in.touch && w.p == nil {
		m.wheel = nil
		return
	}
	if up {
		if k, off := w.kind(); w.jeer && !off {
			m.c.Jeer(uint8(k))
		} else if !off {
			m.c.Call(uint8(k), w.at, w.on)
		}
		m.wheel = nil
	}
}

// pinged shows a team mate's ping, or one's own once the server has it.
func (m *matchScene) pinged(by *proto.Seat, k sim.CallKind, at nav.Vec, on uint16) {
	if len(m.marks) > 11 {
		m.marks = m.marks[1:]
	}
	m.marks = append(m.marks, mark{kind: k, at: at, on: on, by: by.Unit})
	m.news(m.emblem(by), pings[k].sign())
	m.feed[len(m.feed)-1].by = by.Unit
	m.a.snd.play(pings[k].sound, 0.7)
}

func (m *matchScene) agePings(dt float64) {
	marks := m.marks[:0]
	for _, k := range m.marks {
		if k.age += dt; k.age < m.c.Set.Rules.Pings.Shown {
			marks = append(marks, k)
		}
	}
	m.marks = marks
	nods := m.nods[:0]
	for _, n := range m.nods {
		if n.age += dt; n.age < 1.8 {
			nods = append(nods, n)
		}
	}
	m.nods = nods
}

// markAt is where a ping is now: it goes with the unit it was put on for as
// long as that is seen.
func (m *matchScene) markAt(k *mark) nav.Vec {
	if u := m.unit(k.on); k.on != 0 && u != nil {
		k.at = u.Pos
	}
	return k.at
}

func (m *matchScene) drawPingsFlat(dst *ebiten.Image) {
	for i := range m.marks {
		k := &m.marks[i]
		at, col := m.markAt(k), pings[k.kind].col
		out := min(1, m.c.Set.Rules.Pings.Shown-k.age)
		t := math.Mod(k.age, 1.2) / 1.2
		m.cam.circle(dst, ring, at, 0.4+1.8*t, fade(col, out*(1-t)))
		m.cam.circle(dst, ring, at, 0.8, fade(col, 0.8*out))
	}
}

// pingDisc draws a kind's icon on a dark disc with an edge of its colour.
func (ic *icons) pingDisc(dst *ebiten.Image, p *pingLook, x, y float64) {
	ic.once(dst, "ping "+p.word, 17, x, y, func(dst *ebiten.Image, x, y float64) {
		vector.FillCircle(dst, float32(x), float32(y), 14, color.NRGBA{16, 20, 28, 235}, true)
		vector.StrokeCircle(dst, float32(x), float32(y), 14, 2, p.col, true)
		ic.draw(dst, p.icon, x, y, 1, look{col: &p.col})
	})
}

// drawPings puts the signs over their places, or at the edge of the screen
// with an arrow for those out of view.
func (m *matchScene) drawPings(dst *ebiten.Image) {
	a := m.a
	in := image.Rect(24, a.top+60, a.w-24, a.h-a.bottom-100)
	if a.in.touch {
		in.Max.Y -= 100
	}
	for i := range m.marks {
		k := &m.marks[i]
		if left := m.c.Set.Rules.Pings.Shown - k.age; left < 1 && int(left*8)%2 == 0 {
			continue // blinks before it goes
		}
		x, y := m.cam.screen(m.markAt(k), 1.5)
		y -= 5 * math.Abs(math.Sin(k.age*4))
		cx, cy := max(float64(in.Min.X), min(float64(in.Max.X), x)), max(float64(in.Min.Y), min(float64(in.Max.Y), y))
		if d := math.Hypot(x-cx, y-cy); d > 24 {
			dx, dy := (x-cx)/d, (y-cy)/d
			for j := range 4 {
				t, w := 17+float64(j)*2, float64(6-j*2)
				vector.StrokeLine(dst, float32(cx+dx*t-dy*w), float32(cy+dy*t+dx*w), float32(cx+dx*t+dy*w), float32(cy+dy*t-dx*w), 2, pings[k.kind].col, false)
			}
		}
		a.icons.pingDisc(dst, &pings[k.kind], cx, cy)
	}
	for _, n := range m.nods {
		if u := m.unit(n.unit); u != nil {
			x, y := m.cam.screen(u.Pos, 2.3+0.4*min(1, n.age*4))
			a.icons.signs(dst, []sign{{icon: "check"}, pings[n.kind].sign()}, x, y, 1, float32(max(0, n.age-1.3)*2))
		}
	}
}

func (m *matchScene) drawWheel(dst *ebiten.Image) {
	ic := m.a.icons
	if m.armed > 0 {
		ic.signs(dst, []sign{pings[sim.Look].sign(), {icon: "target"}}, float64(m.a.w)/2, float64(m.a.h)*0.3, 2, float32(0.25+0.25*math.Sin(float64(m.ticks)/5)))
	}
	w := m.wheel
	if w == nil {
		return
	}
	r := 46
	if m.a.in.touch {
		r = 62 // to look out from under the finger
	}
	x := float64(max(r+20, min(m.a.w-r-20, w.x0)))
	y := float64(max(m.a.top+r+40, min(m.a.h-m.a.bottom-r-20, w.y0)))
	if w.mini { // beside it, so as not to hide the place
		x = max(x, float64(m.hud.doc.ByID("mini").Rect.Max.X+r+24))
	}
	now, off := w.kind()
	looks := pings[:]
	if w.jeer {
		looks = jeers[:]
	}
	vector.FillCircle(dst, float32(x), float32(y), float32(r+18), color.NRGBA{10, 13, 18, 150}, true)
	for k := range looks {
		p := &looks[k]
		px, py := x+float64(p.dx*r), y+float64(p.dy*r)
		if k == int(now) && !off {
			vector.FillCircle(dst, float32(px), float32(py), 19, fade(p.col, 0.45), true)
			vector.StrokeCircle(dst, float32(px), float32(py), 19, 2, color.RGBA{255, 246, 220, 255}, true)
		}
		ic.pingDisc(dst, p, px, py)
	}
	if off {
		ic.draw(dst, "cross", x, y, 2, look{col: &painCol})
		return
	}
	word := looks[now].word
	half := float64(ui.TextWidth(word))/2 + 4
	label(dst, word, max(half, min(float64(m.a.w)-half, x)), y-float64(r)-36, 1, fade(looks[now].col, 1))
}

// paintRecall is the button for going back to spawn, filling up on the way.
func (h *hud) paintRecall(dst *ebiten.Image, r image.Rectangle) {
	m := h.m
	x, y, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-2
	vector.FillCircle(dst, x, y, rad, color.NRGBA{16, 20, 28, 210}, true)
	vector.StrokeCircle(dst, x, y, rad, 2, shade(homeCol, 0.6), true)
	if t := m.returning(); t > 0 {
		arc(dst, float64(x), float64(y), float64(rad), -math.Pi/2, -math.Pi/2+2*math.Pi*t, 3, homeCol)
	}
	m.a.icons.draw(dst, "recall", float64(x), float64(y), 1, look{})
	if !m.a.in.touch {
		label(dst, "B", float64(r.Min.X)+5, float64(r.Max.Y)-12, 1, color.NRGBA{255, 246, 220, 255})
	}
}

// paintMount is the button for mounting up. It fills up on the way, stays lit
// while mounted, and is dark with the seconds to go after combat.
func (h *hud) paintMount(dst *ebiten.Image, r image.Rectangle) {
	m := h.m
	x, y, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-2
	t, wait := m.mounting(), m.fray()
	back, edge, k := color.NRGBA{16, 20, 28, 210}, shade(mountCol, 0.6), look{}
	switch {
	case t == 1:
		back, edge = color.NRGBA{84, 62, 22, 240}, mountCol
	case wait > 0:
		edge, k.faint = shade(mountCol, 0.35), 0.65
	}
	vector.FillCircle(dst, x, y, rad, back, true)
	vector.StrokeCircle(dst, x, y, rad, 2, edge, true)
	if t > 0 && t < 1 {
		arc(dst, float64(x), float64(y), float64(rad), -math.Pi/2, -math.Pi/2+2*math.Pi*t, 3, mountCol)
	}
	m.a.icons.draw(dst, "mount", float64(x), float64(y), 1, k)
	if wait > 0 && t == 0 {
		label(dst, fmt.Sprint(int(math.Ceil(wait*m.c.Set.Rules.Mount.Calm))), float64(x), float64(y)-6, 1, color.NRGBA{255, 246, 220, 255})
	}
	if !m.a.in.touch {
		label(dst, "Z", float64(r.Min.X)+5, float64(r.Max.Y)-12, 1, color.NRGBA{255, 246, 220, 255})
	}
}

// paintPing draws the ping button.
func (h *hud) paintPing(dst *ebiten.Image, r image.Rectangle) {
	x, y, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-2
	back, edge := color.NRGBA{16, 20, 28, 210}, shade(pings[sim.Look].col, 0.7)
	if h.m.armed > 0 {
		back, edge = color.NRGBA{96, 74, 20, 240}, color.RGBA{255, 246, 220, 255}
	}
	vector.FillCircle(dst, x, y, rad, back, true)
	vector.StrokeCircle(dst, x, y, rad, 2, edge, true)
	h.m.a.icons.draw(dst, "ping", float64(x), float64(y), 1, look{})
	if !h.m.a.in.touch {
		label(dst, "G", float64(r.Min.X)+5, float64(r.Max.Y)-12, 1, color.NRGBA{255, 246, 220, 255})
	}
}
