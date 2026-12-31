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

	night bool
	look  string
}

// clockwork is the look of a map built of iron and brass.
const clockwork = "clockwork"

// dark is a colour of the ground by night.
func dark(c color.RGBA) color.RGBA {
	f := func(x uint8, k, plus float64) uint8 { return uint8(min(255, float64(x)*k+plus)) }
	return color.RGBA{f(c.R, 0.42, 4), f(c.G, 0.5, 8), f(c.B, 0.62, 34), c.A}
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
	works := t.look == clockwork
	if works {
		grass, road, stone = color.RGBA{82, 98, 106, 255}, color.RGBA{150, 120, 76, 255}, color.RGBA{116, 80, 62, 255}
	}
	if t.night {
		grass, road, stone = dark(grass), dark(road), dark(stone)
	}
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
			if h != nav.Wall && h != math.Floor(h) {
				t.ramp(img, c, r, base, shade(road, k*0.92))
				continue
			}
			// Higher ground is paler, to be told from low at a glance.
			if h != nav.Wall {
				k *= 1 + 0.13*h
			}
			// A little over the edge, so that no line shows between rows.
			vector.FillRect(img, float32(x), float32(y), float32(s)+0.5, float32(deep)+1.5, shade(col, k), false)
			if works && h != nav.Wall { // plates two tiles wide, a rivet in each corner
				seam, rivet := shade(col, k*0.78), shade(col, k*1.3)
				if c%2 == 0 {
					vector.FillRect(img, float32(x), float32(y), 1, float32(deep)+1, seam, false)
				}
				if r%2 == 0 {
					vector.FillRect(img, float32(x), float32(y), float32(s)+0.5, 1, seam, false)
				}
				rx, ry := x+3, y+3
				if c%2 == 1 {
					rx = x + s - 5
				}
				if r%2 == 1 {
					ry = y + deep - 5
				}
				vector.FillRect(img, float32(rx), float32(ry), 2, 2, rivet, false)
			} else if h != nav.Wall && col == grass {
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
				if back, _ := at(0, -1); up(back) > up(h) && (back == nav.Wall || back == math.Floor(back)) {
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

// ramp draws a ramp's tile in slices, each at its own height, so that it
// slopes from one level to the next.
func (t *terrain) ramp(img *ebiten.Image, c, r int, base float64, col color.RGBA) {
	const n = 6
	s, deep := t.tile, t.tile*squash
	x, y := float64(c)*s, base
	high := func(dx, dy float64) float64 {
		h := t.g.Smooth(t.cam.unturn(nav.Vec{X: float64(c) + dx, Y: float64(r) + dy}))
		return h * levelUp * s
	}
	low := 0.0
	if h := t.g.At(t.cam.unturn(nav.Vec{X: float64(c) + 0.5, Y: float64(r) + 1.5})); h != nav.Wall {
		low = up(h) * s
	}
	rect := func(x, y, w, h float64, k float64) {
		vector.FillRect(img, float32(x), float32(y), float32(w), float32(h), shade(col, k), false)
	}
	if math.Abs(high(0.5, 0.02)-high(0.5, 0.98)) > 1 { // up or down the screen
		for i := range n {
			a, b := high(0.5, (float64(i)+0.02)/n), high(0.5, (float64(i)+0.98)/n)
			from, to := y+deep*float64(i)/n-a, y+deep*float64(i+1)/n-b
			k := 1.05
			if i%2 == 1 {
				k = 0.93
			}
			rect(x, min(from, to), s+0.5, math.Abs(to-from)+1.5, k)
		}
		return
	}
	for i := range n {
		a := high((float64(i)+0.5)/n, 0.5)
		k := 1.05
		if i%2 == 1 {
			k = 0.93
		}
		rect(x+s*float64(i)/n, y-a, s/n+0.5, deep+1.5, k)
		if a > low {
			rect(x+s*float64(i)/n, y+deep-a, s/n+0.5, a-low+0.5, 0.6)
		}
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
	of  []int32 // the tile seen at each pixel

	night bool
}

// fogFine is how many of the fog's pixels go to a tile's depth: edges of
// raised ground don't fall between tiles.
const fogFine = 2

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
	w, h := int(vw), int(vh)*fogFine
	if f.img == nil || f.img.Bounds().Dx() != w {
		f.img = ebiten.NewImage(w, h)
		f.pix = make([]byte, w*h*4)
		f.of = make([]int32, w*h)
		for y := range h {
			for x := range w {
				m := f.cam.under(nav.Vec{X: float64(x) + 0.5, Y: (float64(y) + 0.5) / fogFine})
				mx, my := max(0, min(f.g.W-1, int(m.X))), max(0, min(f.g.H-1, int(m.Y)))
				f.of[y*w+x] = int32(my*f.g.W + mx)
			}
		}
	}
	for i, t := range f.of {
		out := 1 - f.lit[t]
		if f.night { // darker, and blue: as WritePixels wants it, alpha worked in
			f.pix[i*4+1], f.pix[i*4+2] = byte(out*3), byte(out*16)
			out *= 1.2
		}
		f.pix[i*4+3] = byte(out * 125)
	}
	f.img.WritePixels(f.pix)
}

func (f *fog) draw(dst *ebiten.Image) {
	if f.img == nil {
		return
	}
	x, y := f.cam.view(nav.Vec{}, 0)
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(f.cam.tile, f.cam.tile*squash/fogFine)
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

// cog is a wheel of brass, flat on the ground.
var cog = func() *ebiten.Image {
	const n, teeth = 256, 16
	pix := make([]byte, 0, n*n*4)
	for y := range n {
		for x := range n {
			// Four looks to a pixel, so that its edges are smooth when it turns.
			var on, light float64
			for k := range 4 {
				dx, dy := float64(x)+0.25+0.5*float64(k%2)-n/2, float64(y)+0.25+0.5*float64(k/2)-n/2
				r, a := math.Hypot(dx, dy)/(n/2), math.Atan2(dy, dx)
				edge := 0.86
				if math.Cos(a*teeth) > 0 {
					edge = 0.985
				}
				if r > edge || r > 0.3 && r < 0.66 && math.Abs(math.Sin(a*3)) > 0.3 {
					continue
				}
				on++
				l := 0.8
				if r > edge-0.03 || r > 0.66 && r < 0.69 || r < 0.3 && r > 0.27 {
					l = 1.05
				}
				light += l
			}
			light /= 4
			pix = append(pix, byte(min(255, 176*light)), byte(min(255, 134*light)), byte(min(255, 66*light)), byte(255*on/4))
		}
	}
	m := ebiten.NewImage(n, n)
	m.WritePixels(pix)
	return m
}()

// spin draws a picture on the ground, turned.
func (c *camera) spin(dst, img *ebiten.Image, p nav.Vec, r, angle float64) {
	x, y := c.screen(p, 0)
	n := float64(img.Bounds().Dx()) / 2
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Translate(-n, -n)
	op.GeoM.Rotate(angle)
	op.GeoM.Scale(r*c.tile/n, r*c.tile*squash/n)
	op.GeoM.Translate(x, y)
	dst.DrawImage(img, &op)
}

// glow is light on the ground, which fades towards its edge.
var glow = func() *ebiten.Image {
	const n = 128
	pix := make([]byte, 0, n*n*4)
	for y := range n {
		for x := range n {
			v := max(0, 1-math.Hypot(float64(x)-63.5, float64(y)-63.5)/64)
			b := byte(255 * v * v)
			pix = append(pix, b, b, b, b)
		}
	}
	m := ebiten.NewImage(n, n)
	m.WritePixels(pix)
	return m
}()

// light adds light to what is drawn so far.
func (c *camera) light(dst *ebiten.Image, p nav.Vec, r float64, col color.Color) {
	x, y := c.screen(p, 0)
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
	op.GeoM.Translate(-64, -64)
	op.GeoM.Scale(r*c.tile/64, r*c.tile*squash/64)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(col)
	dst.DrawImage(glow, &op)
}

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
