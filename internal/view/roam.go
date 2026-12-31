package view

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"gatepath/internal/nav"
)

// roamSpeed is how fast the camera goes at most when steered, in tiles a
// second.
const roamSpeed = 16

// roaming is the camera away from a hero that is dead.
type roaming struct {
	on   bool
	to   *nav.Vec // a place it is on its way to or stays at, nil once steered
	pull bool     // the right button was pressed since the death and is held
	drag *pointer // has hold of the ground
	x, y int      // where that was a moment ago
}

// lookAbout steers the camera while the hero is dead. A press from before
// the death doesn't count, or the camera would run on with a hero that was
// running.
func (m *matchScene) lookAbout() {
	r, in := &m.roam, &m.a.in
	if !r.on {
		at := m.c.MeDrawn()
		*r = roaming{on: true, to: &at}
		m.stick = nil
		for _, p := range in.pointers {
			if p.use == m {
				p.use = nil
			}
		}
		return
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && !m.hud.over(in.mx, in.my) {
		r.pull = true
	}
	r.pull = r.pull && ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)
	if r.pull { // the further from the middle, the faster
		m.steer(float64(in.mx-m.a.w/2), float64(in.my-m.a.h/2), float64(min(m.a.w, m.a.h))/2)
	}
	m.roamByHand()
}

// roamByHand is the part of it that presses on the ground do.
func (m *matchScene) roamByHand() {
	r := &m.roam
	if s := m.stick; s != nil && s.far >= 12 {
		dx, dy := float64(s.x-s.x0), float64(s.y-s.y0)
		m.steer(dx, dy, 56)
		if l := math.Hypot(dx, dy); l > 56 { // as when walking
			s.x0, s.y0 = s.x-int(dx/l*56), s.y-int(dy/l*56)
		}
	}
	if d := r.drag; d != nil {
		if d.x != r.x || d.y != r.y {
			m.cam.pan(float64(r.x-d.x), float64(r.y-d.y))
			r.to = nil
		}
		r.x, r.y = d.x, d.y
		if d.up {
			r.drag = nil
		}
		return
	}
	for _, p := range m.a.in.pointers {
		if p.use == m && p != m.stick && !p.up {
			r.drag, r.x, r.y = p, p.x, p.y
			return
		}
	}
}

// steer moves the camera one update's worth towards dx, dy, at full speed
// from a length of full on.
func (m *matchScene) steer(dx, dy, full float64) {
	l := math.Hypot(dx, dy)
	if l <= 8 {
		return
	}
	k := min(1, l/full) * roamSpeed * m.cam.tile / 60 / l
	m.cam.pan(dx*k, dy*k)
	m.roam.to = nil
}
