package main

import "math"

// Own side blue, the other orange: apart for nearly everyone, however they
// see colour. The client picks the model by who is looking.
var sides = []struct {
	suffix     string
	main, deep rgb
}{
	{"_us", hex(0x4aa3ff), hex(0x2563b8)},
	{"_them", hex(0xff8a3c), hex(0xc2501a)},
}

// pose is where a frame is in its movement.
type pose struct {
	bob    float64 // up
	stride float64 // -1..1: one leg forward, the other back
	strike float64 // 0..1: the arm out
}

// animated draws a model in the poses every unit has.
func animated(name string, n, h int, draw func(g *grid, p pose)) stack {
	frame := func(p pose) *grid {
		g := newGrid(n, h)
		draw(g, p)
		return g
	}
	return stack{name, []anim{
		{"idle", 500, []*grid{frame(pose{}), frame(pose{bob: 1})}},
		{"walk", 110, []*grid{frame(pose{stride: 1}), frame(pose{bob: 1}), frame(pose{stride: -1}), frame(pose{bob: 1})}},
		{"strike", 120, []*grid{frame(pose{strike: 0.4}), frame(pose{strike: 1})}},
	}}
}

func units() []stack {
	var out []stack
	skin, dark, bone := hex(0xe2b48c), hex(0x2f2b3a), hex(0xe9e2cf)
	steel, wood, rock, moss := hex(0xaeb6c2), hex(0x8a5a34), hex(0x8b8478), hex(0x6d8f4e)
	fire, glow := hex(0xffb347), hex(0xfff0a8)
	for _, s := range sides {
		a, d := s.main, s.deep
		out = append(out, animated("basalt"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			g.box(rock.mul(0.75), 2.5*p.stride, -4, 5, 4, 0, 6)
			g.box(rock.mul(0.75), -2.5*p.stride, 4, 5, 4, 0, 6)
			g.ball(rock, 0, 0, 11+b, 6.5, 8.5, 6.5)
			g.ball(rock.mul(1.1), 0, 0, 14+b, 5.5, 9.5, 4)
			g.box(a, 0, -8.5, 6, 4, 14+b, 18+b) // shoulders in the side's colour
			g.box(a, 0, 8.5, 6, 4, 14+b, 18+b)
			g.box(d, -5.5, 0, 2, 9, 9+b, 16+b)
			g.ball(rock.mul(1.2), 2.5, 0, 19+b, 3.5, 3.5, 3.2)
			g.box(glow, 5.2, -1.5, 1.6, 1.4, 19+b, 20+b)
			g.box(glow, 5.2, 1.5, 1.6, 1.4, 19+b, 20+b)
			g.box(moss, -1, 0, 5, 6, 21+b, 22+b)
			reach := 7 * p.strike
			g.box(rock.mul(0.9), 2+reach-2*p.stride, -9, 6, 5, 5+b+3*p.strike, 12+b)
			g.box(rock.mul(0.9), 2+2*p.stride, 9, 6, 5, 5+b, 12+b)
		}))
		out = append(out, animated("wick"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			g.cone(d, 0, 0, 6, 4, 0, 8)
			g.cone(bone, 0, 0, 4.2, 3.8, 6+b, 14+b)
			g.cone(a, 0, 0, 5, 4.4, 10+b, 13+b)
			g.cone(bone.mul(1.05), 0.5, 0, 3.6, 3.2, 14+b, 18+b)
			g.box(dark, 4, -1.3, 1.4, 1, 15.5+b, 17+b)
			g.box(dark, 4, 1.3, 1.4, 1, 15.5+b, 17+b)
			g.cone(dark, 0, 0, 0.8, 0.6, 18+b, 19+b)
			g.ball(fire, 0, 0, 20.5+b, 2, 2, 2.6)
			g.ball(glow, 0, 0, 20+b, 1.1, 1.1, 1.8)
			r := 5 + 3*p.strike
			g.box(wood, r, 5.5, 1.5, 1.5, 0, 15+b)
			g.ball(glow, r, 5.5, 16+b+p.strike*2, 1.8+p.strike, 1.8+p.strike, 2)
			g.box(bone, 3, 5, 5, 2, 9+b, 11+b)
		}))
		out = append(out, animated("cinder"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			g.box(dark, 2.2*p.stride, -2, 3, 2.6, 0, 6)
			g.box(dark, -2.2*p.stride, 2, 3, 2.6, 0, 6)
			g.cone(dark.mul(1.35), 0, 0, 3.8, 3.2, 6+b, 14+b)
			g.cone(a, 0, 0, 4, 4, 12+b, 15+b)
			g.box(a, -4.5-p.bob, 0, 4, 2, 10+b, 13+b) // scarf
			g.box(d, -7-p.bob, 0.6, 3, 2, 9+b, 11+b)
			g.ball(skin, 0.5, 0, 17+b, 2.9, 2.7, 2.7)
			g.box(dark, 3, 0, 1, 3, 16.6+b, 17.6+b)
			g.ball(hex(0xe0562e), -0.6, 0, 19+b, 3.2, 3.1, 2.4)
			g.ball(fire, -1.6, 0, 20.8+b, 1.8, 1.6, 2)
			r := 2 + 5*p.strike
			g.box(skin, r, -4.6, 4, 1.8, 10+b, 12+b)
			g.box(skin, 7-r, 4.6, 4, 1.8, 10+b, 12+b)
			g.ball(fire, r+3, -4.6, 11.5+b, 1.6, 1.6, 1.6)
			g.ball(fire, 10-r, 4.6, 11.5+b, 1.6, 1.6, 1.6)
		}))
		out = append(out, animated("tarn"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			deep, water, foam := hex(0x1d5f6b), hex(0x37a3a5), hex(0xe4fbf4)
			g.cone(deep, 0, 0, 9.5+0.6*p.stride, 7, 0, 4) // no legs: it flows
			g.cone(water, 0, 0, 7.5, 6, 3, 9+b)
			g.ball(water, 0, 0, 11+b, 6.5, 7.8, 5.5)
			g.ball(deep, -1.5, 0, 13+b, 6, 7, 4.5)
			g.cone(foam, 0, 0, 8.4+0.6*p.stride, 7.8, 3, 4)
			g.box(a, 0, -7.6, 5.5, 3.4, 13+b, 17+b)
			g.box(a, 0, 7.6, 5.5, 3.4, 13+b, 17+b)
			g.box(d, 5, 0, 2, 7, 7+b, 9+b)
			g.ball(water.mul(1.15), 1.5, 0, 18+b, 3.8, 3.8, 3.4)
			g.box(foam, 4.8, -1.6, 1.6, 1.4, 18+b, 19.4+b)
			g.box(foam, 4.8, 1.6, 1.6, 1.4, 18+b, 19.4+b)
			g.ball(foam, -1.5, 0, 21+b, 2.8, 1.6, 1.6) // a crest
			g.box(moss, -3, 2.5, 1, 1, 17+b, 23+b)
			g.box(moss, -3.5, -2, 1, 1, 17+b, 22+b)
			r := 2 + 7*p.strike
			g.ball(water, r-2*p.stride, -8.5, 9+b+2*p.strike, 3, 2.6, 3.4)
			g.ball(foam, r+2-2*p.stride, -8.5, 7.6+b+2*p.strike, 1.8, 1.8, 1.8)
			g.ball(water, 2+2*p.stride, 8.5, 9+b, 3, 2.6, 3.4)
			g.ball(foam, 4+2*p.stride, 8.5, 7.6+b, 1.8, 1.8, 1.8)
		}))
		out = append(out, animated("gloam"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			cloak, night, eye := hex(0x5a4a8c), hex(0x221c38), hex(0xf4e9ff)
			g.box(night, 2.4*p.stride, -1.8, 2.6, 2.2, 0, 4)
			g.box(night, -2.4*p.stride, 1.8, 2.6, 2.2, 0, 4)
			g.cone(cloak, -0.6-0.6*math.Abs(p.stride), 0, 5.6, 3.2, 3, 14+b)
			g.cone(cloak.mul(0.8), -4-math.Abs(p.stride), 0, 3.4, 1.6, 3, 11+b)
			g.cone(a, 0, 0, 4, 3.8, 12+b, 15+b)
			g.box(d, -3.6, 0, 2, 5, 11+b, 13+b)
			g.cone(cloak.mul(1.15), -0.2, 0, 3.4, 0.6, 15+b, 23+b) // the hood
			g.ball(night, 1.7, 0, 17+b, 2, 2.3, 2)
			g.box(eye, 3.4, -1, 1, 1, 17+b, 18+b)
			g.box(eye, 3.4, 1, 1, 1, 17+b, 18+b)
			// A crescent blade in the hand.
			x := 3 + 5*p.strike
			g.box(night, x-1, -4.6, 4, 1.6, 9+b, 11+b)
			g.fill(steel, func(px, py, pz float64) bool {
				px, pz = px-x-1.5, pz-10-b
				return math.Abs(py+5) < 0.9 && math.Hypot(px, pz) <= 5 && math.Hypot(px-2.2, pz) > 4.2
			})
		}))
		out = append(out, animated("sorrel"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			leafy, stem, petal := hex(0x5fae4a), hex(0x3f7a3a), hex(0xf2a7c3)
			g.box(stem, 2*p.stride, -1.6, 2, 2, 0, 4)
			g.box(stem, -2*p.stride, 1.6, 2, 2, 0, 4)
			g.cone(leafy, 0, 0, 6.6, 3, 3, 10+b)
			for i := range 6 { // the hem is leaves
				t := float64(i) * math.Pi / 3
				g.ball(leafy.mul(1.2), 5.4*math.Cos(t), 5.4*math.Sin(t), 4, 2, 2, 1.6)
			}
			g.cone(a, 0, 0, 3.8, 3.4, 9+b, 13+b)
			g.box(d, -3, 0, 2, 5, 9+b, 12+b)
			g.ball(skin, 0.6, 0, 15.6+b, 2.8, 2.7, 2.6)
			g.box(dark, 3.2, -1.1, 1, 0.9, 15+b, 16.4+b)
			g.box(dark, 3.2, 1.1, 1, 0.9, 15+b, 16.4+b)
			for i := range 6 {
				t := float64(i)*math.Pi/3 + 0.5
				g.ball(petal, -0.4+2.9*math.Cos(t), 2.9*math.Sin(t), 18.4+b, 1.9, 1.9, 1.2)
			}
			g.ball(glow, -0.4, 0, 19.2+b, 1.7, 1.7, 1.3)
			r := 4.5 + 3.5*p.strike
			g.box(wood, r, -5.2, 1.4, 1.4, 0, 16+b)
			g.ball(leafy.mul(1.25), r, -5.2, 17+b+p.strike, 2.2+p.strike*0.8, 2.2+p.strike*0.8, 1.6)
			g.box(skin, 2.4, -4.4, 4.4, 1.6, 9+b, 10.6+b)
			g.box(skin, 1.5, 4.2, 3, 1.6, 8+b, 9.8+b)
		}))
		out = append(out, animated("hasp"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			iron, rust, plank := hex(0x59626f), hex(0xa8653a), hex(0x7b5230)
			g.box(iron.mul(0.8), 2.5*p.stride, -3.8, 4.4, 3.6, 0, 6)
			g.box(iron.mul(0.8), -2.5*p.stride, 3.8, 4.4, 3.6, 0, 6)
			g.box(plank, 0, 0, 7, 15, 6+b, 18+b) // a gate for a body
			for _, y := range []float64{-5, 0, 5} {
				g.box(plank.mul(0.7), 3.4, y, 1, 0.9, 6+b, 18+b)
			}
			g.box(iron, 0, 0, 8.4, 16, 8+b, 9.6+b)
			g.box(iron, 0, 0, 8.4, 16, 15+b, 16.6+b)
			g.box(rust, 4.4, 0, 1.2, 3, 11+b, 14+b) // the lock
			g.box(dark, 5, 0, 1, 1, 11.6+b, 13+b)
			g.box(a, 0, -9, 6, 3.6, 14+b, 19+b)
			g.box(a, 0, 9, 6, 3.6, 14+b, 19+b)
			g.box(d, -4.4, 0, 1.6, 11, 9+b, 15+b)
			g.box(iron.mul(1.15), 1, 0, 6, 6, 18+b, 22.5+b) // a helmet of bars
			g.box(dark, 4, 0, 1, 4.6, 19+b, 21.4+b)
			g.box(glow, 4.2, -1.3, 1, 1, 19.8+b, 20.8+b)
			g.box(glow, 4.2, 1.3, 1, 1, 19.8+b, 20.8+b)
			g.box(iron, 4.6, 0, 1, 0.9, 19+b, 21.4+b)
			g.box(iron, 1+2*p.stride, 9.4, 4.6, 4, 6+b, 11+b)
			// The hook, swung out on its chain.
			r := 3 + 6*p.strike
			g.box(iron, 1+2*p.strike-2*p.stride, -9.4, 4.6, 4, 6+b+3*p.strike, 11+b+3*p.strike)
			g.box(rust, r, -9.4, 5, 1, 7.6+b+3*p.strike, 8.8+b+3*p.strike)
			g.fill(steel.mul(1.1), func(px, py, pz float64) bool {
				px, pz = px-r-3, pz-7-b-3*p.strike
				l := math.Hypot(px, pz)
				return math.Abs(py+9.4) < 1 && l <= 3.6 && l > 1.9 && (px > -0.5 || pz < 0)
			})
		}))
		out = append(out, animated("hail"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			coat, fur, ice, scarf := hex(0x5b86ad), hex(0xf2f6fa), hex(0xbfeaff), a
			g.box(dark, 2.3*p.stride, -1.9, 2.8, 2.4, 0, 4)
			g.box(dark, -2.3*p.stride, 1.9, 2.8, 2.4, 0, 4)
			g.cone(coat, 0, 0, 5, 3.4, 3.5+b, 13+b)
			g.cone(fur, 0, 0, 5.5, 5.2, 3.5+b, 5.4+b)
			g.cone(scarf, 0, 0, 4, 3.8, 12+b, 14.6+b)
			g.box(d, -4.4-p.bob, 1, 3.6, 2, 9+b, 13+b)
			g.ball(fur, -0.4, 0, 17+b, 4, 3.9, 3.7) // a hood of fur
			g.ball(skin, 1.8, 0, 16.6+b, 2.3, 2.4, 2.3)
			g.box(dark, 3.9, -1, 0.9, 0.9, 16.4+b, 17.6+b)
			g.box(dark, 3.9, 1, 0.9, 0.9, 16.4+b, 17.6+b)
			g.cone(coat.mul(1.2), -1.4, 0, 2, 0.8, 19.6+b, 23+b)
			// A sling, wound up behind and let go ahead.
			r := -3 + 11*p.strike
			g.box(coat.mul(0.85), 0.5+2.5*p.strike, -4.8, 4, 2, 9+b+2*p.strike, 11+b+2*p.strike)
			g.box(wood, (1.5+r)/2, -5, math.Abs(r-1.5)+1, 0.9, 11.6+b, 12.4+b)
			g.ball(ice, r, -5, 12+b, 2.3, 2.3, 2.3)
			g.ball(hex(0xffffff), r+0.6, -5.4, 13+b, 1, 1, 1)
			g.box(coat.mul(0.85), 2.4, 4.6, 4, 2, 9+b, 11+b)
			g.ball(ice, -3, 4.8, 6+b, 2, 2, 2) // more of them in a bag
		}))
		out = append(out, animated("lark"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob
			plume, breast, beak := hex(0xd9708f), hex(0xffe3c2), hex(0xf5a83c)
			g.box(beak, 2*p.stride, -1.7, 1.3, 1.2, 0, 5)
			g.box(beak, -2*p.stride, 1.7, 1.3, 1.2, 0, 5)
			g.box(beak, 1+2*p.stride, -1.7, 2.6, 2, 0, 1)
			g.box(beak, 1-2*p.stride, 1.7, 2.6, 2, 0, 1)
			g.ball(plume, 0, 0, 9+b, 5.2, 4.6, 5.2)
			g.ball(breast, 1.7, 0, 8.6+b, 4.2, 3.7, 4.4)
			g.box(plume.mul(0.75), -6, 0, 5, 3.4, 8+b, 9.4+b) // the tail
			g.box(d, -8, 0, 2, 4, 8.4+b, 9.8+b)
			g.cone(a, 0.4, 0, 4, 3.6, 12+b, 14.4+b)
			g.ball(plume, 0.8, 0, 17+b, 3.6, 3.4, 3.4)
			g.box(beak, 5, 0, 2.6, 1.4, 16+b, 17.4+b+p.strike)
			g.box(dark, 3.6, -2, 1.1, 1, 17.4+b, 18.8+b)
			g.box(dark, 3.6, 2, 1.1, 1, 17.4+b, 18.8+b)
			g.box(plume.mul(1.2), -1.4, 0, 2.6, 1, 20+b, 22+b) // a crest
			g.box(plume.mul(1.2), -2.8, 0, 2, 1, 21+b, 23+b)
			// Wings: folded, beating as it walks, spread as it sings.
			w := 2.6*p.strike + math.Abs(p.stride)
			for _, k := range []float64{-1, 1} {
				g.ball(plume.mul(0.85), -0.6, k*(4.6+w*0.8), 9.6+b+w, 3.6, 1.7+w*0.6, 3.4-w*0.4)
				g.ball(a, -1.4, k*(5+w*1.3), 8+b+w*1.2, 2.4, 1.2+w*0.4, 1.8)
			}
		}))
		out = append(out, animated("blade"+s.suffix, 26, 16, func(g *grid, p pose) {
			b := p.bob * 0.7
			g.box(dark, 1.6*p.stride, -2, 2.4, 2, 0, 3)
			g.box(dark, -1.6*p.stride, 2, 2.4, 2, 0, 3)
			g.box(a, 0, 0, 5, 6, 3+b, 9+b)
			g.ball(steel, 0, 0, 11+b, 2.8, 2.8, 2.6)
			g.box(dark, 2.6, 0, 1, 3, 10+b, 11+b)
			g.box(d, 3.6, 3.2, 1.6, 5, 2+b, 9+b)
			g.box(steel, 4+4*p.strike, -4, 6, 1.4, 5+b, 6.4+b)
		}))
		out = append(out, animated("sling"+s.suffix, 26, 16, func(g *grid, p pose) {
			b := p.bob * 0.7
			g.cone(d, 0, 0, 3.8, 2.6, 0, 7+b)
			g.cone(a, 0, 0, 3.2, 1, 6+b, 13+b)
			g.box(skin, 2, 0, 1.6, 2.4, 7+b, 9+b)
			g.box(wood, 3+2*p.strike, -3.6, 1.4, 1.4, 2, 10+b)
			g.ball(glow, 3+4*p.strike, -3.6, 11+b, 1.6, 1.6, 1.6)
		}))
		out = append(out, animated("golem"+s.suffix, 26, 20, func(g *grid, p pose) {
			b := p.bob * 0.7
			clay := hex(0xb07a4e)
			g.box(clay.mul(0.75), 2*p.stride, -3, 4, 3.6, 0, 5)
			g.box(clay.mul(0.75), -2*p.stride, 3, 4, 3.6, 0, 5)
			g.ball(clay, 0, 0, 9+b, 5, 6.4, 5)
			g.box(a, 4.4, 0, 1.6, 4, 8+b, 12+b) // its hero's mark on the chest
			g.box(d, -4.4, 0, 1.6, 5, 8+b, 11+b)
			g.ball(clay.mul(1.15), 1.5, 0, 15.5+b, 2.8, 2.8, 2.4)
			g.box(glow, 4, -1.1, 1.2, 1, 15+b, 16+b)
			g.box(glow, 4, 1.1, 1.2, 1, 15+b, 16+b)
			g.box(clay.mul(0.9), 1+6*p.strike-1.5*p.stride, -7.4, 5, 3.8, 4+b+3*p.strike, 11+b)
			g.box(clay.mul(0.9), 1+1.5*p.stride, 7.4, 5, 3.8, 4+b, 11+b)
		}))
		out = append(out, animated("ram"+s.suffix, 26, 16, func(g *grid, p pose) {
			for _, x := range []float64{-6, 5} {
				for _, y := range []float64{-6, 6} {
					g.fill(dark, func(a, b, z float64) bool {
						return math.Abs(b-y) < 1.2 && math.Hypot(a-x, z-3) <= 3
					})
				}
			}
			g.box(wood, 0, 0, 18, 9, 3, 6)
			g.box(a, -1, 0, 12, 9.5, 11, 13)
			g.box(d, -1, 0, 14, 7, 13, 14)
			for _, x := range []float64{-6, 4} {
				g.box(wood.mul(0.8), x, -4, 1.4, 1.4, 6, 11)
				g.box(wood.mul(0.8), x, 4, 1.4, 1.4, 6, 11)
			}
			g.box(wood.mul(1.2), 1+4*p.strike, 0, 17, 3, 7, 10)
			g.box(steel, 10+4*p.strike, 0, 3, 4, 6.5, 10.5)
		}))
	}
	return out
}

