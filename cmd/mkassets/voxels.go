package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math"
)

type rgb struct{ r, g, b float64 }

func hex(x uint32) rgb { return rgb{float64(x >> 16 & 255), float64(x >> 8 & 255), float64(x & 255)} }

func (c rgb) mul(k float64) rgb { return rgb{c.r * k, c.g * k, c.b * k} }
func (c rgb) nrgba() color.NRGBA {
	f := func(x float64) uint8 { return uint8(max(0, min(255, x))) }
	return color.NRGBA{f(c.r), f(c.g), f(c.b), 255}
}

// grid is one frame of a model. x runs the way the model faces, y to its
// right, z up.
type grid struct {
	n, h int
	c    []*rgb
}

func newGrid(n, h int) *grid { return &grid{n: n, h: h, c: make([]*rgb, n*n*h)} }

func (g *grid) at(x, y, z int) *rgb {
	if x < 0 || y < 0 || z < 0 || x >= g.n || y >= g.n || z >= g.h {
		return nil
	}
	return g.c[(z*g.n+y)*g.n+x]
}

func (g *grid) set(x, y, z int, c rgb) {
	if x < 0 || y < 0 || z < 0 || x >= g.n || y >= g.n || z >= g.h {
		return
	}
	g.c[(z*g.n+y)*g.n+x] = &c
}

// fill colours every voxel whose middle is inside. Coordinates are from the
// model's middle on the ground.
func (g *grid) fill(c rgb, inside func(x, y, z float64) bool) {
	m := float64(g.n) / 2
	for z := range g.h {
		for y := range g.n {
			for x := range g.n {
				if inside(float64(x)+0.5-m, float64(y)+0.5-m, float64(z)+0.5) {
					g.set(x, y, z, c)
				}
			}
		}
	}
}

// box is centred at x, y and stands from z0 to z1; w, d are its size along
// x and y.
func (g *grid) box(c rgb, x, y, w, d, z0, z1 float64) {
	g.fill(c, func(a, b, z float64) bool {
		return math.Abs(a-x) <= w/2 && math.Abs(b-y) <= d/2 && z >= z0 && z <= z1
	})
}

// cone is round, r0 at the bottom and r1 at the top.
func (g *grid) cone(c rgb, x, y, r0, r1, z0, z1 float64) {
	g.fill(c, func(a, b, z float64) bool {
		if z < z0 || z > z1 {
			return false
		}
		r := r0 + (r1-r0)*(z-z0)/max(z1-z0, 1e-9)
		return math.Hypot(a-x, b-y) <= r
	})
}

func (g *grid) ball(c rgb, x, y, z, rx, ry, rz float64) {
	g.fill(c, func(a, b, d float64) bool {
		a, b, d = (a-x)/rx, (b-y)/ry, (d-z)/rz
		return a*a+b*b+d*d <= 1
	})
}

// finish shades the frame: lower voxels and those with something over them
// are darker, the edge of each layer a little lighter, with a grain so that
// flat faces don't look flat.
func (g *grid) finish() {
	out := make([]*rgb, len(g.c))
	for z := range g.h {
		for y := range g.n {
			for x := range g.n {
				p := g.at(x, y, z)
				if p == nil {
					continue
				}
				k := 0.74 + 0.3*float64(z)/float64(g.h)
				if g.at(x, y, z+1) == nil {
					k += 0.12
				}
				if g.at(x-1, y, z) == nil || g.at(x, y-1, z) == nil {
					k += 0.05
				}
				k += float64((x*7+y*13+z*5)%5-2) * 0.012
				c := p.mul(k)
				out[(z*g.n+y)*g.n+x] = &c
			}
		}
	}
	g.c = out
}

type anim struct {
	name   string
	ms     int
	frames []*grid
}

type stack struct {
	name  string
	anims []anim
}

// sheet writes models as one staxie PNG: a row of slices for each frame,
// and a stAx chunk that says what they are. All frames in a sheet share one
// size, all frames of a model one height.
func sheet(ss []stack) ([]byte, error) {
	n, rows, most := ss[0].anims[0].frames[0].n, 0, 0
	for _, s := range ss {
		for _, a := range s.anims {
			rows += len(a.frames)
			most = max(most, a.frames[0].h)
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, most*n, rows*n))
	var meta bytes.Buffer
	be := func(v any) { _ = binary.Write(&meta, binary.BigEndian, v) }
	name := func(s string) { meta.WriteByte(byte(len(s))); meta.WriteString(s) }
	meta.WriteByte(0) // version
	be(uint16(n))
	be(uint16(n))
	be(uint16(len(ss)))
	row := 0
	for _, s := range ss {
		h := s.anims[0].frames[0].h
		name(s.name)
		be(uint16(h))
		be(uint16(len(s.anims)))
		for _, a := range s.anims {
			name(a.name)
			be(uint32(a.ms))
			be(uint16(len(a.frames)))
			for _, g := range a.frames {
				if g.n != n || g.h != h {
					return nil, fmt.Errorf("%s: frames differ in size", s.name)
				}
				g.finish()
				for z := range h {
					meta.WriteByte(255) // shading, which is baked in
					for y := range n {
						for x := range n {
							if c := g.at(x, y, z); c != nil {
								img.SetNRGBA(z*n+x, row*n+y, c.nrgba())
							}
						}
					}
				}
				row++
			}
		}
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, err
	}
	const head = 8 + 25 // signature and IHDR; the chunk goes after them
	var ch bytes.Buffer
	_ = binary.Write(&ch, binary.BigEndian, uint32(meta.Len()))
	ch.WriteString("stAx")
	ch.Write(meta.Bytes())
	_ = binary.Write(&ch, binary.BigEndian, crc32.ChecksumIEEE(ch.Bytes()[4:]))
	b := buf.Bytes()
	return append(append(append([]byte{}, b[:head]...), ch.Bytes()...), b[head:]...), nil
}
