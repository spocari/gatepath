package view

import (
	"math"
	"testing"

	"gatepath/internal/nav"
)

func TestCameraThereAndBack(t *testing.T) {
	for turns := range 4 {
		c := camera{mw: 32, mh: 80, turns: turns, at: nav.Vec{X: 10, Y: 20}}
		c.fit(390, 844)
		for _, p := range []nav.Vec{{X: 1, Y: 2}, {X: 31, Y: 79}, {X: 16, Y: 40}} {
			x, y := c.screen(p, 0)
			q := c.unturn(c.turn(p))
			if q.Dist(p) > 1e-9 {
				t.Errorf("turns %d: %v came back as %v", turns, p, q)
			}
			// place rounds to a pixel
			if q := c.place(int(math.Round(x)), int(math.Round(y))); q.Dist(p) > 0.06 {
				t.Errorf("turns %d: %v is at %v,%v which is %v", turns, p, x, y, q)
			}
		}
		// Up the screen must be the direction that takes a unit up it.
		p := nav.Vec{X: 16, Y: 40}
		_, y0 := c.screen(p, 0)
		_, y1 := c.screen(p.Add(c.dir(0, -1)), 0)
		if y1 >= y0 {
			t.Errorf("turns %d: up is not up", turns)
		}
		// So must a unit's facing.
		a := c.angle(c.dir(1, 0).Angle())
		if math.Abs(math.Remainder(a, 2*math.Pi)) > 1e-9 {
			t.Errorf("turns %d: facing right is drawn at %v", turns, a)
		}
	}
}

func TestEveryScreenSeesAsMuch(t *testing.T) {
	area := func(w, h int) float64 {
		var c camera
		c.fit(w, h)
		return float64(w) / c.tile * float64(h) / (c.tile * squash)
	}
	phone, desk := area(390, 844), area(960, 540)
	if r := phone / desk; r < 0.9 || r > 1.1 {
		t.Errorf("a phone sees %.0f tiles of ground, a desktop %.0f", phone, desk)
	}
}

// A press finds the ground that is drawn there, high or low.
func TestPlaceOnRaisedGround(t *testing.T) {
	hill := func(p nav.Vec) float64 {
		if p.Dist(nav.Vec{X: 20, Y: 30}) < 6 {
			return 1.2
		}
		return 0
	}
	for turns := range 4 {
		c := camera{mw: 40, mh: 60, turns: turns, lift: hill, top: 1.2, at: nav.Vec{X: 20, Y: 25}}
		c.fit(800, 800)
		for _, p := range []nav.Vec{{X: 20, Y: 30}, {X: 23, Y: 31}, {X: 8, Y: 30}, {X: 20, Y: 45}, {X: 31, Y: 18}} {
			x, y := c.screen(p, 0)
			if q := c.place(int(math.Round(x)), int(math.Round(y))); q.Dist(p) > 0.1 {
				t.Errorf("%d turns: pressed on %v, got %v", turns, p, q)
			}
		}
	}
}
