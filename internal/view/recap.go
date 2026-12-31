package view

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// The recap is the scoreboard's third side: what the player last died of, a
// bar for each blow.

// blowIcons are the icons of blows that no ability dealt.
var blowIcons = map[int]string{sim.BlowBasic: "sword", sim.BlowThorns: "b-thorns", sim.BlowMap: "map"}

var blowNames = map[int]string{sim.BlowBasic: "basic attack", sim.BlowThorns: "damage sent back", sim.BlowMap: "the map"}

// ofUnit is the icon of a kind of unit that isn't a hero.
func (ic *icons) ofUnit(u *data.Unit) string {
	switch {
	case ic.src[u.ID] != nil:
		return u.ID
	case u.Kind == "creep":
		return "helmet"
	}
	return "tower"
}

// blow says how to show one: who dealt it, with what, and both in words.
func (m *matchScene) blow(b *proto.Blow) (who, how sign, words string) {
	c := m.c
	name := ""
	how = sign{icon: "burst"}
	hero := uint8(255)
	switch {
	case b.Seat >= 0:
		s := &c.Welcome.Seats[b.Seat]
		who, name, hero = m.emblem(s), s.Name, uint8(s.Hero)
	case b.Unit >= 0:
		u := &c.Set.Units[b.Unit]
		who, name = sign{icon: m.a.icons.ofUnit(u), col: &themCol}, u.ID
	}
	what := blowNames[b.How]
	if i := blowIcons[b.How]; i != "" {
		how.icon = i
	} else if b.How >= 0 && b.How < 255 {
		if a := m.ability(hero, uint8(b.How)); a != nil {
			how.icon, what = m.a.icons.ofAbility(a), a.Name
		}
	}
	if name != "" {
		what = name + ": " + what
	}
	return who, how, fmt.Sprintf("%s, %d", what, b.Damage)
}

// recapTitle is the damage of all blows and how long they took.
func recapTitle(r *proto.Recap) string {
	sum := 0
	for _, b := range r.Blows {
		sum += b.Damage
	}
	return fmt.Sprintf("%d in %.1fs", sum, r.Span)
}

// buildRecap puts the bars side by side, the killing blow last. All are
// measured against the hardest.
func (h *hud) buildRecap(e *ui.Element, w int) {
	m, r := h.m, h.m.c.Recap
	const tall, gap = 110, 4
	zoom := 1.0
	if w >= 460 {
		zoom = 2
	}
	line := int(20 * zoom) // of icons
	if r == nil || len(r.Blows) == 0 {
		x := ui.New("div")
		x.SetStyle("height", px(tall))
		x.Attrs = map[string]string{"data-blow": "none", "data-hint": "You haven't died yet"}
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			m.a.icons.draw(dst, "skull", float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 3, look{faint: 0.7})
		}
		e.Append(x)
		return
	}
	title := ui.New("div")
	title.SetStyle("height", px(30))
	title.Paint = func(dst *ebiten.Image, b image.Rectangle) {
		m.a.icons.signs(dst, []sign{{text: recapTitle(r)}}, float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, 2, 0)
	}
	e.Append(title)
	most := 1
	for _, b := range r.Blows {
		most = max(most, b.Damage)
	}
	row := ui.New("div", "blows")
	for i := range r.Blows {
		b := &r.Blows[i]
		who, how, words := m.blow(b)
		col := spellCol
		if b.How == sim.BlowBasic {
			col = basicCol
		}
		x := ui.New("div", "blow")
		x.SetStyle("width", px((w-gap*(proto.MaxBlows-1))/proto.MaxBlows))
		x.SetStyle("height", px(16+tall+2*line))
		x.Attrs = map[string]string{"data-blow": fmt.Sprint(i), "data-hint": words}
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			mid, base := float64(r.Min.X+r.Max.X)/2, r.Min.Y+16+tall
			high := max(2, tall*b.Damage/most)
			wide := min(24, r.Dx()-8)
			vector.FillRect(dst, float32(int(mid)-wide/2), float32(base-high), float32(wide), float32(high), col, false)
			vector.FillRect(dst, float32(r.Min.X), float32(base), float32(r.Dx()), 1, color.RGBA{70, 83, 106, 255}, false)
			label(dst, fmt.Sprint(b.Damage), mid, float64(base-high-14), 1, color.NRGBA{255, 246, 220, 255})
			for j, s := range []sign{how, who} {
				if s.icon != "" {
					m.a.icons.draw(dst, s.icon, mid, float64(base)+2+float64(line)*(float64(j)+0.5), zoom, look{col: s.col})
				}
			}
		}
		row.Append(x)
	}
	e.Append(row)
}