func still(name string, n, h int, draw func(g *grid)) stack {
	g := newGrid(n, h)
	draw(g)
	return stack{name, []anim{{"idle", 1000, []*grid{g}}}}
}

func works() []stack {
	const n = 56
	stone, dark := hex(0xb9b3a6), hex(0x6d6a72)
	leaf, trunk := hex(0x4f8a4a), hex(0x7a5233)
	var out []stack
	for _, s := range sides {
		a, d := s.main, s.deep
		crystal := func(g *grid, z, r, h float64) {
			g.cone(a, 0, 0, 0.5, r, z, z+h*0.4)
			g.cone(a.mul(1.15), 0, 0, r, 0.3, z+h*0.4, z+h)
		}
		out = append(out, still("tower"+s.suffix, n, 44, func(g *grid) {
			g.cone(dark, 0, 0, 13, 12, 0, 4)
			g.cone(stone, 0, 0, 10.5, 8.5, 4, 24)
			g.cone(d, 0, 0, 9.6, 9.4, 12, 14)
			g.cone(stone.mul(1.08), 0, 0, 11, 11.5, 24, 28)
			for i := range 8 {
				t := float64(i) * math.Pi / 4
				g.box(stone.mul(1.1), 10*math.Cos(t), 10*math.Sin(t), 4, 4, 28, 31)
			}
			g.cone(dark, 0, 0, 7.5, 7.5, 27, 28)
			crystal(g, 30, 4.5, 13)
		}))
		out = append(out, still("turret"+s.suffix, n, 34, func(g *grid) {
			for i := range 3 { // on three legs
				t := float64(i)*math.Pi*2/3 + 0.5
				for k := range 9 {
					r := 14 - float64(k)*1.3
					g.box(dark, r*math.Cos(t), r*math.Sin(t), 3.6, 3.6, float64(k)*1.6, float64(k)*1.6+3)
				}
			}
			g.cone(stone, 0, 0, 7, 8.5, 12, 18)
			g.cone(d, 0, 0, 9, 9, 18, 20)
			crystal(g, 20, 5, 13)
		}))
		out = append(out, still("ward"+s.suffix, n, 40, func(g *grid) {
			g.cone(dark, 0, 0, 11, 9, 0, 3)
			g.cone(trunk, 0, 0, 3, 2.4, 3, 26)
			g.cone(d, 0, 0, 4, 4, 14, 16)
			for i := range 4 { // leaves around a light
				t := float64(i) * math.Pi / 2
				g.ball(leaf.mul(1.3), 5*math.Cos(t), 5*math.Sin(t), 26, 4, 4, 2.4)
			}
			g.ball(a, 0, 0, 31, 5, 5, 6)
			g.ball(hex(0xe8fff0), 0, 0, 35, 2.6, 2.6, 3)
		}))
		out = append(out, still("defender"+s.suffix, n, 52, func(g *grid) {
			g.box(dark, 0, 0, 40, 40, 0, 4)
			g.box(stone, 0, 0, 32, 32, 4, 22)
			g.box(d, 0, 0, 33, 33, 13, 16)
			for _, x := range []float64{-15, 15} {
				for _, y := range []float64{-15, 15} {
					g.cone(stone.mul(1.05), x, y, 6.5, 6, 0, 30)
					g.cone(a, x, y, 7, 0.5, 30, 40)
				}
			}
			g.box(stone.mul(1.1), 0, 0, 34, 34, 22, 25)
			g.cone(dark, 0, 0, 10, 10, 25, 28)
			crystal(g, 29, 8, 22)
		}))
		out = append(out, still("core"+s.suffix, n, 60, func(g *grid) {
			g.cone(dark, 0, 0, 27, 26, 0, 3)
			g.cone(stone, 0, 0, 23, 20, 3, 7)
			g.cone(d, 0, 0, 17, 15, 7, 10)
			for i := range 6 {
				t := float64(i) * math.Pi / 3
				g.cone(stone.mul(1.1), 20*math.Cos(t), 20*math.Sin(t), 3.4, 1.5, 3, 24)
			}
			crystal(g, 13, 13, 45)
		}))
		out = append(out, still("gate"+s.suffix, n, 22, func(g *grid) {
			// A length of portcullis one tile wide, across the way.
			for i := range 4 {
				y := -21 + float64(i)*14
				g.box(dark, 0, y, 5, 5, 0, 19)
				g.box(a, 0, y, 4, 4, 19, 22)
			}
			g.box(d, 0, 0, 4, 56, 6, 9)
			g.box(d, 0, 0, 4, 56, 14, 17)
		}))
	}
	// The Nightshift, drawn as finely as a building for being nearly as big: a
	// miner of stone, with a lamp on its helmet and a pick.
	for _, s := range sides {
		a, d := s.main, s.deep
		out = append(out, animated("nightshift"+s.suffix, n, 48, func(g *grid, p pose) {
			b := 1.6 * p.bob
			night, seam, helm, wood := hex(0x3d3a5c), hex(0x9a7cf0), hex(0xe8c04a), hex(0x8a5a34)
			lamp := hex(0xfff6c8)
			for _, k := range []float64{-1, 1} { // boots and legs
				g.box(night.mul(0.7), -5*k*p.stride, 6*k, 10, 8, 0, 5)
				g.box(d, -5*k*p.stride-1, 6*k, 8, 7, 5, 13)
			}
			g.ball(night, 0, 0, 21+b, 10.5, 13.5, 11)
			g.box(d, 0, 0, 17, 20, 12+b, 17+b) // overalls, in its team's colour
			g.box(a, 9.5, 0, 2.4, 12, 15+b, 24+b)
			for _, y := range []float64{-5, 5} {
				g.box(a, 0, y, 21, 2.6, 22+b, 31+b)
			}
			for i := range 5 { // seams that glow
				t := float64(i)*1.3 + 0.4
				g.box(seam, -9.4*math.Cos(t*0.5), 11*math.Sin(t), 3, 2, 19+b+float64(i%3)*3, 22+b+float64(i%3)*3)
			}
			g.ball(night.mul(1.2), 3, 0, 34+b, 6.4, 6.8, 6)
			g.box(seam, 9, -2.6, 1.6, 2, 33+b, 35+b)
			g.box(seam, 9, 2.6, 1.6, 2, 33+b, 35+b)
			g.cone(helm.mul(0.8), 3, 0, 9, 8.4, 37+b, 39+b)
			g.ball(helm, 3, 0, 39+b, 7, 7, 5.5)
			g.ball(lamp, 9.4, 0, 41+b, 2.6, 2.6, 2.6)
			// Arms, and the pick, over the shoulder and then down.
			g.ball(night.mul(1.1), 2+5*p.stride, 15.5, 20+b, 5, 4.6, 8)
			x, z := 2+9*p.strike-5*p.stride, 20+b+6*p.strike
			g.ball(night.mul(1.1), x, -15.5, z, 5.4, 4.6, 7.5)
			g.box(wood, x+4, -17, 2.4, 2.4, z-8, z+16-8*p.strike)
			g.fill(stone.mul(1.1), func(px, py, pz float64) bool {
				px, pz = px-x-4, pz-z-15+8*p.strike
				return math.Abs(py+17) < 1.8 && math.Abs(px) < 11 && math.Abs(pz+px*px*0.045) < 1.8
			})
		}))
	}
	// The stones of points to take, nobody's and each side's.
	for _, s := range []struct {
		suffix string
		glow   rgb
	}{{"", hex(0xe6dfcc)}, {"_us", sides[0].main}, {"_them", sides[1].main}} {
		out = append(out, still("stone"+s.suffix, n, 46, func(g *grid) {
			g.cone(dark, 0, 0, 15, 13, 0, 3)
			g.cone(stone.mul(0.8), 0, 0, 9.5, 5.5, 3, 38)
			g.cone(stone.mul(0.95), 0, 0, 5.5, 2, 38, 43)
			for _, z := range []float64{11, 19, 27} {
				g.cone(s.glow, 0, 0, 9.6-(z-3)*0.114, 9.4-(z-3)*0.114, z, z+3)
			}
			for i := range 5 {
				t := float64(i)*math.Pi*2/5 + 0.4
				g.box(dark.mul(1.35), 19*math.Cos(t), 19*math.Sin(t), 5, 5, 0, 7+float64(i%2)*3)
			}
		}))
	}
	out = append(out, still("rubble", n, 9, func(g *grid) {
		for i := range 14 {
			t, r := float64(i)*2.4, 4+float64(i*5%17)
			k := 0.75 + float64(i%4)*0.1
			g.ball(stone.mul(k), r*math.Cos(t), r*math.Sin(t), 1, 4+float64(i%3), 4, 2+float64(i%5))
		}
	}))
	out = append(out, still("tree", n, 48, func(g *grid) {
		g.cone(trunk, 0, 0, 4, 3, 0, 14)
		g.cone(leaf.mul(0.8), 0, 0, 20, 12, 12, 22)
		g.cone(leaf, 0, 0, 16, 8, 22, 33)
		g.cone(leaf.mul(1.15), 0, 0, 11, 1, 33, 47)
	}))
	out = append(out, still("rock", n, 22, func(g *grid) {
		g.ball(dark.mul(1.1), -4, 2, 2, 20, 17, 13)
		g.ball(dark.mul(1.3), 8, -7, 1, 13, 12, 19)
	}))
	return out
}
