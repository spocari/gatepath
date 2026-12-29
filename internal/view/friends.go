package view

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/spocari/ui"

	"gatepath/internal/proto"
)

// Friends have a page of their own. The party, and invitations to one, show
// on the pages it is used from.

const friendsCSS = `
.mate { display: flex; gap: 6px; height: 36px; }
.who { background: #141a23; border: 1px solid #2b3442; height: 34px; }
.who.on { background: #1b2a40; border: 1px solid #34537c; }
.who.asks { border: 1px solid #ffd666; }
.act.low { height: 34px; }
.act.sure { background: #6b2a26; border: 1px solid #ff8f86; }
`

var (
	hereCol = color.RGBA{110, 226, 144, 255}
	awayCol = color.RGBA{120, 130, 146, 255}
)

const lowWide = 46 // of the buttons beside a name

// person is a line about somebody: signs and their name, then buttons. The
// buttons' acts are given the name to go with.
func (h *home) person(e *ui.Element, class, hint, name string, col color.RGBA, ss []sign, bs ...button) {
	a := h.a
	r := ui.New("div", "mate")
	x := ui.New("div", "who")
	x.SetClass(class, class != "")
	x.Attrs = map[string]string{"data-hint": hint}
	wide := h.width() - len(bs)*(lowWide+6)
	x.SetStyle("width", px(wide))
	t := cut(name, wide-16-21*len(ss))
	x.Paint = func(dst *ebiten.Image, b image.Rectangle) {
		a.icons.signs(dst, append(slices.Clip(ss), sign{text: t, col: &col}), float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, 1, 0)
	}
	r.Append(x)
	for _, b := range bs {
		y := a.button(b.icon, b.act+":"+name, b.class, b.hint, lowWide)
		y.SetClass("low", true)
		y.Paint = a.painted(b.icon, 1, nil)
		r.Append(y)
	}
	e.Append(r)
}

// leads reports whether nobody else says where the player goes.
func (h *home) leads() bool {
	return h.last.Party == nil || slices.ContainsFunc(h.last.Party.Members, func(m proto.LobbyPartyMember) bool { return m.You && m.Leader })
}

// buildInvites shows the parties the player is asked to.
func (h *home) buildInvites(e *ui.Element) {
	for _, n := range h.last.Invites {
		h.person(e, "asks", n+" wants you in their party", n, goldCol, []sign{{icon: "party"}},
			button{"check", "accept", "done", "Join the party"}, button{"cross", "decline", "", "Not now"})
	}
}

// buildParty shows who is in the player's party.
func (h *home) buildParty(e *ui.Element) {
	p := h.last.Party
	if p == nil {
		return
	}
	for _, m := range p.Members {
		ss, hint, col := []sign{{icon: "person", col: &usCol}}, m.Name+": in your party", color.RGBA{140, 196, 255, 255}
		if m.Leader {
			ss, hint = append(ss, sign{icon: "crown"}), m.Name+": leads the party"
		}
		if m.Away {
			ss, hint, col = append(ss, sign{icon: "plug"}), m.Name+": connection lost", awayCol
		}
		var bs []button
		switch {
		case m.You:
			bs = append(bs, button{"door", "quit", "", "Leave the party"})
		case h.leads():
			bs = append(bs, button{"cross", "remove", "", "Take out of the party"})
		}
		h.person(e, "on", hint, m.Name, col, ss, bs...)
	}
	for _, n := range p.Invited {
		h.person(e, "", n+": hasn't answered yet", n, awayCol, []sign{{icon: "hourglass"}})
	}
}

// requests is how many requests wait on the friends page.
func (h *home) requests() (n int) {
	for _, f := range h.last.Friends {
		if f.Asks {
			n++
		}
	}
	return n
}

