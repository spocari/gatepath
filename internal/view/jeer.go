package view

import (
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// Taunts, jeers in the code: chosen on a wheel like pings, but there is no
// place to say, so the button itself opens it. See sim.Jeer.

// jeers lie on their wheel in the same order as pings do on theirs.
var jeers = [sim.JeerKinds]pingLook{
	sim.Laugh: {"laugh", "Ha ha!", "laugh", color.RGBA{255, 214, 102, 255}, 0, 0},
	sim.Bye:   {"bye", "Bye-bye!", "bye", color.RGBA{140, 220, 255, 255}, -1, 0},
	sim.Yawn:  {"yawn", "Yawn", "yawn", color.RGBA{186, 160, 255, 255}, 1, 0},
	sim.Tears: {"tears", "Boo hoo", "tears", color.RGBA{110, 170, 255, 255}, 0, 1},
	sim.Dare:  {"dare", "Come on!", "dare", color.RGBA{255, 120, 80, 255}, 0, -1},
}

// jeer is one being shown over a hero.
type jeer struct {
	kind sim.JeerKind
	age  float64
}

// openJeers starts choosing a taunt, with p or, if that is nil, the key.
func (m *matchScene) openJeers(x, y int, p *pointer) bool {
	if m.over >= 0 {
		return false
	}
	if p != nil {
		if e := m.hud.doc.At(x, y); e == nil || e.ID != "taunt" {
			return false
		}
	}
	m.wheel, m.armed = &wheel{p: p, x0: x, y0: y, x: x, y: y, jeer: true}, 0
	return true
}

// jeered shows somebody's taunt: over the hero if it is seen, and in the news
// for everybody. A player's new one takes the old one's place there, so that
// nobody can flood it.
func (m *matchScene) jeered(by *proto.Seat, k sim.JeerKind) {
	m.jeers[by.Unit] = jeer{kind: k}
	m.feed = slices.DeleteFunc(m.feed, func(s saying) bool { return s.jeer && s.by == by.Unit })
	m.news(m.emblem(by), jeers[k].sign())
	last := &m.feed[len(m.feed)-1]
	last.by, last.jeer = by.Unit, true
	loud := 0.35
	if u := m.unit(by.Unit); u != nil {
		loud = max(loud, 0.7*m.loud(u.Pos))
	}
	m.a.snd.play(jeers[k].sound, loud)
}

// canMute reports whether a seat can be muted: any but one's own, bots too.
func (m *matchScene) canMute(i int) bool { return i != m.c.Welcome.Seat }

// mute stops showing what a player says, or shows it again. It lasts as long
// as the match does, and nobody else is told.
func (m *matchScene) mute(i int) {
	if i < 0 || i >= len(m.c.Welcome.Seats) || !m.canMute(i) {
		return
	}
	id := m.c.Welcome.Seats[i].Unit
	if m.mutes[id] {
		delete(m.mutes, id)
		return
	}
	m.mutes[id] = true
	// What is still up goes at once.
	delete(m.jeers, id)
	m.feed = slices.DeleteFunc(m.feed, func(s saying) bool { return s.by == id })
	m.marks = slices.DeleteFunc(m.marks, func(k mark) bool { return k.by == id })
	m.nods = slices.DeleteFunc(m.nods, func(n nod) bool { return n.unit == id })
}

func (m *matchScene) ageJeers(dt float64) {
	for id, j := range m.jeers {
		if j.age += dt; j.age < m.c.Set.Rules.Jeers.Shown {
			m.jeers[id] = j
		} else {
			delete(m.jeers, id)
		}
	}
}

// drawJeers puts the bubbles over the heroes.
func (m *matchScene) drawJeers(dst *ebiten.Image) {
	for i := range m.units {
		u := &m.units[i]
		j, ok := m.jeers[u.ID]
		if !ok {
			continue
		}
		high := 1.75 + m.aloft(u)
		if u.Bits&proto.BitMounted != 0 {
			high += saddle
		}
		x, y := m.cam.screen(u.Pos, high)
		y -= 40 - 12*max(0, 1-j.age*8) + 2*math.Abs(math.Sin(j.age*5)) // pops up, then bobs over the name
		p := &jeers[j.kind]
		m.a.icons.once(dst, "jeer "+p.icon, 26, x, y, func(dst *ebiten.Image, x, y float64) {
			rect := func(x0, y0, w, h float64, c color.Color) {
				vector.FillRect(dst, float32(x+x0), float32(y+y0), float32(w), float32(h), c, false)
			}
			back := color.NRGBA{16, 20, 28, 240}
			rect(-18, -20, 36, 40, p.col) // with its corners off
			rect(-20, -18, 40, 36, p.col)
			for i := range 5 { // the tail
				rect(float64(i-5), float64(20+i), float64(10-2*i), 1, p.col)
			}
			rect(-18, -18, 36, 36, back)
			m.a.icons.draw(dst, p.icon, x, y, 2, look{col: &p.col})
		})
	}
}

// paintJeer draws the taunt button.
func (h *hud) paintJeer(dst *ebiten.Image, r image.Rectangle) {
	x, y, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-2
	col := jeers[sim.Dare].col
	back, edge := color.NRGBA{16, 20, 28, 210}, shade(col, 0.7)
	if w := h.m.wheel; w != nil && w.jeer {
		back, edge = color.NRGBA{96, 44, 24, 240}, color.RGBA{255, 246, 220, 255}
	}
	vector.FillCircle(dst, x, y, rad, back, true)
	vector.StrokeCircle(dst, x, y, rad, 2, edge, true)
	h.m.a.icons.draw(dst, "laugh", float64(x), float64(y), 1, look{})
	if !h.m.a.in.touch {
		label(dst, "V", float64(r.Min.X)+5, float64(r.Max.Y)-12, 1, color.NRGBA{255, 246, 220, 255})
	}
}
