package view

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/proto"
)

// The page before a match, where its players pick their heroes: a clock,
// everyone's seat, the heroes and what the chosen one can do.

const pickCSS = `
#clock { height: 44px; }
#seats { display: flex; gap: 4px; height: 62px; }
.place { background: #141a23; border: 1px solid #2b3442; height: 60px; }
.place.us { background: #1b2a40; border: 1px solid #34537c; }
.place.them { background: #33241c; border: 1px solid #6b4630; }
.place.you { border: 1px solid #ffd666; }
.gap { width: 8px; }
#heroes { display: flex; flex-direction: column; gap: 6px; }
.hero { background: #1a212c; border: 2px solid #2b3442; }
.hero:hover { border: 2px solid #6d7f99; }
.hero.on { border: 2px solid #ffd666; background: #2a3140; }
#about { background: #141a23; padding: 6px 8px; }
#kit { display: flex; gap: 0px; height: 46px; }
.skill { height: 46px; }
.name { color: #f6efd9; }`

// left is how many seconds there are still to pick in.
func (h *home) left() float64 { return max(0, time.Until(h.pickEnds).Seconds()) }

func (h *home) newPick() {
	a := h.a
	h.doc.ByID("clock").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		p := h.last.Pick
		if p == nil {
			return
		}
		x, y := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+18
		a.drawMap(dst, p.Map, float64(r.Min.X)+14, float64(r.Min.Y)+18, 38)
		if p.Offer != nil {
			a.icons.draw(dst, "aram", float64(r.Max.X)-18, float64(r.Min.Y)+18, 2, look{})
		}
		if p.Begun {
			a.icons.signs(dst, []sign{{icon: "play"}, {text: "..."}}, x, y, 2, 0)
			return
		}
		s := h.left()
		col := color.RGBA{255, 236, 190, 255}
		if s <= 5 {
			col = color.RGBA{255, 120, 100, 255}
		}
		a.icons.signs(dst, []sign{{icon: "hourglass"}, {text: fmt.Sprint(int(math.Ceil(s))), col: &col}}, x, y, 2, 0)
		wide := float32(float64(r.Dx()) * min(1, s/a.set.Rules.PickTime))
		vector.FillRect(dst, float32(r.Min.X), float32(r.Max.Y-4), float32(r.Dx()), 3, color.RGBA{38, 46, 60, 255}, false)
		vector.FillRect(dst, float32(r.Min.X), float32(r.Max.Y-4), wide, 3, col, false)
	}
	for _, x := range byRole(a.set) {
		e := ui.New("div", "hero")
		e.Attrs = map[string]string{"data-hero": x.ID, "data-hint": x.Name}
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			box := e.Rect
			t := 0.6
			if h.hero == x.ID {
				t = math.Pi/2 + math.Sin(float64(a.ticks)/60)*0.9
			}
			a.icons.draw(dst, roles[x.Role], float64(box.Min.X)+14, float64(box.Min.Y)+14, 1, look{})
			a.models.show(dst, x.Model+"_us", float64(box.Min.X+box.Max.X)/2, float64(box.Max.Y)-0.23*float64(box.Dy()), t, min(2.4, float64(box.Dy())*0.024))
		}
		h.cards = append(h.cards, e)
	}
}

// byRole lists the heroes so that in rows of three each role has a column.
func byRole(set *data.Set) []*data.Hero {
	var out []*data.Hero
	for n := 0; len(out) < len(set.Heroes); n++ {
		for _, role := range []string{"tank", "damage", "support"} {
			k := 0
			for i := range set.Heroes {
				if x := &set.Heroes[i]; x.Role == role {
					if k == n {
						out = append(out, x)
					}
					k++
				}
			}
		}
	}
	return out
}

// dealt are the heroes to pick from: all, or in ARAM the player's few.
func (h *home) dealt() []*ui.Element {
	if h.last.Pick.Offer == nil {
		return h.cards
	}
	var out []*ui.Element
	for _, c := range h.cards { // by role, as ever
		if slices.Contains(h.last.Pick.Offer, c.Attr("data-hero")) {
			out = append(out, c)
		}
	}
	return out
}

// layCards puts the heroes in rows.
func (h *home) layCards(w int) {
	cards, per, rest, most := h.dealt(), 3, 300, 104
	if h.last.Pick.Offer != nil { // room for them to be larger
		most = 150
	}
	if h.flat() { // two of each role side by side
		per, rest = min(6, len(cards)), 260
	}
	if h.skill >= 0 { // what it does takes some lines
		rest += 62
	}
	// As high as leaves room for all the rest.
	rows := (len(cards) + per - 1) / per
	high := min(most, max(44, (h.a.h-h.a.top-h.a.bottom-rest)/rows-6))
	e := h.doc.ByID("heroes")
	if k := fmt.Sprint(per, h.last.Pick.Offer); e.Attr("data-per") != k {
		e.Clear()
		e.Attrs = map[string]string{"data-per": k}
		for i := 0; i < len(cards); i += per {
			r := ui.New("div", "pair")
			r.Append(cards[i:min(i+per, len(cards))]...)
			e.Append(r)
		}
	}
	for _, c := range cards {
		c.SetStyle("width", px((w-6*(per-1))/per))
		c.SetStyle("height", px(high))
		c.SetClass("on", c.Attr("data-hero") == h.hero)
	}
}

