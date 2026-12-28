package view

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/spocari/ui"
)

// Buttons are icons. What one does is written out only on asking: with the
// mouse on it, or while a finger rests on it, which then doesn't press it.

// actCSS is the look of buttons and of their hints.
const actCSS = `
.pair { display: flex; gap: 6px; }
.act { background: #232c3a; border: 1px solid #46536a; height: 46px; }
.act:hover { background: #31405a; }
.act.main { background: #2b4a7a; border: 1px solid #4aa3ff; }
.act.main:hover { background: #38609c; }
.act.done { background: #1f5a38; border: 1px solid #6ee290; }
#hint { position: absolute; background: #0c0f14f4; border: 1px solid #6d7f99; padding: 5px 8px; color: #f6efd9; pointer-events: none; }
`

// painted is a Paint hook that puts an icon in an element's middle.
func (a *App) painted(name string, zoom float64, col *color.RGBA) func(*ebiten.Image, image.Rectangle) {
	return func(dst *ebiten.Image, r image.Rectangle) {
		a.icons.draw(dst, name, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, zoom, look{col: col})
	}
}

// button makes a button. A class of "main" makes it stand out.
func (a *App) button(icon, act, class, hint string, wide int) *ui.Element {
	e := ui.New("div", "act")
	e.SetClass(class, class != "")
	e.Attrs = map[string]string{"data-act": act, "data-hint": hint}
	e.SetStyle("width", px(wide))
	e.Paint = a.painted(icon, 2, nil)
	return e
}

// held reports whether a finger has rested where it is to read, not to press.
func held(p *pointer) bool { return p.id != mouseID && p.ticks >= 24 }

// hint shows what the thing under the mouse or a resting finger is called.
func (a *App) hint(doc *ui.Document) {
	h := doc.ByID("hint")
	var on *ui.Element
	if a.in.touch {
		for _, p := range a.in.pointers {
			if e, ok := p.use.(*ui.Element); ok && e != nil && held(p) && p.far < 14 {
				on = e.Closest("data-hint")
			}
		}
	} else if e := doc.Hover(); e != nil {
		on = e.Closest("data-hint")
	}
	if on == nil || on.Attr("data-hint") == "" {
		show(h, false)
		return
	}
	h.Text = on.Attr("data-hint")
	w := ui.TextWidth(h.Text)
	show(h, true)
	h.SetStyle("left", px(max(4, min(a.w-w-22, (on.Rect.Min.X+on.Rect.Max.X-w)/2-9))))
	y := on.Rect.Min.Y - 30
	if y < a.top+2 {
		y = on.Rect.Max.Y + 6
	}
	h.SetStyle("top", px(y))
}
