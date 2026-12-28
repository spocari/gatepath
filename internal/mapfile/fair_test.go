package mapfile_test

import (
	"math/rand/v2"
	"testing"

	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/maps"
)

// Team 1 finds the way team 0 would, turned half around: neither side of
// the map walks better than the other.
func TestBothTeamsWalkAlike(t *testing.T) {
	m, _, err := mapfile.Load(maps.FS, maps.Default)
	if err != nil {
		t.Fatal(err)
	}
	g, err := m.Grid()
	if err != nil {
		t.Fatal(err)
	}
	turn := func(v nav.Vec) nav.Vec { return nav.Vec{X: float64(g.W) - v.X, Y: float64(g.H) - v.Y} }
	r := rand.New(rand.NewPCG(1, 2))
	spot := func() nav.Vec {
		return g.Nearest(0, nav.Vec{X: r.Float64() * float64(g.W), Y: r.Float64() * float64(g.H)})
	}
	for range 1500 {
		a, b := spot(), spot()
		if a.X == float64(int(a.X))+0.5 || b.X == float64(int(b.X))+0.5 {
			continue // moved to a tile's middle, where the nearest isn't settled
		}
		p, q := g.Path(0, a, b), g.Path(1, turn(a), turn(b))
		if len(p) != len(q) {
			t.Fatalf("%v to %v: %d corners and %d", a, b, len(p), len(q))
		}
		for i := range p {
			if turn(q[i]).Dist(p[i]) > 1e-6 {
				t.Fatalf("%v to %v: corner %d at %v and %v", a, b, i, p[i], turn(q[i]))
			}
		}
	}
}
