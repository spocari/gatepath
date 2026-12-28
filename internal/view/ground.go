package view

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"gatepath/internal/nav"
)

// wallUp is how high walls stand, in tiles.
const wallUp = 0.75

// levelUp is how high a level of ground is.
const levelUp = 0.6

var white = func() *ebiten.Image {
	m := ebiten.NewImage(3, 3)
	m.Fill(color.White)
	return m
}()

// terrain draws the map's ground a row of tiles at a time, so that units
// can be drawn between the rows and walls hide what is behind them.
type terrain struct {
	g    *nav.Grid
	cam  *camera
	path []bool // tiles creeps walk, drawn as a road
	rows []*ebiten.Image
	tile float64
	turn int
}

func (t *terrain) roads(lanes [][]nav.Vec) {
	t.path = make([]bool, t.g.W*t.g.H)
	for _, l := range lanes {
		for i := 1; i < len(l); i++ {
			n := int(l[i-1].Dist(l[i])*3) + 1
			for k := range n + 1 {
				p := l[i-1].Lerp(l[i], float64(k)/float64(n))
				for dy := -1.0; dy <= 1; dy++ {
					for dx := -1.0; dx <= 1; dx++ {
						x, y := int(p.X+dx*0.9), int(p.Y+dy*0.9)
						if x >= 0 && y >= 0 && x < t.g.W && y < t.g.H {
							t.path[y*t.g.W+x] = true
						}
					}
				}
			}
		}
	}
}

// up is how high over the ground a tile is drawn, in tiles.
func up(h float64) float64 {
	if h == nav.Wall {
		return wallUp
	}
	return h * levelUp
}

func shade(c color.RGBA, k float64) color.RGBA {
	f := func(x uint8) uint8 { return uint8(max(0, min(255, float64(x)*k))) }
	return color.RGBA{f(c.R), f(c.G), f(c.B), c.A}
}

// head is the room above a row's image for what stands up from it.
const head = 2.6

func (t *terrain) build() {
	vw, vh := t.cam.size()
	t.rows = make([]*ebiten.Image, int(vh))
	t.tile, t.turn = t.cam.tile, t.cam.turns
	s := t.tile
	deep := s * squash
	grass, road, stone := color.RGBA{88, 112, 74, 255}, color.RGBA{156, 136, 104, 255}, color.RGBA{112, 108, 118, 255}
	for r := range t.rows {
		img := ebiten.NewImage(int(math.Ceil(vw*s)), int(math.Ceil((head+wallUp+1)*s)))
		base := head * s // screen y of the row's back edge at height 0
		for c := range int(vw) {
			at := func(dx, dy float64) (float64, nav.Vec) {
				m := t.cam.unturn(nav.Vec{X: float64(c) + 0.5 + dx, Y: float64(r) + 0.5 + dy})
				return t.g.HeightAt(int(math.Floor(m.X)), int(math.Floor(m.Y))), m
			}
			h, m := at(0, 0)
			i := int(math.Floor(m.Y))*t.g.W + int(math.Floor(m.X))
			col := grass
			if t.path != nil && t.path[i] {
				col = road
			}
			if h == nav.Wall {
				col = stone
			}
			// The same grain wherever the map is seen from.
			n := (i*2654435761 ^ i>>3) & 7
			k := 0.94 + float64(n)*0.016
			if (int(m.X)+int(m.Y))%2 == 0 {
				k += 0.025
			}
			x, y := float64(c)*s, base-up(h)*s
			// A little over the edge, so that no line shows between rows.
			vector.FillRect(img, float32(x), float32(y), float32(s)+0.5, float32(deep)+1.5, shade(col, k), false)
			if h != nav.Wall && col == grass {
				for j := range n % 4 {
					bx, by := math.Mod(float64(n*7+j*11), 19)/19*(s-3), math.Mod(float64(n*5+j*7), 13)/13*(deep-4)
					vector.FillRect(img, float32(x+bx), float32(y+by), 1, 3, shade(col, 1.25), false)
				}
			}
			// The front of anything higher than what is before it.
			front, _ := at(0, 1)
			if d := up(h) - up(front); d > 0.01 {
				vector.FillRect(img, float32(x), float32(y+deep), float32(s)+0.5, float32(d*s)+0.5, shade(col, k*0.62), false)
				vector.FillRect(img, float32(x), float32(y+deep), float32(s)+0.5, 1, shade(col, k*1.25), false)
			}
			// A dark foot where a wall stands behind or beside.
			if h != nav.Wall {
				if back, _ := at(0, -1); up(back) > up(h) {
					vector.FillRect(img, float32(x), float32(y), float32(s)+0.5, float32(deep*0.22), color.RGBA{0, 0, 0, 70}, false)
				}
				if l, _ := at(-1, 0); up(l) > up(h) {
					vector.FillRect(img, float32(x), float32(y), float32(s*0.12), float32(deep)+0.5, color.RGBA{0, 0, 0, 50}, false)
				}
			}
		}
		t.rows[r] = img
	}
}

