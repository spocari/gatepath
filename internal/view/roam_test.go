package view

import (
	"math"
	"testing"

	"gatepath/internal/nav"
)

func roamer() *matchScene {
	m := &matchScene{a: &App{w: 390, h: 844}, cam: camera{mw: 60, mh: 120, at: nav.Vec{X: 30, Y: 60}}}
	m.cam.fit(390, 844)
	m.roam = roaming{on: true, to: &nav.Vec{X: 30, Y: 60}}
	return m
}

// The ground stays under what drags it, and lets go of the map's edge at
// once however far past it the drag went.
func TestDragGround(t *testing.T) {
	m := roamer()
	p := &pointer{x: 300, y: 400, use: m}
	m.a.in.pointers = []*pointer{p}
	m.roamByHand()
	if m.roam.to == nil {
		t.Error("a press alone moved the camera")
	}
	at := m.cam.place(p.x, p.y)
	p.x, p.y = 250, 460
	m.roamByHand()
	if q := m.cam.place(p.x, p.y); q.Dist(at) > 1e-6 || m.roam.to != nil {
		t.Errorf("%v came to lie under the finger, not %v", q, at)
	}
	p.y += 1e5
	m.roamByHand()
	edge := m.cam.at.Y
	p.y -= 50
	m.roamByHand()
	if m.cam.at.Y <= edge {
		t.Error("stuck at the edge")
	}
	p.up = true
	m.roamByHand()
	if m.roam.drag != nil {
		t.Error("still held")
	}
}

// The stick moves the camera its own way, on every kind of map view.
func TestStickMovesCamera(t *testing.T) {
	for turns := range 4 {
		m := roamer()
		m.cam.turns, m.cam.mh = turns, 60
		m.cam.at = nav.Vec{X: 30, Y: 30}
		m.stick = &pointer{x0: 100, y0: 600, x: 156, y: 600, far: 56, use: m}
		m.a.in.pointers = []*pointer{m.stick}
		for range 15 {
			m.roamByHand()
		}
		if d := m.cam.at.Sub(nav.Vec{X: 30, Y: 30}); math.Abs(d.X-roamSpeed/4.0) > 1e-6 || d.Y != 0 {
			t.Errorf("turns %d: a quarter of a second moved it by %v", turns, d)
		}
	}
}
