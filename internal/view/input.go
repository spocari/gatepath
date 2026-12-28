package view

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// pointer is a finger, or the mouse with its left button down. A press
// belongs to what it started on until it ends, wherever it goes.
type pointer struct {
	id           ebiten.TouchID // mouseID for the mouse
	x0, y0, x, y int            // where it went down and where it is
	ticks        int            // since it went down
	down, up     bool           // went down or came up this tick
	far          float64        // the furthest it has been from where it went down
	use          any            // what took it
}

const mouseID ebiten.TouchID = -1

// tap reports whether the press just ended without having gone anywhere.
func (p *pointer) tap() bool { return p.up && p.far < 12 && p.ticks < 30 }

type input struct {
	pointers []*pointer
	touch    bool // the last press was a finger: show touch controls
	mx, my   int
	back     bool // Escape, or a phone's back button, was just pressed
}

func (in *input) update() {
	keep := in.pointers[:0]
	for _, p := range in.pointers {
		if !p.up {
			keep = append(keep, p)
		}
	}
	in.pointers = keep
	for _, p := range in.pointers {
		p.down = false
		p.ticks++
		if p.id == mouseID {
			p.x, p.y = ebiten.CursorPosition()
			p.up = !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
		} else if inpututil.IsTouchJustReleased(p.id) {
			p.up = true // its place is the last known one
		} else {
			p.x, p.y = ebiten.TouchPosition(p.id)
		}
		p.far = max(p.far, math.Hypot(float64(p.x-p.x0), float64(p.y-p.y0)))
	}
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		x, y := ebiten.TouchPosition(id)
		in.pointers = append(in.pointers, &pointer{id: id, x0: x, y0: y, x: x, y: y, down: true})
		in.touch = true
	}
	x, y := ebiten.CursorPosition()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		in.pointers = append(in.pointers, &pointer{id: mouseID, x0: x, y0: y, x: x, y: y, down: true})
		in.touch = false
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) {
		in.touch = false
	}
	in.mx, in.my = x, y
	if in.touch { // so nothing stays lit up under a finger that has left
		in.mx, in.my = -1, -1
		if len(in.pointers) > 0 {
			in.mx, in.my = in.pointers[0].x, in.pointers[0].y
		}
	}
}

// cancel forgets every press, when the screen changes under them.
func (in *input) cancel() { in.pointers = nil }

func key(k ebiten.Key) bool { return inpututil.IsKeyJustPressed(k) }