// row draws one row of tiles.
func (t *terrain) row(dst *ebiten.Image, r int) {
	if t.rows == nil || t.tile != t.cam.tile || t.turn != t.cam.turns {
		t.build()
	}
	if r < 0 || r >= len(t.rows) {
		return
	}
	x, y := t.cam.view(nav.Vec{Y: float64(r)}, 0)
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(math.Round(x), math.Round(y-head*t.tile))
	dst.DrawImage(t.rows[r], &op)
}

// fog is what the player's team can't see now, a pixel to a tile.
type fog struct {
	g   *nav.Grid
	cam *camera
	lit []float32
	img *ebiten.Image
	pix []byte
}

// eye is somebody who sees for the team.
type eye struct {
	at    nav.Vec
	sight float64
}

func (f *fog) update(eyes []eye) {
	n := f.g.W * f.g.H
	if f.lit == nil {
		f.lit = make([]float32, n)
	}
	now := make([]bool, n)
	for _, e := range eyes {
		r := int(math.Ceil(e.sight))
		cx, cy := int(e.at.X), int(e.at.Y)
		for y := max(0, cy-r); y <= min(f.g.H-1, cy+r); y++ {
			for x := max(0, cx-r); x <= min(f.g.W-1, cx+r); x++ {
				i := y*f.g.W + x
				p := nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5}
				if now[i] || p.Dist(e.at) > e.sight {
					continue
				}
				// A wall is lit when what is before it is: aim short of it.
				q := p
				if f.g.HeightAt(x, y) == nav.Wall {
					q = p.Add(e.at.Sub(p).Norm().Mul(1.1))
				}
				now[i] = f.g.Sees(e.at, q)
			}
		}
	}
	for i, on := range now {
		to := float32(0)
		if on {
			to = 1
		}
		f.lit[i] += (to - f.lit[i]) * 0.5
	}
	vw, vh := f.cam.size()
	w, h := int(vw), int(vh)
	if f.img == nil || f.img.Bounds().Dx() != w {
		f.img = ebiten.NewImage(w, h)
	}
	f.pix = make([]byte, w*h*4)
	for y := range h {
		for x := range w {
			m := f.cam.unturn(nav.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5})
			i := int(m.Y)*f.g.W + int(m.X)
			f.pix[(y*w+x)*4+3] = byte((1 - f.lit[i]) * 125)
		}
	}
	f.img.WritePixels(f.pix)
}

func (f *fog) draw(dst *ebiten.Image) {
	if f.img == nil {
		return
	}
	x, y := f.cam.view(nav.Vec{}, 0)
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(f.cam.tile, f.cam.tile*squash)
	op.GeoM.Translate(x, y)
	dst.DrawImage(f.img, &op)
}

// Shapes on the ground, slanted as the ground is.

var disc, ring = func() (*ebiten.Image, *ebiten.Image) {
	a, b := ebiten.NewImage(128, 128), ebiten.NewImage(128, 128)
	vector.FillCircle(a, 64, 64, 63, color.White, true)
	vector.StrokeCircle(b, 64, 64, 61.5, 3, color.White, true)
	return a, b
}()

func (c *camera) circle(dst, shape *ebiten.Image, p nav.Vec, r float64, col color.Color) {
	x, y := c.screen(p, 0)
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-64, -64)
	op.GeoM.Scale(r*c.tile/64, r*c.tile*squash/64)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(col)
	dst.DrawImage(shape, &op)
}

// strip is a straight band on the ground from p, along d, w wide each side.
func (c *camera) strip(dst *ebiten.Image, p, d nav.Vec, w float64, col color.Color) {
	x, y := c.screen(p, 0)
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(d.Len()*c.tile/3, 2*w*c.tile/3)
	op.GeoM.Translate(0, -w*c.tile)
	op.GeoM.Rotate(c.angle(d.Angle()))
	op.GeoM.Scale(1, squash)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(col)
	dst.DrawImage(white, &op)
}
