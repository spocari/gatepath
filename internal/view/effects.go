package view

import (
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/nav"
)

// effects are the short-lived things that only show what happened: numbers,
// rings, sparks. They are the client's own business; nothing depends on
// them.
type effects struct {
	notes  []note
	rings  []pulse
	sparks []spark
}

type note struct {
	at   nav.Vec
	up   float64
	text string
	col  color.RGBA
	age  float64
	big  bool
}

type pulse struct {
	at        nav.Vec
	r         float64
	col       color.RGBA
	age, span float64
	fill      bool
}

type spark struct {
	at, v     nav.Vec
	up, rise  float64
	col       color.RGBA
	age, span float64
	size      float64
}

func (e *effects) number(at nav.Vec, text string, col color.RGBA, big bool) {
	if len(e.notes) > 60 {
		e.notes = e.notes[1:]
	}
	at.X += rand.Float64()*0.6 - 0.3
	e.notes = append(e.notes, note{at: at, up: 1.3, text: text, col: col, big: big})
}

func (e *effects) ring(at nav.Vec, r float64, col color.RGBA, secs float64, fill bool) {
	e.rings = append(e.rings, pulse{at: at, r: r, col: col, span: secs, fill: fill})
}

func (e *effects) burst(at nav.Vec, n int, speed float64, col color.RGBA) {
	if len(e.sparks) > 400 {
		return
	}
	for range n {
		a, v := rand.Float64()*2*math.Pi, speed*(0.4+0.6*rand.Float64())
		e.sparks = append(e.sparks, spark{at: at, v: nav.Vec{X: math.Cos(a) * v, Y: math.Sin(a) * v}, up: 0.5, rise: 1.5 + rand.Float64()*2,
			col: shade(col, 0.8+rand.Float64()*0.4), span: 0.35 + rand.Float64()*0.35, size: 2 + rand.Float64()*2})
	}
}

// smoke is a puff left hanging at a height.
func (e *effects) smoke(at nav.Vec, up float64) {
	if len(e.sparks) > 400 {
		return
	}
	k := 0.7 + rand.Float64()*0.4
	e.sparks = append(e.sparks, spark{at: at, up: up + 0.5, rise: 2, col: shade(color.RGBA{190, 186, 180, 255}, k),
		span: 0.45 + rand.Float64()*0.3, size: 4 + rand.Float64()*3})
}

// trail draws a line of sparks from one place to another.
func (e *effects) trail(a, b nav.Vec, col color.RGBA) {
	n := int(a.Dist(b)*5) + 2
	for i := range n {
		if len(e.sparks) > 400 {
			return
		}
		t := float64(i) / float64(n-1)
		at := a.Lerp(b, t)
		e.sparks = append(e.sparks, spark{at: at, up: 0.6 + 0.8*math.Sin(t*math.Pi), rise: 1.5,
			col: shade(col, 0.9+rand.Float64()*0.3), span: 0.3 + 0.25*t, size: 3})
	}
}

func (e *effects) update(dt float64) {
	notes := e.notes[:0]
	for _, n := range e.notes {
		n.age += dt
		n.up += dt * 0.9
		if n.age < 0.9 {
			notes = append(notes, n)
		}
	}
	e.notes = notes
	rings := e.rings[:0]
	for _, r := range e.rings {
		r.age += dt
		if r.age < r.span {
			rings = append(rings, r)
		}
	}
	e.rings = rings
	sparks := e.sparks[:0]
	for _, s := range e.sparks {
		s.age += dt
		s.at = s.at.Add(s.v.Mul(dt))
		s.rise -= 7 * dt
		s.up = max(0, s.up+s.rise*dt)
		if s.age < s.span {
			sparks = append(sparks, s)
		}
	}
	e.sparks = sparks
}

func fade(c color.RGBA, a float64) color.NRGBA {
	return color.NRGBA{c.R, c.G, c.B, uint8(max(0, min(1, a)) * float64(c.A))}
}

// under draws what lies on the ground, over what floats above it.
func (e *effects) under(dst *ebiten.Image, c *camera) {
	for _, r := range e.rings {
		t := r.age / r.span
		if r.fill {
			c.circle(dst, disc, r.at, r.r, fade(r.col, 0.35*(1-t)))
		}
		c.circle(dst, ring, r.at, r.r*(0.6+0.4*math.Sqrt(t)), fade(r.col, 1-t))
	}
}

func (e *effects) over(dst *ebiten.Image, c *camera) {
	for _, s := range e.sparks {
		x, y := c.screen(s.at, s.up)
		vector.FillRect(dst, float32(x-s.size/2), float32(y-s.size/2), float32(s.size), float32(s.size), fade(s.col, 1.5*(1-s.age/s.span)), false)
	}
	for _, n := range e.notes {
		x, y := c.screen(n.at, n.up)
		k := 1.0
		if n.big {
			k = 2
		}
		label(dst, n.text, x, y, k, fade(n.col, 2*(1-n.age/0.9)))
	}
}

// label writes text centred on x, with a dark edge so it reads on anything.
func label(dst *ebiten.Image, s string, x, y, k float64, col color.NRGBA) {
	w := float64(ui.TextWidth(s)) * k
	px, py := int(x-w/2), int(y)
	dark := color.NRGBA{10, 10, 16, uint8(int(col.A) * 4 / 5)}
	for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		ui.DrawTextScaled(dst, s, px+d[0], py+d[1], k, dark)
	}
	ui.DrawTextScaled(dst, s, px, py, k, col)
}