// picked takes in how picking stands now.
func (h *home) picked(p *proto.LobbyPick, began bool) {
	if began && p.Offer != nil && h.own == "" {
		h.own = h.hero
	}
	h.pickEnds = time.Now().Add(time.Duration(p.Left) * time.Millisecond)
	for _, x := range p.Seats {
		if x.You && h.a.set.Hero(x.Hero) >= 0 {
			if h.hero != x.Hero {
				h.skill = -1
			}
			h.hero = x.Hero
		}
	}
	if !began {
		return
	}
	h.skill, h.ticked = -1, 5
	h.a.snd.play("quest", 0.9) // they may have been waiting in another window
	if h.bots {
		h.bots = false
		h.ask(proto.LobbyRequest{Type: "ready", Ready: true})
	}
}

// updatePick lays the page out and counts the last seconds down.
func (h *home) updatePick(w int) {
	p := h.last.Pick
	h.layCards(w)
	h.buildAbout()
	h.buildSeats(w)
	h.doc.ByID("clock").Attrs["data-hint"] = "The match starts on " + h.a.mapHint(p.Map)
	if n := int(math.Ceil(h.left())); !p.Begun && n <= h.ticked && n > 0 {
		h.ticked = n - 1
		h.a.snd.play("click", 0.6)
	}
}

// ready reports whether the player has said they are.
func (h *home) ready() bool {
	if h.last.Pick != nil {
		for _, x := range h.last.Pick.Seats {
			if x.You {
				return x.Ready
			}
		}
	}
	return false
}

// cut leaves off what of a name doesn't fit.
func cut(s string, wide int) string {
	r := []rune(s)
	for len(r) > 0 && ui.TextWidth(string(r)) > wide {
		r = r[:len(r)-1]
	}
	return string(r)
}

// buildSeats shows who is in the match: the player's own team on the left
// with what they pick, the others on the right without.
func (h *home) buildSeats(w int) {
	a, p, e := h.a, h.last.Pick, h.doc.ByID("seats")
	k, _ := json.Marshal([]any{p.Team, p.Seats, w})
	if e.Attr("data-for") == string(k) {
		return
	}
	e.Clear()
	e.Attrs = map[string]string{"data-for": string(k)}
	for _, own := range []bool{true, false} {
		for _, s := range p.Seats {
			if (s.Team == p.Team) != own {
				continue
			}
			x := ui.New("div", "place")
			x.SetClass("us", own)
			x.SetClass("them", !own)
			x.SetClass("you", s.You)
			hint := s.Name
			var hero *data.Hero
			if i := a.set.Hero(s.Hero); i >= 0 {
				hero = &a.set.Heroes[i]
				hint += ": " + hero.Name
			}
			if s.Bot {
				hint += " (bot)"
			}
			x.Attrs = map[string]string{"data-hint": hint}
			wide := (w - 8 - 6*4) / 6
			x.SetStyle("width", px(wide))
			name := cut(s.Name, wide-6)
			col, text := usCol, color.NRGBA{140, 196, 255, 255}
			if !own {
				col, text = themCol, color.NRGBA{255, 178, 125, 255}
			}
			x.Paint = func(dst *ebiten.Image, _ image.Rectangle) {
				b := x.Rect
				cx, cy := float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y)+24
				switch {
				case hero != nil:
					a.icons.draw(dst, a.icons.ofHero(hero), cx, cy, 2, look{col: &col})
				case s.Bot:
					a.icons.draw(dst, "robot", cx, cy, 2, look{faint: 0.5})
				default:
					a.icons.draw(dst, "person", cx, cy, 2, look{col: &col, faint: 0.5})
				}
				if hero != nil && s.Bot {
					a.icons.draw(dst, "robot", float64(b.Min.X)+10, float64(b.Min.Y)+10, 1, look{})
				}
				if s.Ready {
					a.icons.draw(dst, "check", float64(b.Max.X)-10, float64(b.Min.Y)+10, 1, look{})
				}
				label(dst, name, cx, float64(b.Max.Y)-14, 1, text)
			}
			e.Append(x)
		}
		if own {
			e.Append(ui.New("div", "gap"))
		}
	}
}

// buildAbout shows what the chosen hero can do: three abilities, then the
// two ultimates to pick from. A tap on one tells more.
func (h *home) buildAbout() {
	a := h.a
	about := h.doc.ByID("about")
	k := fmt.Sprint(h.hero, h.skill, h.width())
	if about.Attr("data-for") == k {
		return
	}
	about.Clear()
	about.Attrs = map[string]string{"data-for": k}
	x := &a.set.Heroes[a.set.Hero(h.hero)]
	five := []*data.Ability{&x.Abilities[0], &x.Abilities[1], &x.Abilities[2], &x.Ultimates[0].Ability, &x.Ultimates[1].Ability}
	kit := ui.New("div", "kit")
	kit.ID = "kit"
	for i, y := range five {
		e := ui.New("div", "skill")
		e.Attrs = map[string]string{"data-skill": fmt.Sprint(i), "data-hint": y.Name}
		e.SetStyle("width", px((h.width()-16)/5))
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
			back := slotCols[min(i, 3)]
			vector.FillCircle(dst, float32(cx), float32(cy), 21, shade(back, 0.6), true)
			edge := shade(back, 1.1)
			if i == h.skill {
				edge = goldCol
			}
			vector.StrokeCircle(dst, float32(cx), float32(cy), 21, 2, edge, true)
			a.icons.draw(dst, a.icons.ofAbility(y), cx, cy, 2, look{})
		}
		kit.Append(e)
	}
	about.Append(kit)
	if h.skill >= 0 {
		n, t := ui.New("div", "name"), ui.New("div", "text")
		n.Text, t.Text = five[h.skill].Name, five[h.skill].Text
		n.SetStyle("text-align", "center")
		about.Append(n, t)
	}
}