// buildFriends is the friends page: a few at a time, as many as fit.
func (h *home) buildFriends(e *ui.Element, line func(int, string, ...sign), row func(...button)) {
	fs, pt := h.last.Friends, h.last.Party
	bs := []button{{"back", "friends", "", "Back"}, {"befriend", "befriend", "main", "Add a friend by name"}}
	per := h.friendsFit()
	pages := max(1, (len(fs)+per-1)/per)
	h.page = min(h.page, pages-1)
	if pages > 1 {
		bs = append(bs, button{"more", "more", "", "Friends " + strconv.Itoa(h.page+1) + " / " + strconv.Itoa(pages)})
	}
	row(bs...)
	if len(fs) == 0 {
		line(40, "No friends yet: add one by name", sign{icon: "party"}, sign{text: "0"})
	}
	for _, f := range fs[h.page*per : min(len(fs), (h.page+1)*per)] {
		end := button{"cross", "unfriend", "", "End the friendship"}
		if h.sure == f.Name {
			end.class, end.hint = "sure", "Press again to end it"
		}
		switch {
		case f.Asks:
			h.person(e, "asks", f.Name+" wants to be friends", f.Name, goldCol, []sign{{icon: "befriend"}},
				button{"check", "yes", "done", "Be friends"}, button{"cross", "no", "", "No"})
		case f.Asked:
			h.person(e, "", f.Name+": hasn't answered yet", f.Name, awayCol, []sign{{icon: "hourglass"}}, button{"cross", "no", "", "Take it back"})
		case f.Playing:
			h.person(e, "on", f.Name+": in a match", f.Name, hereCol, []sign{{icon: "sword"}}, end)
		case f.Online:
			in := pt != nil && (slices.Contains(pt.Invited, f.Name) ||
				slices.ContainsFunc(pt.Members, func(m proto.LobbyPartyMember) bool { return m.Name == f.Name }))
			if in {
				h.person(e, "on", f.Name+": in your party", f.Name, hereCol, []sign{{icon: "party"}}, end)
				break
			}
			h.person(e, "on", f.Name+": online", f.Name, hereCol, []sign{{icon: "person", col: &hereCol}},
				button{"party", "invite", "main", "Invite to your party"}, end)
		default:
			h.person(e, "", f.Name+": offline", f.Name, awayCol, []sign{{icon: "person", col: &awayCol}}, end)
		}
	}
}

// friendsFit is how many friends there is room for on the screen, with
// invitations and errors below.
func (h *home) friendsFit() int {
	rest := 200 + 42*len(h.last.Invites)
	if h.low(470) { // the title and the foot are gone
		rest -= 90
	}
	return max(2, min(9, (h.a.h-h.a.top-h.a.bottom-rest)/42))
}

// friendly does what a button about friends or the party is for, and says
// whether it was one. After a colon comes the name it is about.
func (h *home) friendly(what string) bool {
	what, name, _ := strings.Cut(what, ":")
	sure := h.sure
	h.sure = ""
	switch what {
	case "friends":
		if h.last.Account == "" { // guests can't have any
			h.act("account")
			return true
		}
		h.friends, h.page = !h.friends, 0
	case "befriend":
		h.a.dev.Ask(AskName, "Your friend's name", "", func(n string) {
			if n = strings.TrimSpace(n); n != "" {
				h.ask(proto.LobbyRequest{Type: "friend", Name: n})
			}
		})
		h.a.in.cancel()
	case "more":
		h.page++
		if h.page*h.friendsFit() >= len(h.last.Friends) {
			h.page = 0
		}
	case "yes":
		h.ask(proto.LobbyRequest{Type: "friend", Name: name})
	case "no":
		h.ask(proto.LobbyRequest{Type: "unfriend", Name: name})
	case "unfriend": // once more, to be sure
		if sure != name {
			h.sure = name
			break
		}
		h.ask(proto.LobbyRequest{Type: "unfriend", Name: name})
	case "invite", "accept", "decline", "quit", "remove":
		h.ask(proto.LobbyRequest{Type: what, Name: name})
	default:
		return false
	}
	return true
}
