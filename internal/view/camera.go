package view

import (
	"math"

	"gatepath/internal/nav"
)

// squash is how much shorter the ground looks from the front than from
// above: the camera looks down at a slant.
const squash = 0.74

// ground is how many tiles' worth of ground a screen shows, whatever its
// shape, so that no device sees more of a match than another.
const ground = 640

// camera turns places on the map into places on the screen. The map is
// first turned by quarter turns ("view tiles"), then seen from a slant.
type camera struct {
	mw, mh float64 // map size in tiles
	turns  int     // quarter turns clockwise
	w, h   int     // screen
	tile   float64 // pixels to a tile across
	at     nav.Vec // view tile in the middle of the screen
	// lift is how high the ground is drawn at a place, in tiles, and top the
	// most of that. Without one it is flat.
	lift func(nav.Vec) float64
	top  float64
}

func (c *camera) raised(p nav.Vec) float64 {
	if c.lift == nil {
		return 0
	}
	return c.lift(p)
}

// fit picks the tile size for a screen.
func (c *camera) fit(w, h int) {
	c.w, c.h = w, h
	c.tile = max(12, math.Round(math.Sqrt(float64(w*h)/(ground*squash))))
}

// size is the turned map's size.
func (c *camera) size() (w, h float64) {
	if c.turns%2 == 1 {
		return c.mh, c.mw
	}
	return c.mw, c.mh
}

func (c *camera) turn(p nav.Vec) nav.Vec {
	switch c.turns & 3 {
	case 1:
		return nav.Vec{X: c.mh - p.Y, Y: p.X}
	case 2:
		return nav.Vec{X: c.mw - p.X, Y: c.mh - p.Y}
	case 3:
		return nav.Vec{X: p.Y, Y: c.mw - p.X}
	}
	return p
}

func (c *camera) unturn(p nav.Vec) nav.Vec {
	switch c.turns & 3 {
	case 1:
		return nav.Vec{X: p.Y, Y: c.mh - p.X}
	case 2:
		return nav.Vec{X: c.mw - p.X, Y: c.mh - p.Y}
	case 3:
		return nav.Vec{X: c.mw - p.Y, Y: p.X}
	}
	return p
}

// angle turns a direction on the map into one of the view.
func (c *camera) angle(a float64) float64 { return a + float64(c.turns&3)*math.Pi/2 }

// screen is where a place on the map is on the screen, up being height over
// the ground in tiles.
func (c *camera) screen(p nav.Vec, up float64) (x, y float64) {
	return c.view(c.turn(p), up+c.raised(p))
}

func (c *camera) view(v nav.Vec, up float64) (x, y float64) {
	return (v.X-c.at.X)*c.tile + float64(c.w)/2, (v.Y-c.at.Y)*c.tile*squash + float64(c.h)/2 - up*c.tile
}

// place is the ground under a point of the screen.
func (c *camera) place(x, y int) nav.Vec {
	return c.under(nav.Vec{X: (float64(x)-float64(c.w)/2)/c.tile + c.at.X, Y: (float64(y)-float64(c.h)/2)/(c.tile*squash) + c.at.Y})
}

// under is the ground seen where v would be, were it all flat. Higher ground
// is drawn further up, so what is there may lie nearer: look from the top
// down for the first that is as high as it has to be.
func (c *camera) under(v nav.Vec) nav.Vec {
	at := func(up float64) nav.Vec { return c.unturn(nav.Vec{X: v.X, Y: v.Y + up/squash}) }
	for up := c.top; up > 0; up -= 0.05 {
		p := at(up)
		if h := c.raised(p); h >= up {
			if q := at(h); c.raised(q) == h {
				return q
			}
			return p
		}
	}
	return at(0)
}

// dir turns a drag on the screen into a direction on the map.
func (c *camera) dir(dx, dy float64) nav.Vec {
	d := nav.Vec{X: dx, Y: dy / squash}
	o := c.unturn(nav.Vec{})
	return c.unturn(d).Sub(o)
}

// follow looks at a place with some more room ahead of it, the way the
// player's team is going, which is up.
func (c *camera) follow(p nav.Vec, snap bool) {
	v := c.turn(p)
	v.Y -= c.raised(p) / squash
	v.Y -= float64(c.h) / (c.tile * squash) * 0.07
	v = c.inside(v)
	if snap || c.at.Dist(v) > 12 {
		c.at = v
		return
	}
	c.at = c.at.Lerp(v, 0.18)
}

// pan moves the camera by so many pixels of the screen, as far as the map
// goes.
func (c *camera) pan(dx, dy float64) {
	c.at = c.inside(c.at.Add(nav.Vec{X: dx / c.tile, Y: dy / (c.tile * squash)}))
}

// inside is the view tile nearest to v that the camera may look at.
func (c *camera) inside(v nav.Vec) nav.Vec {
	vh := float64(c.h) / (c.tile * squash)
	vw := float64(c.w) / c.tile
	w, h := c.size()
	// Don't look far past the map's edge; a map narrower than the screen
	// stays in the middle.
	hold := func(x, half, size, over float64) float64 {
		if size+2*over <= 2*half {
			return size / 2
		}
		return max(half-over, min(size-half+over, x))
	}
	v.X = hold(v.X, vw/2, w, 1)
	v.Y = hold(v.Y, vh/2, h, 7) // thumbs and buttons cover the bottom
	return v
}
