package main

import (
	"math"
	"strings"
	"testing"

	"gatepath/internal/data"
)

// pixels is a frame as the game shows it: seen from above at a slant, turned
// by angle. The key is the place on the screen.
func pixels(g *grid, angle float64) map[[2]int]rgb {
	const squash = 0.82 // near enough what internal/view does
	out := map[[2]int]rgb{}
	sin, cos := math.Sincos(angle)
	m := float64(g.n) / 2
	for z := range g.h { // higher ones cover lower ones
		for sy := range 3 * g.n {
			for sx := range 2 * g.n {
				x, y := float64(sx)-2*m, (float64(sy)-3*m)/squash+float64(z)
				if c := g.at(int(math.Floor(x*cos+y*sin+m)), int(math.Floor(-x*sin+y*cos+m)), z); c != nil {
					out[[2]int{sx, sy}] = *c
				}
			}
		}
	}
	return out
}

var angles = []float64{math.Pi / 2, 0, -math.Pi / 2, math.Pi * 0.8}

func heroModels(t *testing.T, suffix string) map[string]*grid {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*grid{}
	for _, s := range units() {
		for _, h := range set.Heroes {
			if s.name == h.Model+suffix {
				out[h.ID] = s.anims[0].frames[0]
			}
		}
	}
	if len(out) != len(set.Heroes) {
		t.Fatalf("%d models for %d heroes", len(out), len(set.Heroes))
	}
	return out
}

// Every hero has an outline of its own: in black, from any side, no two
// cover each other by more than this. Colours and faces don't help in a fight.
func TestOutlines(t *testing.T) {
	const most = 0.72
	ms := heroModels(t, "_us")
	seen := map[string][]map[[2]int]rgb{}
	for id, g := range ms {
		for _, a := range angles {
			seen[id] = append(seen[id], pixels(g, a))
		}
	}
	for a := range ms {
		for b := range ms {
			if a >= b {
				continue
			}
			sum := 0.0
			for i := range angles {
				p, q, both := seen[a][i], seen[b][i], 0
				for k := range p {
					if _, ok := q[k]; ok {
						both++
					}
				}
				sum += float64(both) / float64(len(p)+len(q)-both)
			}
			if sum /= float64(len(angles)); sum > most {
				t.Errorf("%s and %s look alike: their outlines share %.0f%%", a, b, 100*sum)
			} else if testing.Verbose() && sum > 0.6 {
				t.Logf("%s and %s share %.0f%%", a, b, 100*sum)
			}
		}
	}
}

// Whose side a hero is on shows from everywhere.
func TestSidesShow(t *testing.T) {
	const least = 0.11
	us, them := heroModels(t, "_us"), heroModels(t, "_them")
	for id := range us {
		low := 1.0
		for _, a := range angles {
			p, q, n := pixels(us[id], a), pixels(them[id], a), 0
			for k, c := range p {
				if q[k] != c {
					n++
				}
			}
			low = min(low, float64(n)/float64(len(p)))
		}
		if low < least {
			t.Errorf("%s: only %.0f%% of it is in its side's colour from one side", id, 100*low)
		}
		t.Logf("%s: %.0f%%", id, 100*low)
	}
}

// No model is cut off by the edge of its frames.
func TestModelsFit(t *testing.T) {
	for _, s := range units() {
		if strings.HasPrefix(s.name, "ram") || strings.HasPrefix(s.name, "blade") || strings.HasPrefix(s.name, "sling") {
			continue // creeps, whose weapons may
		}
		for _, a := range s.anims {
			for i, g := range a.frames {
				n := 0
				for y := range g.n {
					for x := range g.n {
						if g.at(x, y, g.h-1) != nil {
							n++
						}
					}
				}
				if n > 12 {
					t.Errorf("%s, %s %d: %d voxels at the very top", s.name, a.name, i, n)
				}
			}
		}
	}
}
