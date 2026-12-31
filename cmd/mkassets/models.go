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
		// A hill on all fours: low, long, with a pine on its back.
		out = append(out, animated("basalt"+s.suffix, 26, 26, func(g *grid, p pose) {
			b := p.bob
			g.box(rock.mul(0.7), -7+2*p.stride, -4.5, 4.4, 4, 0, 7)
			g.box(rock.mul(0.7), -7-2*p.stride, 4.5, 4.4, 4, 0, 7)
			up := 26 * p.strike * (1 - p.strike) // a paw goes up, then down ahead
			g.box(rock.mul(0.85), 5-2.5*p.stride+3*p.strike, -7.6, 5.4+4*p.strike, 5, up, 10+b+up*0.6-3*math.Floor(p.strike))
			g.box(rock.mul(0.85), 5+2.5*p.stride, 7.6, 5.4, 5, 0, 10+b)
			g.ball(rock, -1, 0, 9.5+b, 10.5, 7.4, 5)
			g.ball(rock.mul(1.1), -3, 0, 12+b, 7.5, 6.6, 5)
			for _, c := range []struct { // a blanket in the side's colour
				c      rgb
				x0, x1 float64
			}{{d, -5.6, -4}, {a, -4, 1.4}, {d, 1.4, 3}} {
				g.fill(c.c, func(x, y, z float64) bool {
					hill := func(cx, cz, rx, ry, rz float64) float64 {
						return math.Hypot(math.Hypot((x-cx)/rx, y/ry), (z-cz-b)/rz)
					}
					return x >= c.x0 && x < c.x1 && z > 8+b && min(hill(-1, 9.5, 10.5, 7.4, 5)/1.13, hill(-3, 12, 7.5, 6.6, 5)/1.13) <= 1
				})
			}
			g.ball(rock.mul(1.2), 9, 0, 8.5+b, 3.6, 3.6, 3.4) // the head hangs low
			g.box(glow, 12, -1.6, 1.6, 1.4, 8.6+b, 9.8+b)
			g.box(glow, 12, 1.6, 1.6, 1.4, 8.6+b, 9.8+b)
			g.ball(moss, -7, 0, 14+b, 3.4, 4.4, 2.4)
			g.box(wood, -7.5, 0, 1.4, 1.4, 15+b, 19+b)
			g.cone(moss.mul(0.8), -7.5, 0, 3.4, 1.6, 17+b, 20+b)
			g.cone(moss, -7.5, 0, 2.5, 0.4, 20+b, 25+b)
		}))
		// A candle in its dish, with a ring to carry it by.
		out = append(out, animated("wick"+s.suffix, 26, 26, func(g *grid, p pose) {
			b := p.bob
			tilt := 0.8 * p.stride
			g.cone(d, 0, 0, 4.6, 7.4, 0, 2)
			g.cone(a, 0, 0, 7.8, 8.4, 2, 4)
			g.cone(d.mul(0.7), 0, 0, 6.6, 7, 3, 4)
			g.fill(a, func(x, y, z float64) bool {
				l := math.Hypot(x+8.8, z-5.4)
				return math.Abs(y) < 1.3 && l <= 3.6 && l > 1.9
			})
			g.cone(bone, 0, 0, 4.6, 3.9, 3, 16+b)
			for i := range 5 { // wax that ran down
				t := float64(i)*math.Pi*2/5 + 0.6
				g.ball(bone.mul(1.08), 4*math.Cos(t), 4*math.Sin(t), 13.5+b-float64(i%3)*2.6, 1.3, 1.3, 2.8)
			}
			g.cone(a, 0, 0, 4.9, 4.7, 6+b, 8+b)
			g.box(dark, 4.2, -1.5, 1.4, 1.1, 10.6+b, 12.8+b)
			g.box(dark, 4.2, 1.5, 1.4, 1.1, 10.6+b, 12.8+b)
			g.cone(dark, 0, 0, 0.8, 0.6, 16+b, 18+b)
			// The flame leans the way it goes, and leaps ahead to strike.
			x := -tilt + 5*p.strike
			g.ball(fire, x*0.6, 0, 19+b, 3+p.strike, 3, 2.8)
			g.cone(fire, x, 0, 2.4, 0.3, 20.4+b, 25+b)
			g.ball(glow, x*0.6+0.5, 0, 18.8+b, 1.9+p.strike, 1.8, 2.2)
		}))
		// All elbows: legs apart, fists alight, hair and scarf blown back.
		out = append(out, animated("cinder"+s.suffix, 26, 25, func(g *grid, p pose) {
			b := p.bob
			for _, k := range []float64{-1, 1} {
				for i := range 4 { // legs from the hip out to the foot
					t := float64(i) / 3
					g.box(dark, -2.6*k*p.stride*(1-t), k*(4.4-2.6*t), 2.8, 2.6, 7*t-0.4, 7*t+2.6)
				}
				g.box(d, 0.8-2.6*k*p.stride, 4.6*k, 4.4, 2.8, 0, 2.6)
			}
			g.cone(dark.mul(1.35), 0.4, 0, 2.8, 3.6, 7+b, 13+b)
			g.cone(a, 0.4, 0, 3.6, 3.2, 6.4+b, 9+b)
			g.cone(a, 0.8, 0, 4, 3.4, 12+b, 14.6+b)
			for i := range 6 { // the scarf
				c := a
				if i > 3 {
					c = d
				}
				g.box(c, -3-1.7*float64(i), 0.8*math.Sin(float64(i)*1.1+3*p.bob+p.stride), 2.2, 2.6, 11.4+b-0.3*float64(i), 13.6+b-0.3*float64(i))
			}
			g.ball(skin, 1.6, 0, 16.4+b, 2.9, 2.7, 2.6)
			g.box(dark, 4, 0, 1, 3.2, 16+b, 17.2+b)
			hot := hex(0xe0562e)
			g.ball(hot, 0.4, 0, 18.4+b, 3.3, 3.1, 2.2)
			for _, l := range []struct{ y, long, up float64 }{{-2.2, 2, 0.6}, {2.2, 2.4, 0.2}, {0, 3.6, 1.2}} { // tongues of fire
				for i := range 4 {
					t := float64(i) / 3
					g.ball(hot, -1-l.long*t, l.y*(1+0.5*t), 18.8+b+l.up*t+p.bob*t, 1.7-0.8*t, 1.6-0.8*t, 1.7-0.7*t)
				}
				g.ball(fire, -0.4, l.y*0.9, 20+b+l.up*0.4, 1.4, 0.9, 1.2)
			}
			// One fist goes out, the other back.
			for _, k := range []float64{-1, 1} {
				x, y := 1.5-2*k*p.stride, 8.6
				if k < 0 {
					x, y = x+7*p.strike, y-4*p.strike
				} else {
					x -= 4 * p.strike
				}
				for i := range 4 {
					t := float64(i) / 3
					g.box(skin, 0.6+(x-0.6)*t, k*(3.4+(y-3.4)*t), 2, 2, 11.4+b-1.6*math.Sin(t*math.Pi), 13.2+b-1.6*math.Sin(t*math.Pi))
				}
				g.ball(fire, x+0.4, k*y, 13+b, 2.4, 2.3, 2.6)
				g.ball(glow, x+0.8, k*y, 12.6+b, 1.5, 1.4, 1.5)
			}
		}))
		// A wave about to break, curling over its own head.
		out = append(out, animated("tarn"+s.suffix, 26, 26, func(g *grid, p pose) {
			b := p.bob
			deep, water, foam := hex(0x1d5f6b), hex(0x37a3a5), hex(0xe4fbf4)
			g.cone(deep, -2, 0, 9.5+0.6*p.stride, 7.4, 0, 3) // no legs: it flows
			g.cone(foam, -2, 0, 9.8+0.6*p.stride, 9.2, 0, 1)
			g.ball(water, -5, 0, 4, 6.5, 6.4, 4)
			// Seen from the side it is a hook; the higher, the narrower.
			curl := func(c rgb, out, in, wide float64) {
				g.fill(c, func(x, y, z float64) bool {
					x -= 0.022 * z * (4*p.strike + p.stride) * z / 6 // it leans in to strike
					z -= b
					return math.Abs(y) <= wide*(1-z/70) && z > 1 && math.Hypot(x-0.5, z-12.5) <= out && math.Hypot(x-4, z-11) > in && (z > 16 || x < 2)
				})
			}
			curl(water, 11, 6.6, 8.2)
			curl(deep, 8.4, 6.6, 8.3)
			curl(a, 11.6, 10, 2.9) // a sash down its back
			lean := 3.5 * p.strike
			for i := range 5 { // foam falls off its edge
				y := float64(i-2) * 2.6
				g.ball(foam, 9+lean, y, 18.6+b-float64(i%2), 1.7, 1.6, 1.7)
			}
			g.ball(water.mul(1.25), 3.6+lean/2, 0, 7.6+b, 4.4, 4.6, 3.8)
			g.cone(a, 2.6+lean/3, 0, 5.8, 5.2, 2, 4.6+b)
			g.cone(d, 2.6+lean/3, 0, 6.2, 6, 1, 2.4)
			g.box(foam, 7.6+lean/2, -1.9, 1.6, 1.6, 7.6+b, 9.2+b)
			g.box(foam, 7.6+lean/2, 1.9, 1.6, 1.6, 7.6+b, 9.2+b)
		}))
		// Crouched under its cloak, with the moon on its back.
		out = append(out, animated("gloam"+s.suffix, 26, 26, func(g *grid, p pose) {
			b := p.bob
			cloak, night, eye, moon := hex(0x5a4a8c), hex(0x221c38), hex(0xf4e9ff), hex(0xd9ccff)
			g.box(night, 1+2.4*p.stride, -2.4, 3, 2.2, 0, 3)
			g.box(night, 1-2.4*p.stride, 2.4, 3, 2.2, 0, 3)
			g.cone(cloak, -0.6-0.6*math.Abs(p.stride), 0, 6.4, 3.4, 2, 10+b)
			g.cone(cloak.mul(0.8), -5-math.Abs(p.stride), 0, 4, 1.4, 2, 8+b)
			g.cone(a, 0.6, 0, 4.8, 4, 8+b, 11+b)
			g.box(d, -3.8, 0, 2, 6, 7+b, 10+b)
			g.fill(moon, func(x, y, z float64) bool {
				z -= b
				return math.Abs(x+3.6) < 1.1 && math.Hypot(y, z-15.5) <= 9.4 && math.Hypot(y, z-18.6) > 8.6
			})
			g.ball(cloak.mul(1.15), 1.6, 0, 13+b, 3.6, 3.4, 3.6) // the hood, thrust forward
			g.ball(night, 3.6, 0, 12.6+b, 2, 2.4, 2.2)
			g.box(eye, 5.3, -1.1, 1, 1, 12.6+b, 13.8+b)
			g.box(eye, 5.3, 1.1, 1, 1, 12.6+b, 13.8+b)
			// A crescent blade in the hand.
			x := 4 + 5*p.strike
			g.box(night, x-1, -5, 4, 1.6, 6+b, 8+b)
			g.fill(steel, func(px, py, pz float64) bool {
				px, pz = px-x-1, pz-7-b
				return math.Abs(py+5.4) < 0.9 && math.Hypot(px, pz) <= 4 && math.Hypot(px-1.8, pz) > 3.3
			})
		}))
		// A flower as big as its pot, on a thin stem between two leaves.
		out = append(out, animated("sorrel"+s.suffix, 26, 27, func(g *grid, p pose) {
			b := p.bob
			leafy, stem, petal := hex(0x5fae4a), hex(0x3f7a3a), hex(0xf2a7c3)
			for _, k := range []float64{-1, 1} { // it walks on its roots
				g.box(wood.mul(0.8), 0.5+2.4*k*p.stride, 2.4*k, 3.4, 1.8, 0, 2)
			}
			g.cone(a, 0, 0, 3.4, 4.8, 1.4, 6.4)
			g.cone(d, 0, 0, 5.4, 5.4, 5.4, 7)
			g.cone(wood.mul(0.6), 0, 0, 4.2, 4.2, 6.4, 7.4)
			nod := 3.5 * p.strike
			for z := 7.0; z < 16; z++ {
				g.box(stem, 0.6*math.Sin(z*0.6)+nod*(z-7)/9, 0, 2, 2, z, z+1.6+b)
			}
			for _, k := range []float64{-1, 1} { // leaves for arms
				up := 1.2*p.bob + 3*p.strike + k*p.stride
				g.fill(leafy.mul(1.1), func(x, y, z float64) bool {
					t := (k*y - 1) / 10.5
					if t < 0 || t > 1 {
						return false
					}
					return math.Abs(x-1.5*p.strike*t) <= 3.4*math.Sin(math.Pi*min(1, 0.15+t*0.85)) && math.Abs(z-9-(4+up)*math.Sin(t*2.2)) <= 0.9
				})
			}
			// The flower looks ahead and a little up.
			x0, z0 := 2+nod, 18.6+b
			at := func(x, y, z float64) (r, deep, t float64) {
				z -= z0
				x -= x0 - 0.35*z
				return math.Hypot(y, z), x, math.Atan2(z, y)
			}
			g.fill(petal, func(x, y, z float64) bool {
				r, deep, t := at(x, y, z)
				return deep > -1.6 && deep < 0.6 && r <= 6.2+1.5*math.Cos(7*t)
			})
			g.fill(a, func(x, y, z float64) bool { // sepals behind
				r, deep, _ := at(x, y, z)
				return deep > -3.2 && deep <= -1.6 && r <= 4.4
			})
			g.fill(glow, func(x, y, z float64) bool {
				r, deep, _ := at(x, y, z)
				return deep > -0.5 && deep < 2 && r <= 3.5
			})
			g.box(dark, x0+2, -1.3, 1.6, 1.1, 18.2+b, 20.2+b)
			g.box(dark, x0+2, 1.3, 1.6, 1.1, 18.2+b, 20.2+b)
		}))
		// A gate on its own two posts, tall, thin and open between the bars.
		out = append(out, animated("hasp"+s.suffix, 26, 29, func(g *grid, p pose) {
			b := p.bob
			iron, rust, plank := hex(0x59626f), hex(0xa8653a), hex(0x7b5230)
			for _, k := range []float64{-1, 1} {
				g.box(iron.mul(0.8), 1-2.5*k*p.stride, 7.4*k, 9, 4.8, 0, 3.4) // feet
				g.box(plank, -1.2*k*p.stride, 7.4*k, 5, 3.6, 2, 23+b)
				g.box(iron, -1.2*k*p.stride, 7.4*k, 6, 4.4, 9+b, 10.6+b)
				g.box(a, 0, 7.4*k, 6.4, 4.8, 18+b, 22+b)
				g.cone(a, 0, 7.4*k, 3.2, 0.5, 23+b, 28+b)
			}
			g.box(plank.mul(1.15), 0, 0, 5, 12, 20+b, 23+b) // the beam
			for _, y := range []float64{-4, 0, 4} {
				g.box(iron.mul(1.1), 0, y, 1.4, 1.2, 4+b, 20+b)
				g.box(steel, 0, y, 1.2, 0.8, 2.6+b, 4+b)
			}
			g.box(iron, 0, 0, 1.6, 12, 6+b, 7.4+b)
			g.box(a, 1.6, 0, 1.4, 8, 7+b, 13+b) // a cloth on the bars
			g.box(d, -1.6, 0, 1.4, 8, 7+b, 13+b)
			g.box(iron.mul(1.2), 1, 0, 6, 5.4, 14+b, 19+b) // and a helmet
			g.box(dark, 4, 0, 1, 4.6, 15.4+b, 17.6+b)
			g.box(glow, 4.4, -1.2, 1, 1, 15.8+b, 17+b)
			g.box(glow, 4.4, 1.2, 1, 1, 15.8+b, 17+b)
			// The hook, swung out on its chain.
			r, z := 1.5+6*p.strike, 12+b-1.5*p.strike
			g.box(rust, r/2, -11, r+1.5, 1.2, z+3, z+4.4)
			g.fill(steel.mul(1.1), func(px, py, pz float64) bool {
				px, pz = px-r-0.5, pz-z
				l := math.Hypot(px, pz)
				return math.Abs(py+11) < 1.2 && l <= 4.4 && l > 2.4 && (px > -0.5 || pz < 0)
			})
		}))
		// Short and round, holding up a boulder of ice.
		out = append(out, animated("hail"+s.suffix, 26, 27, func(g *grid, p pose) {
			b := p.bob
			coat, fur, ice := hex(0x5b86ad), hex(0xf2f6fa), hex(0xbfeaff)
			g.box(dark, 2.3*p.stride, -2.6, 3.4, 2.8, 0, 3)
			g.box(dark, -2.3*p.stride, 2.6, 3.4, 2.8, 0, 3)
			g.ball(coat, 0, 0, 6.4+b, 6, 6.2, 5)
			g.cone(fur, 0, 0, 5.6, 6, 2.4+b, 4+b)
			g.cone(a, 0, 0, 6.2, 6.4, 4+b, 5.4+b)
			g.cone(a, 0, 0, 5, 4.4, 8.6+b, 11.4+b) // a scarf
			g.box(d, -5.6-p.bob, 1, 3.6, 2.4, 6+b, 10.4+b)
			g.ball(fur, -0.2, 0, 13+b, 4, 4, 3.2) // a hood of fur
			g.ball(skin, 1.8, 0, 12.6+b, 2.5, 2.6, 2.2)
			g.box(dark, 4, -1.1, 0.9, 0.9, 12.4+b, 13.8+b)
			g.box(dark, 4, 1.1, 0.9, 0.9, 12.4+b, 13.8+b)
			// It goes from over the head out ahead.
			x, z := -2.6+10.6*p.strike, 21.4+b-8*p.strike
			for _, k := range []float64{-1, 1} {
				for i := range 5 {
					t := float64(i) / 4
					c := coat.mul(0.85)
					if i > 2 {
						c = a // mittens
					}
					g.ball(c, (x-1)*t, k*(5.6-1.4*t), 8+b+(z-9-b)*t, 1.3, 1.2, 1.4)
				}
			}
			g.ball(ice, x, 0, z, 4.6, 5, 4.4)
			g.ball(hex(0xffffff), x+1, -1.8, z+2.4, 1.8, 1.8, 1.8)
			g.box(ice.mul(0.82), x-1, 3, 4, 3, z-2, z+1)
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
		brass, copper := hex(0xd0a24a), hex(0xb8683c)
		// A locomotive: long and low, with wheels for feet.
		out = append(out, animated("kettle"+s.suffix, 26, 28, func(g *grid, p pose) {
			b, iron := p.bob*0.6, hex(0x4a505c)
			x0 := 2 * p.strike // it butts with the whole of itself
			for _, k := range []float64{-1, 1} {
				for i, x := range []float64{-7, 0.5} {
					r := 4.2 - 0.8*float64(i)
					g.fill(d, func(px, py, z float64) bool {
						return math.Abs(py-6.4*k) <= 1.2 && math.Hypot(px-x-x0, z-r) <= r
					})
					g.box(brass, x+x0, 7.4*k, 1.6, 1.6, r-1, r+1)
				}
				t := 1.6 * p.stride * k // the rod that turns them
				g.box(steel, -3+x0+t, 8.4*k, 9, 1.2, 3.4+t*0.5, 4.8+t*0.5)
			}
			g.box(iron, -1.5+x0, 0, 19, 7, 4, 6.4+b)
			g.fill(iron.mul(1.25), func(px, py, z float64) bool { // the boiler
				return px > -5+x0 && px < 8+x0 && math.Hypot(py, z-9.8-b) <= 4
			})
			for _, x := range []float64{-2.5, 2.5, 7.5} {
				g.fill(brass, func(px, py, z float64) bool {
					return math.Abs(px-x-x0) <= 0.7 && math.Hypot(py, z-9.8-b) <= 4.5
				})
			}
			g.fill(dark, func(px, py, z float64) bool { // its face, with a fire behind
				return math.Abs(px-8.6-x0) <= 0.6 && math.Hypot(py, z-9.8-b) <= 3.4
			})
			for _, y := range []float64{-1.8, 1.8} {
				g.box(glow, 9.6+x0, y, 1, 1.6, 10+b, 12+b)
			}
			g.box(fire, 9.6+x0, 0, 1, 3.6, 7+b, 8+b)
			for i := range 4 { // the cowcatcher
				t := float64(i)
				g.box(a, 8.6+x0+t*0.9, 0, 1.2, 11-t*2, 0.5, 5.6-t*1.2)
			}
			g.cone(iron, 5+x0, 0, 1.6, 1.6, 13+b, 20+b) // the funnel
			g.cone(a, 5+x0, 0, 2, 5.6, 19+b, 25+b)
			g.cone(dark, 5+x0, 0, 4, 4, 24+b, 25+b)
			g.ball(brass, -0.5+x0, 0, 14+b, 2, 2, 2)
			g.box(d, -8+x0, 0, 7, 9, 5+b, 8+b) // coal, where others have a cab
			g.box(a, -8+x0, 0, 8.4, 10.6, 7+b, 9+b)
			g.ball(hex(0x2a2320), -8+x0, 0, 9+b, 3.4, 4.2, 2)
			if p.strike > 0.5 {
				g.ball(bone, 5+x0, 0, 26+b, 3, 3, 1.8)
			}
		}))
		// Six bent legs around a gun longer than all the rest.
		out = append(out, animated("rivet"+s.suffix, 26, 23, func(g *grid, p pose) {
			b := p.bob
			for _, k := range []float64{-1, 1} {
				for i := range 3 {
					t := (0.55 + 0.52*float64(i)) * k // from ahead to behind
					step := p.stride * k * float64(1-2*(i%2))
					sin, cos := math.Sincos(t + 0.16*step)
					for j := range 13 {
						u := float64(j) / 12
						r := 3 + 8.6*u
						z := 6 + b*(1-u) + 5*math.Sin(u*math.Pi*0.9)*(1-0.25*u) - 5.4*u*u
						c := copper
						if j > 8 {
							c = dark
						} else if j == 5 || j == 6 {
							c = a // the knees
						}
						g.box(c, r*cos-1, r*sin, 1.9, 1.9, max(0, z-0.9), z+0.9)
					}
				}
			}
			g.ball(brass, -1.5, 0, 8+b, 4.4, 4.4, 3)
			g.cone(a, -1.5, 0, 3.8, 3, 10+b, 13+b)
			back := -3.5 * p.strike * p.strike
			g.fill(steel.mul(0.9), func(x, y, z float64) bool { // the barrel
				return x > -2+back && x < 11.5+back && math.Hypot(y, z-15-b) <= 1.7
			})
			g.fill(brass, func(x, y, z float64) bool {
				return math.Abs(x-4.5-back) <= 1 && math.Hypot(y, z-15-b) <= 2.5
			})
			g.fill(dark, func(x, y, z float64) bool {
				return x > 10+back && x < 12+back && math.Hypot(y, z-15-b) <= 2.4
			})
			g.fill(d, func(x, y, z float64) bool { // a drum of rivets
				return x > -4.5+back && x < 0.5+back && math.Hypot(y, z-15-b) <= 4.4
			})
			g.fill(a, func(x, y, z float64) bool {
				return x > -2.8+back && x < -1.2+back && math.Hypot(y, z-15-b) <= 5
			})
			g.box(glow, 1.4+back, -2.6, 1.4, 1.4, 16+b, 17.4+b) // an eye on each side of it
			g.box(glow, 1.4+back, 2.6, 1.4, 1.4, 16+b, 17.4+b)
			if p.strike > 0.2 && p.strike < 0.5 {
				g.ball(fire, 12, 0, 15+b, 1.4, 2.6, 2.6)
			}
		}))
		// A balloon with a basket hung well under it, off the ground.
		out = append(out, animated("gimbal"+s.suffix, 26, 30, func(g *grid, p pose) {
			b := 1.4 * p.bob
			tip := 1.6*math.Abs(p.stride) + 2.4*p.strike // leaning into it
			top, cloth := 21.6+b, hex(0xf1e6cc)
			at := func(x, y, z float64) float64 {
				x = (x - tip*0.4) / 11
				r := 1 - x*x
				if r <= 0 {
					return 9
				}
				return math.Hypot(y, z-top) / (5.9 * math.Pow(r, 0.42))
			}
			g.fill(cloth, func(x, y, z float64) bool { return at(x, y, z) <= 1 })
			g.fill(a, func(x, y, z float64) bool { // in stripes from end to end
				return at(x, y, z) <= 1 && int(math.Floor((math.Atan2(y, z-top)+math.Pi)/(math.Pi/5)))%2 == 0
			})
			g.fill(brass, func(x, y, z float64) bool { return at(x, y, z) <= 1 && math.Abs(x-tip*0.4) < 0.8 })
			g.box(d, -10, 0, 4.4, 1.2, top-5.5, top+5.5) // the fins
			g.box(d, -10, 0, 4.4, 11, top-0.6, top+0.6)
			for _, y := range []float64{-2.2, 2.2} {
				for _, x := range []float64{-2.4, 2.8} {
					g.box(dark, x+tip*0.2, y, 0.9, 0.9, 9+b, 17+b)
				}
			}
			g.box(wood, 0.2, 0, 8.4, 5.6, 5+b, 9+b)
			g.box(d, 0.2, 0, 9, 6.2, 8+b, 9.4+b)
			g.box(copper, -5, 0, 2.4, 2.4, 6+b, 8+b) // the engine and its screw
			if p.stride == 0 {
				g.box(steel, -6.8, 0, 1, 8, 6.4+b, 7.6+b)
			} else {
				g.box(steel, -6.8, 0, 1, 1.2, 3+b, 11+b)
			}
			g.ball(skin, 1.4, 0, 11+b, 1.9, 1.9, 1.9) // somebody at the helm
			g.box(brass, 3, 0, 1, 3.4, 11+b, 12.2+b)
			g.box(dark, 1, 0, 3, 3.6, 12.4+b, 13.4+b)
			g.box(steel, 4.6+5*p.strike, 2.2, 5, 1.2, 8+b, 9.2+b) // a spanner over the side
			g.box(steel, 7+5*p.strike, 2.2, 1.4, 3, 7.6+b, 9.6+b)
		}))
		out = append(out, animated("automaton"+s.suffix, 26, 24, func(g *grid, p pose) {
			b := p.bob * 0.7
			g.box(dark, 2.4*p.stride, -3, 4.6, 3.8, 0, 2)
			g.box(dark, -2.4*p.stride, 3, 4.6, 3.8, 0, 2)
			g.box(steel, 2*p.stride, -3, 2, 2, 2, 7)
			g.box(steel, -2*p.stride, 3, 2, 2, 2, 7)
			g.cone(copper, 0, 0, 4.6, 6, 6+b, 11+b)
			g.cone(brass, 0, 0, 6, 5, 11+b, 16+b)
			g.cone(a, 0, 0, 6.3, 6.3, 10.4+b, 12.2+b)
			g.fill(dark, func(x, y, z float64) bool { return x > 4.6 && x < 6 && math.Hypot(y, z-14-b) < 2 })
			g.box(fire, 6, 0, 1, 1.6, 13.4+b, 14.6+b)
			g.cone(a, 0.5, 0, 3.2, 2, 16+b, 20+b)
			g.box(glow, 3.2, -1.1, 1, 1, 17+b, 18.2+b)
			g.box(glow, 3.2, 1.1, 1, 1, 17+b, 18.2+b)
			g.cone(dark, -4, 0, 1.2, 1.6, 15+b, 22+b) // a pipe at its back
			g.box(steel, 0, -6.6, 2, 2, 10+b, 15+b)
			g.box(steel, 0, 6.6, 2, 2, 10+b, 15+b)
			g.ball(copper, 1.5+6*p.strike-1.5*p.stride, -7.6, 7+b+3*p.strike, 3, 2.6, 3)
			g.ball(copper, 1.5+1.5*p.stride, 7.6, 7+b, 3, 2.6, 3)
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
		// Wide in its robe under a tall hood, with a staff that glows green.
		out = append(out, animated("priest"+s.suffix, 26, 20, func(g *grid, p pose) {
			b := p.bob * 0.7
			white, green := hex(0xf4efe0), hex(0x7ee0a0)
			g.cone(white, 0, 0, 5, 3, 0, 9+b)
			g.cone(a, 0, 0, 5.2, 4.9, 0, 2)
			g.box(d, 3.4, 0, 2.4, 2.2, 1, 9+b)
			g.cone(a, 0, 0, 3.7, 2.6, 7+b, 10+b)
			g.ball(white, 0, 0, 11.5+b, 2.9, 2.9, 2.7)
			g.box(skin, 2.4, 0, 1.6, 2.4, 10+b, 12.4+b)
			g.cone(white, -0.6, 0, 2.2, 0.5, 13+b, 17+b)
			g.box(wood, 3.4+2*p.strike, -4.8, 1.4, 1.4, 0, 14+b)
			g.ball(green, 3.4+2*p.strike, -4.8, 15.5+b, 1.9, 1.9, 1.9)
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
	// What heroes ride: a strider, a long lizard with a saddle in its side's
	// colour. Whoever sits on it is drawn from the saddle up.
	for _, s := range sides {
		out = append(out, animated("strider"+s.suffix, 26, 16, func(g *grid, p pose) {
			b := p.bob
			hide, belly := hex(0xeadfc6), hex(0xb0583a)
			for _, k := range []float64{-1, 1} { // legs, the far pair the other way about
				for _, x := range []float64{-4.5, 5} {
					way := p.stride * k
					if x < 0 {
						way = -way
					}
					g.box(hide.mul(0.75), x+2.6*way, 5*k, 2.4, 2.2, 0, 3.4)
					g.box(hide.mul(0.85), x+1.2*way, 4.4*k, 3, 2.4, 3, 6+b)
					g.box(belly, x+1+2.6*way, 5*k, 3.6, 2.6, 0, 1)
				}
			}
			for i := range 6 { // the tail, swinging as it goes
				t := float64(i) / 5
				g.ball(hide.mul(0.95), -7-5*t, 2.2*p.stride*t, 6+b-1.5*t, 2.2-1*t, 2.3-1.4*t, 2-0.9*t)
			}
			g.ball(belly, 0, 0, 5+b, 7.4, 3.6, 2.4)
			g.ball(hide, -0.5, 0, 6.4+b, 8.2, 4.2, 2.6)
			g.box(hide, 7.6, 0, 4, 3.4, 6.4+b, 10+b) // neck and head
			g.ball(hide.mul(1.1), 9.8, 0, 10.4+b, 3, 2.4, 2.2)
			g.box(belly, 11.8, 0, 1.6, 2.6, 9+b, 10+b)
			for _, k := range []float64{-1, 1} {
				g.box(dark, 10.4, 2.2*k, 1.4, 1, 11+b, 12+b)
			}
			for i := range 3 { // a crest
				g.box(belly, 8.4-1.6*float64(i), 0, 1.4, 1, 11.6+b-float64(i), 14+b-float64(i))
			}
			g.box(s.deep, -0.5, 0, 7.4, 9.4, 5+b, 8+b)
			g.box(s.main, -0.5, 0, 6, 8.6, 8+b, 9.4+b)
			g.box(s.main, -3.6, 0, 1.6, 6.4, 9+b, 10.6+b)
			g.box(s.main, 7.6, 0, 1.4, 4.4, 7+b, 8.4+b) // the collar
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
		brass, copper := hex(0xd0a24a), hex(0xb8683c)
		out = append(out, still("popgun"+s.suffix, n, 28, func(g *grid) {
			for i := range 3 {
				t := float64(i)*math.Pi*2/3 + 0.5
				for k := range 6 {
					r := 10 - float64(k)*1.5
					g.box(dark, r*math.Cos(t), r*math.Sin(t), 2.8, 2.8, float64(k)*1.6, float64(k)*1.6+2.6)
				}
			}
			g.cone(d, 0, 0, 5, 5, 8, 11)
			g.ball(a, 0, 0, 16, 7, 7, 6)
			g.cone(brass, 0, 0, 7.4, 7.4, 15, 16.6)
			for i := range 4 { // a mouth every way: it never turns
				t := float64(i)*math.Pi/2 + 0.3
				for k := range 5 {
					r := 6 + float64(k)*1.5
					g.box(copper, r*math.Cos(t), r*math.Sin(t), 3, 3, 16.6, 19.6)
				}
				g.box(dark, 13*math.Cos(t), 13*math.Sin(t), 2.6, 2.6, 16.4, 19.8)
			}
			g.cone(brass, 0, 0, 2.4, 0.6, 21, 26)
		}))
		out = append(out, still("pump"+s.suffix, n, 34, func(g *grid) {
			g.cone(dark, 0, 0, 11, 10, 0, 3)
			g.cone(hex(0x7ee0b0), 0, 0, 8, 8, 3, 4) // what it pumps
			g.cone(a, 0, 0, 4.6, 4, 3, 20)
			g.cone(brass, 0, 0, 5.4, 5.4, 9, 11)
			g.cone(brass, 0, 0, 5.2, 5.2, 18, 20)
			g.cone(d, 0, 0, 4.4, 1.2, 20, 26)
			g.box(copper, 7, 0, 8, 3, 13, 16) // the spout
			g.box(copper, 10, 0, 3, 3, 10, 14)
			for k := range 9 { // the handle
				t := float64(k)
				g.box(dark, -3-t*1.3, 0, 2.4, 2.4, 22-t*0.5, 24.4-t*0.5)
			}
			g.ball(a.mul(1.1), -15, 0, 18.6, 2.4, 2.4, 2.4)
			g.box(hex(0xe8fff0), 0, 4.6, 6, 1.6, 13.4, 15) // a cross on each side
			g.box(hex(0xe8fff0), 0, 4.6, 1.8, 1.6, 11.4, 17)
			g.box(hex(0xe8fff0), 0, -4.6, 6, 1.6, 13.4, 15)
			g.box(hex(0xe8fff0), 0, -4.6, 1.8, 1.6, 11.4, 17)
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
	brass, copper, iron := hex(0xd0a24a), hex(0xb8683c), hex(0x4c5058)
	// The cannon, nobody's and each side's. It points along x.
	for _, s := range []struct {
		suffix string
		band   rgb
	}{{"", hex(0xe6dfcc)}, {"_us", sides[0].main}, {"_them", sides[1].main}} {
		out = append(out, still("cannon"+s.suffix, n, 46, func(g *grid) {
			g.cone(iron, 0, 0, 21, 21, 0, 3)
			for i := range 12 { // it stands on a cog
				t := float64(i) * math.Pi / 6
				g.box(iron.mul(1.15), 22.5*math.Cos(t), 22.5*math.Sin(t), 4.4, 4.4, 0, 3)
			}
			g.cone(brass, 0, 0, 16, 15, 3, 6)
			g.cone(s.band, 0, 0, 13.5, 13.5, 6, 8)
			for _, y := range []float64{-9.5, 9.5} { // the cheeks that carry it
				g.fill(copper, func(px, py, pz float64) bool {
					return math.Abs(py-y) < 2 && pz >= 6 && pz < 24 && math.Abs(px+2) < 11-(pz-6)*0.4
				})
				g.fill(brass, func(px, py, pz float64) bool { // a wheel on each
					return math.Abs(py-y*1.3) < 1.4 && math.Hypot(px+2, pz-19) < 5.4
				})
			}
			// The barrel, slanting up, wide at the back.
			const up = 0.42
			sin, cos := math.Sincos(up)
			along := func(px, pz float64) (l, off float64) {
				px, pz = px+2, pz-19
				return px*cos + pz*sin, -px*sin + pz*cos
			}
			tube := func(c rgb, from, to, r0, r1 float64) {
				g.fill(c, func(px, py, pz float64) bool {
					l, off := along(px, pz)
					return l >= from && l <= to && math.Hypot(off, py) <= r0+(r1-r0)*(l-from)/(to-from)
				})
			}
			tube(iron.mul(1.2), -13, 27, 8, 5.6)
			tube(brass, -15, -11, 5, 8.6)
			tube(s.band, -4, 0, 8.4, 8.2)
			tube(brass, 9, 12, 7.8, 7.6)
			tube(brass, 24, 28, 7.4, 7.6)
			tube(dark.mul(0.3), 26, 29, 4.2, 4.2)
		}))
	}
	for _, s := range sides { // a spring that throws heroes: a coil under a plate
		out = append(out, still("spring"+s.suffix, n, 24, func(g *grid) {
			g.cone(iron, 0, 0, 20, 19, 0, 3)
			g.fill(brass, func(x, y, z float64) bool {
				r, t := math.Hypot(x, y), math.Atan2(y, x)/(2*math.Pi)
				if z < 3 || z > 18 || math.Abs(r-11) > 2.2 {
					return false
				}
				turn := (z-3)/5 - t
				return turn-math.Floor(turn) < 0.5
			})
			g.cone(s.deep, 0, 0, 17, 17, 18, 20)
			g.cone(s.main, 0, 0, 16, 15, 20, 22)
			g.fill(hex(0xfff3d0), func(x, y, z float64) bool { // an arrow on it, along x
				return z > 21 && z < 23 && x < 10 && (math.Abs(y) < 2.2 && x > -9 && x < 3 || x >= 2 && math.Abs(y) < 9-(x-2)*1.1)
			})
		}))
	}
	// What stands on the walls of a works: a cog on its edge, a chimney, a
	// boiler.
	out = append(out, still("cog", n, 44, func(g *grid) {
		g.box(iron, 0, 0, 12, 22, 0, 6)
		g.fill(brass, func(x, y, z float64) bool {
			z -= 23
			r, t := math.Hypot(y, z), math.Atan2(y, z)
			edge := 15.5
			if math.Cos(t*10) > 0 {
				edge = 19
			}
			return math.Abs(x) < 2.6 && r < edge && (r < 5.5 || r > 10.5 || math.Abs(math.Sin(t*2)) < 0.42)
		})
		g.fill(copper, func(x, y, z float64) bool { return math.Abs(x) < 5 && math.Hypot(y, z-23) < 3.4 })
	}))
	out = append(out, still("chimney", n, 54, func(g *grid) {
		g.cone(iron, 0, 0, 13, 12, 0, 5)
		g.cone(copper.mul(0.9), 0, 0, 9, 7, 5, 46)
		for _, z := range []float64{13, 26, 39} {
			g.cone(brass, 0, 0, 10-z*0.05, 10-z*0.05, z, z+2.4)
		}
		g.cone(iron, 0, 0, 8.6, 9.6, 46, 52)
		g.cone(dark.mul(0.3), 0, 0, 6.4, 6.4, 50, 53)
	}))
	out = append(out, still("boiler", n, 32, func(g *grid) {
		for _, x := range []float64{-10, 10} {
			g.box(iron, x, 0, 5, 20, 0, 8)
		}
		g.fill(copper, func(x, y, z float64) bool { return math.Abs(x) < 18 && math.Hypot(y, z-15) < 10.5 })
		for _, at := range []float64{-14, 0, 14} {
			g.fill(brass, func(x, y, z float64) bool { return math.Abs(x-at) < 1.6 && math.Hypot(y, z-15) < 11.4 })
		}
		g.cone(iron, 7, 0, 3, 3, 24, 31)
		g.ball(hex(0xf2ead0), -7, 0, 26, 3.4, 3.4, 3)
	}))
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
