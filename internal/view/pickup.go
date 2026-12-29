package view

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// Pickups: what lies at the map's spots, and the button that uses the one the
// player holds.

// heldSlot is the held pickup's button, after the four abilities'.
const heldSlot = 4

// pickup is one of them by its index as the server sends it, or nil.
func (m *matchScene) pickup(k uint8) *data.Pickup {
	if int(k) >= len(m.c.Set.Pickups) {
		return nil
	}
	return &m.c.Set.Pickups[k]
}

// carried is the pickup the player can use, or nil.
func (m *matchScene) carried() *data.Pickup {
	if l := m.c.Last(); l != nil && l.Self.Alive {
		return m.pickup(l.Self.Held)
	}
	return nil
}

// lies is what the player's team takes to lie at a spot, or nil.
func (m *matchScene) lies(i int) *data.Pickup {
	if l := m.c.Last(); l != nil && i < len(l.Spots) {
		return m.pickup(l.Spots[i])
	}
	return nil
}

// taking is how much of taking a pickup the player has done, 0 to 1.
func (m *matchScene) taking() float64 {
	if l := m.c.Last(); l != nil && l.Self.Alive {
		return l.Self.Take
	}
	return 0
}

// abil is the ability behind a button. One without anything has no ID.
func (m *matchScene) abil(slot int) *data.Ability {
	if slot != heldSlot {
		return &m.c.Abil.Abilities[slot]
	}
	if p := m.carried(); p != nil {
		return &p.Ability
	}
	return &data.Ability{}
}

func (m *matchScene) drawSpotsFlat(dst *ebiten.Image) {
	r := m.c.Set.Rules.Pickups.Radius
	for i, p := range m.c.Welcome.Map.Pickups {
		at := p.Vec()
		if m.lies(i) == nil {
			m.cam.circle(dst, ring, at, r, fade(goldCol, 0.25))
			continue
		}
		m.cam.circle(dst, disc, at, r, fade(goldCol, 0.16+0.06*math.Sin(float64(m.ticks)/9)))
		m.cam.circle(dst, ring, at, r, fade(goldCol, 0.9))
		if t := m.taking(); t > 0 && m.c.Me().Dist(at) <= r+0.1 { // filling up
			m.cam.circle(dst, disc, at, r*t, fade(goldCol, 0.5))
		}
	}
}

// drawPickup draws what lies at a spot, floating over it.
func (m *matchScene) drawPickup(dst *ebiten.Image, p *data.Pickup, x, y float64) {
	m.a.icons.draw(dst, m.a.icons.ofAbility(&p.Ability), x, y-m.cam.tile*0.7-3*math.Sin(float64(m.ticks)/11), 2, look{})
}

// spotAt is what lies at a point of the screen that the mouse is on or a
// finger rests on, or nil.
func (m *matchScene) spotAt() (p *data.Pickup, x, y int) {
	in := &m.a.in
	x, y = in.mx, in.my
	if in.touch {
		x = -1
		for _, q := range in.pointers {
			if q.use == m && held(q) && q.far < 14 {
				x, y = q.x, q.y
			}
		}
	}
	if x < 0 || m.hud.over(x, y) {
		return nil, 0, 0
	}
	at := m.cam.place(x, y)
	for i, s := range m.c.Welcome.Map.Pickups {
		if at.Dist(s.Vec()) <= m.c.Set.Rules.Pickups.Radius {
			return m.lies(i), x, y
		}
	}
	return nil, 0, 0
}

// laid tells of pickups that have appeared, and took of one that is gone.
func (m *matchScene) laid(e *proto.Event) {
	p := m.pickup(e.Arg)
	if p == nil {
		return
	}
	m.news(sign{icon: "plus", col: &goldCol}, sign{icon: m.a.icons.ofAbility(&p.Ability)})
	for _, s := range m.c.Welcome.Map.Pickups {
		m.fx.ring(s.Vec(), 1.6, goldCol, 0.8, true)
	}
	m.a.snd.play("quest", 0.35)
}

func (m *matchScene) took(e *proto.Event, s *proto.Seat) {
	p := m.pickup(e.Arg)
	if p == nil || s == nil {
		return
	}
	m.fx.ring(e.Pos, 1.4, goldCol, 0.5, true)
	m.fx.burst(e.Pos, 16, 3, goldCol)
	m.news(m.emblem(s), sign{icon: m.a.icons.ofAbility(&p.Ability)})
	if e.Unit == m.me() {
		m.a.snd.play("level", 0.7)
	} else {
		m.a.snd.play("level", 0.4*m.loud(e.Pos))
	}
}

// wardAt is the model of a field that a pickup set down, or "".
func (m *matchScene) wardAt(f *proto.Field) string {
	if f.Slot < sim.HeldSlot {
		return ""
	}
	if int(f.Team) == m.c.Team {
		return "ward_us"
	}
	return "ward_them"
}

// paintHeld is the button of the pickup the player holds.
func (h *hud) paintHeld(dst *ebiten.Image, r image.Rectangle) {
	m := h.m
	p := m.carried()
	if p == nil {
		return
	}
	cx, cy, rad := float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2, float32(r.Dx())/2-2
	edge := goldCol
	if m.aim != nil && m.aim.slot == heldSlot {
		edge = color.RGBA{255, 255, 255, 255}
	}
	vector.FillCircle(dst, cx, cy, rad, color.NRGBA{70, 54, 18, 235}, true)
	vector.StrokeCircle(dst, cx, cy, rad, 2, edge, true)
	zoom := 1.0
	if r.Dx() >= 46 {
		zoom = 2
	}
	m.a.icons.draw(dst, m.a.icons.ofAbility(&p.Ability), float64(cx), float64(cy), zoom, look{})
	if !m.a.in.touch {
		label(dst, "F", float64(r.Min.X)+5, float64(r.Max.Y)-12, 1, color.NRGBA{255, 246, 220, 255})
	}
}

// useHeld casts it at a place.
func (m *matchScene) useHeld(at nav.Vec) {
	p := m.carried()
	if p == nil {
		return
	}
	m.c.Cast(sim.HeldSlot, at, 0)
	if p.Home { // or it would walk right back
		m.order = nav.Order{}
	}
}
