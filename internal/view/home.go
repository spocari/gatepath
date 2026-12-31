package view

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/spocari/ui"

	"gatepath/internal/proto"
	"gatepath/internal/transport"
)

// home is everything outside a match: name, queue, rooms, and picking a hero.
type home struct {
	a       *App
	doc     *ui.Document
	conn    transport.Conn
	dialing chan dialed
	wait    int // ticks before dialing again
	msgs    chan []byte
	ended   chan error
	last    proto.LobbyStatus
	session string
	name    string
	hero    string
	own     string // the hero to go back to after picking from those dealt; empty if that isn't so
	err     string
	errFor  int
	custom  bool   // the custom game page is showing
	anyone  bool   // meet players of any rank in the queue
	where   string // map for practice and new rooms, empty for any
	shown   string
	bots    bool          // start practice at once
	skill   int           // of the hero's five, the one being read about; -1 for none
	cards   []*ui.Element // of the heroes to pick from
	ticked  int           // the last second of picking that hasn't been heard yet
	howto   bool          // how to host is showing
	asked   bool          // for the address of a lobby
	films   bool          // the page of replays is showing
	friends bool          // the friends page is showing,
	page    int           // this part of it
	sure    string        // the friend a second press takes away

	pickEnds time.Time
}

type dialed struct {
	c   transport.Conn
	err error
}

const homeMarkup = `
<div id="page">
	<div id="title"></div>
	<div id="who">
		<div id="name" class="line" data-act="name" data-hint="Your name"></div>
		<div id="sign" class="line" data-act="account"></div>
	</div>
	<div id="rank" data-hint="Rank"></div>
	<div id="clock" data-hint="The match starts"></div>
	<div id="seats"></div>
	<div id="heroes"></div>
	<div id="about"></div>
	<div id="acts"></div>
	<div id="err"></div>
	<div id="foot" data-hint="Players online"></div>
</div>
<div id="hint"></div>`

const homeCSS = `
#page { position: absolute; left: 50%; display: flex; flex-direction: column; gap: 8px; translate: -50% 0px; }
#title { height: 56px; pointer-events: none; }
.line { background: #1a212c; border: 1px solid #39424f; padding: 15px 10px; color: #dfe6ef; text-align: center; }
.line:hover { border: 1px solid #ffd666; }
#who { display: flex; gap: 6px; }
#rank { height: 24px; }
.pair { display: flex; gap: 6px; }
#acts { display: flex; flex-direction: column; gap: 6px; }
.text { color: #b7c1cf; text-align: center; padding: 6px 2px; }
.code { color: #ffd666; text-align: center; height: 34px; }
.team { background: #141a23; padding: 6px; }
.t0 { color: #8cc4ff; }
.t1 { color: #ffb27d; }
.seat { display: flex; gap: 6px; height: 20px; }
.pic { width: 20px; height: 18px; }
#err { color: #ff8f86; text-align: center; }
#foot { height: 20px; }` + actCSS + pickCSS + friendsCSS

func newHome(a *App) (*home, error) {
	doc, err := ui.NewDocument(homeMarkup, homeCSS)
	if err != nil {
		return nil, err
	}
	h := &home{a: a, doc: doc, name: a.opt.Name, hero: a.opt.Hero, bots: a.opt.Bots,
		anyone: a.dev.Load("anyone") == "1", skill: -1}
	h.newSession()
	if h.name == "" {
		h.name = a.dev.Load("name")
	}
	if h.name == "" {
		h.name = "Player " + strings.ToUpper(h.session[:3])
	}
	if h.hero == "" {
		h.hero = a.dev.Load("hero")
	}
	if h.where = a.opt.Map; h.where == "" {
		h.where = a.dev.Load("map")
	}
	if a.mapOf(h.where) == nil {
		h.where = ""
	}
	if a.set.Hero(h.hero) < 0 {
		h.hero = a.set.Heroes[0].ID
	}
	doc.ByID("title").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		label(dst, "GATEPATH", float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+8, 3, color.NRGBA{255, 230, 170, 255})
	}
	doc.ByID("rank").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		s := &h.last
		if s.Rank == "" {
			return
		}
		ss := []sign{{icon: "rank"}, {text: fmt.Sprint(s.Rating)}}
		if c, ok := rankCols[s.Rank]; ok {
			ss[0].col = &c
		}
		if s.Change != 0 {
			c := color.RGBA{110, 226, 144, 255}
			if s.Change < 0 {
				c = color.RGBA{255, 110, 100, 255}
			}
			ss = append(ss, sign{text: fmt.Sprintf("%+d", s.Change), col: &c})
		}
		a.icons.signs(dst, ss, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
	}
	doc.ByID("foot").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		a.icons.signs(dst, []sign{{icon: "person"}, {text: fmt.Sprint(h.last.Online)}}, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0.5)
	}
	doc.ByID("sign").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		l := look{faint: 0.35}
		if h.last.Account != "" {
			l = look{col: &color.RGBA{110, 226, 144, 255}}
		}
		a.icons.draw(dst, "person", float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, l)
	}
	h.newPick()
	return h, nil
}

// wsBase is the ws:// address of a lobby at an http:// one. In a browser
// there is none: paths go to the page's own host.
func wsBase(addr string) string {
	addr = strings.TrimSuffix(addr, "/")
	if strings.HasPrefix(addr, "http") {
		return "ws" + strings.TrimPrefix(addr, "http")
	}
	return addr
}

// newSession takes up the secret this lobby knows the player by. Each lobby
// gets its own: with another's it could pass for the player there.
func (h *home) newSession() {
	k := "session"
	if h.a.opt.ChooseLobby {
		k += "@" + h.a.opt.Lobby
	}
	if h.session = h.a.dev.Load(k); len(h.session) < 16 {
		h.session = proto.NewSession()
		if !strings.HasSuffix(k, "@") { // that is before there is a lobby
			h.a.dev.Save(k, h.session)
		}
	}
}

// lobbyAddr makes an http address of what a player typed. Computers on the
// home network run a lobby without https and, unless told otherwise, on port
// 8080.
func lobbyAddr(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	bare := !strings.Contains(s, "://")
	if bare {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" || strings.ContainsAny(u.Host, " ") {
		return "", false
	}
	host := u.Hostname()
	if near := net.ParseIP(host) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local"); bare && (near || u.Port() != "" && u.Port() != "443") {
		u.Scheme = "http"
		if near && u.Port() == "" {
			u.Host = net.JoinHostPort(host, "8080")
		}
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), true
}

// moveTo goes to the lobby at an address the player gave.
func (h *home) moveTo(s string) {
	addr, ok := lobbyAddr(s)
	if !ok {
		h.err, h.errFor = "That is no address", 60*6
		return
	}
	h.a.dev.Save("lobby", addr)
	if addr == h.a.opt.Lobby {
		h.wait = 0
		return
	}
	if h.conn != nil {
		h.conn.Close("")
	}
	if h.dialing != nil { // whatever comes of that is nobody's any more
		go func(ch chan dialed) {
			if d := <-ch; d.err == nil {
				d.c.Close("")
			}
		}(h.dialing)
	}
	h.conn, h.dialing, h.wait, h.err, h.custom, h.friends = nil, nil, 0, "", false, false
	h.last = proto.LobbyStatus{}
	h.a.ticket, h.a.away = proto.LobbyTicket{}, ""
	h.a.opt.Lobby = addr
	h.newSession()
}

// nested says whether a page is open that one can go back from without
// leaving a queue or a room.
func (h *home) nested() bool {
	return h.filmsOpen() || (h.custom || h.friends) && h.conn != nil && h.last.Room == nil && h.last.State == "idle"
}

// net keeps the connection to the lobby up, also during a match.
func (h *home) net() {
	if h.wait > 0 {
		h.wait--
	}
	switch {
	case h.a.opt.ChooseLobby && h.a.opt.Lobby == "":
	case h.conn == nil && h.dialing == nil && h.wait == 0:
		h.dialing = make(chan dialed, 1)
		ch, addr := h.dialing, wsBase(h.a.opt.Lobby)+"/lobby"
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			c, err := transport.DialWS(ctx, addr)
			ch <- dialed{c, err}
		}()
	case h.dialing != nil:
		select {
		case d := <-h.dialing:
			h.dialing = nil
			if d.err != nil {
				h.wait = 120
				if h.a.match == nil {
					h.err = "Can't reach the server. Trying again..."
				}
				return
			}
			h.err = ""
			h.conn = d.c
			h.msgs, h.ended = make(chan []byte, 64), make(chan error, 1)
			go func(c transport.Conn, msgs chan []byte, ended chan error) {
				for {
					b, err := c.Recv(context.Background())
					if err != nil {
						ended <- err
						return
					}
					msgs <- b
				}
			}(h.conn, h.msgs, h.ended)
			h.hello()
			if h.bots {
				h.ask(proto.LobbyRequest{Type: "bots", Hero: h.hero, Map: h.where})
			}
		default:
		}
	}
	for h.conn != nil {
		select {
		case b := <-h.msgs:
			var s proto.LobbyStatus
			if json.Unmarshal(b, &s) == nil {
				h.status(s)
			}
		case <-h.ended:
			h.conn = nil
			h.wait = 60
			h.last.State = ""
		default:
			return
		}
	}
}

func (h *home) status(s proto.LobbyStatus) {
	if s.Error != "" {
		h.err, h.errFor = s.Error, 60*6
	}
	if s.State == "queue" && h.last.State != "queue" || s.State == "match" && h.last.State != "match" {
		h.err = ""
	}
	if s.Account == "" {
		h.friends = false
	}
	if len(s.Invites) > len(h.last.Invites) {
		h.a.snd.play("quest", 0.7)
	}
	began := s.State == "pick" && h.last.State != "pick"
	h.last = s
	if s.Pick == nil && h.own != "" {
		h.hero, h.own = h.own, ""
	}
	if s.Pick != nil {
		h.picked(s.Pick, began)
	}
	h.a.found(s.Ticket)
}

func (h *home) hello() {
	hero := h.hero
	if h.own != "" {
		hero = h.own
	}
	h.ask(proto.LobbyRequest{Type: "hello", Session: h.session, Name: h.name, Hero: hero, Version: proto.Version})
}

func (h *home) ask(q proto.LobbyRequest) {
	if h.conn == nil {
		return
	}
	b, _ := json.Marshal(q)
	_ = h.conn.Send(b)
}

// leftMatch is called when the player leaves a match or it is over.
func (h *home) leftMatch() {
	h.a.ticket = proto.LobbyTicket{}
	if h.last.State == "match" {
		h.ask(proto.LobbyRequest{Type: "leave"})
		h.last.State, h.last.Ticket = "idle", nil
	}
}

// width is the page's. Where it is wide but low, as on a phone on its side,
// all the heroes to pick from go in one row.
func (h *home) width() int {
	if h.last.Pick != nil && h.flat() {
		return min(h.a.w-20, 560)
	}
	return min(h.a.w-20, 360)
}

func (h *home) flat() bool { return h.a.h-h.a.top-h.a.bottom < 460 && h.a.w >= 500 }

// low says whether a page this high needs the title's room as well.
func (h *home) low(high int) bool { return h.a.h-h.a.top-h.a.bottom < high }

type button struct{ icon, act, class, hint string }

func (h *home) update() {
	a := h.a
	if h.errFor > 0 {
		if h.errFor--; h.errFor == 0 {
			h.err = ""
		}
	}
	if a.opt.ChooseLobby && a.opt.Lobby == "" && !h.asked {
		h.asked = true
		h.act("lobby")
	}
	if a.in.back && h.nested() {
		if h.filmsOpen() {
			h.films = false
		} else if h.friends {
			h.friends = false
		} else {
			h.custom = false
		}
	}
	h.build()
	w := h.width()
	page := h.doc.ByID("page")
	page.SetStyle("width", px(w))
	h.doc.ByID("name").SetStyle("width", px(w-6-52))
	h.doc.ByID("sign").SetStyle("width", px(52))
	picking, high := h.last.Pick != nil, 340
	if picking || h.last.Room != nil || h.friends {
		high = 470
	}
	if p := h.last.Party; p != nil && h.last.Room == nil {
		high += 42 * (len(p.Members) + len(p.Invited))
	}
	room := a.h - a.top - a.bottom
	page.SetStyle("top", px(a.top+max(4, (room-high)/3)))
	for _, id := range []string{"title", "rank", "foot"} {
		show(h.doc.ByID(id), !picking)
	}
	showFlex(h.doc.ByID("who"), !picking)
	show(h.doc.ByID("clock"), picking)
	showFlex(h.doc.ByID("seats"), picking)
	showFlex(h.doc.ByID("heroes"), picking)
	show(h.doc.ByID("about"), picking)
	if h.low(high) { // a low window, or a phone on its side
		show(h.doc.ByID("title"), false)
		show(h.doc.ByID("foot"), false)
	}
	if picking {
		h.updatePick(w)
	}
	a.hint(h.doc)
	h.doc.Update(a.w, a.h, a.in.mx, a.in.my)
	for _, p := range a.in.pointers {
		if p.down {
			p.use = h.doc.At(p.x, p.y)
		}
		e, ok := p.use.(*ui.Element)
		if !ok || e == nil || !p.up || h.doc.At(p.x, p.y) != e {
			continue
		}
		if held(p) && e.Closest("data-hint") != nil {
			continue // that was to read what it is
		}
		if x := e.Closest("data-skill"); x != nil {
			if i := int(x.Attr("data-skill")[0] - '0'); i != h.skill {
				h.skill = i
			} else {
				h.skill = -1
			}
			a.snd.play("click", 0.5)
		} else if x := e.Closest("data-hero"); x != nil {
			if h.last.Pick == nil || h.last.Pick.Begun {
				continue
			}
			h.hero = x.Attr("data-hero")
			h.skill = -1
			if h.last.Pick.Offer == nil { // else chance chose
				a.dev.Save("hero", h.hero)
			}
			a.snd.play("click", 0.7)
			h.ask(proto.LobbyRequest{Type: "hero", Hero: h.hero})
		} else if x := e.Closest("data-act"); x != nil {
			a.snd.play("click", 0.7)
			h.act(x.Attr("data-act"))
			return
		}
	}
}

func (h *home) act(what string) {
	if h.friendly(what) || h.filmed(what) {
		return
	}
	switch what {
	case "account":
		h.a.in.cancel()
		if !h.a.dev.Account(h.a.opt.Lobby, h.session, h.last.Account) {
			h.err, h.errFor = "No accounts in this build", 60*6
		}
	case "name":
		if h.last.Account != "" { // that's their name, then
			h.act("account")
			return
		}
		h.a.dev.Ask(AskName, "Your name", h.name, func(n string) {
			if n = strings.TrimSpace(n); n != "" {
				h.name = n
				h.a.dev.Save("name", h.name)
				h.hello()
			}
		})
		h.a.in.cancel()
	case "anyone":
		h.anyone = !h.anyone
		h.a.dev.Save("anyone", map[bool]string{true: "1", false: "0"}[h.anyone])
		if h.last.State == "queue" {
			h.ask(proto.LobbyRequest{Type: "queue", Anyone: h.anyone})
		}
	case "queue":
		h.ask(proto.LobbyRequest{Type: "queue", Anyone: h.anyone})
	case "aram":
		h.ask(proto.LobbyRequest{Type: "queue", Anyone: h.anyone, ARAM: true})
	case "bots", "create":
		h.ask(proto.LobbyRequest{Type: what, Map: h.where})
	case "map":
		if r := h.last.Room; r != nil {
			h.ask(proto.LobbyRequest{Type: "map", Map: h.a.nextMap(r.Map)})
			break
		}
		h.where = h.a.nextMap(h.where)
		h.a.dev.Save("map", h.where)
	case "ready":
		h.ask(proto.LobbyRequest{Type: "ready", Ready: !h.ready()})
	case "leave", "start":
		h.ask(proto.LobbyRequest{Type: what})
	case "howto":
		h.howto = !h.howto
	case "here":
		h.a.here()
	case "custom":
		h.custom = !h.custom
	case "join":
		h.a.dev.Ask(AskCode, "Room code", "", func(c string) {
			if strings.TrimSpace(c) != "" {
				h.ask(proto.LobbyRequest{Type: "join", Code: c})
			}
		})
		h.a.in.cancel()
	case "lobby":
		h.a.dev.Ask(AskAddress, "Server address", h.a.opt.Lobby, h.moveTo)
		h.a.in.cancel()
	case "team":
		for _, m := range h.last.Room.Members {
			if m.You {
				h.ask(proto.LobbyRequest{Type: "team", Team: 1 - m.Team})
			}
		}
	case "sound":
		h.a.setMuted(!h.a.snd.muted)
	}
}

// build fills the page in for where the player stands.
func (h *home) build() {
	a, s := h.a, &h.last
	name, hint := h.name, "Sign in"
	if s.Account != "" {
		name, hint = s.Account, "Your account"
	}
	h.doc.ByID("name").Text = name
	h.doc.ByID("sign").Attrs["data-hint"] = hint
	h.doc.ByID("err").Text = h.err

	key, _ := json.Marshal([]any{s.State, s.ARAM, s.Queued, s.Waited, s.Room, s.Reach, h.custom, h.where, h.anyone, h.conn != nil, a.snd.muted, s.Pick != nil && s.Pick.Begun, h.ready(), a.away, h.howto, a.w, a.h, a.opt.Lobby, s.Around, s.Friends, s.Party, s.Invites, h.friends, h.page, h.sure, h.filmsOpen(), a.last.rec != nil, a.last.saved})
	if string(key) == h.shown {
		return
	}
	h.shown = string(key)
	e := h.doc.ByID("acts")
	e.Clear()
	text := func(class, t string) {
		x := ui.New("div", class)
		x.Text = t
		e.Append(x)
	}
	// row puts buttons side by side.
	wide := h.width()
	row := func(bs ...button) {
		r := ui.New("div", "pair")
		for _, b := range bs {
			x := a.button(b.icon, b.act, b.class, b.hint, (wide-6*(len(bs)-1))/len(bs))
			if b.act == "lobby" && b.class == "" { // the one in use
				x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
					a.icons.signs(dst, []sign{{icon: "swap"}, {text: strings.TrimPrefix(a.opt.Lobby, "http://")}}, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
				}
			}
			if n := h.requests(); b.act == "friends" && b.icon == "party" && n > 0 { // and how many wait there
				x.SetClass("done", true)
				x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
					a.icons.signs(dst, []sign{{icon: "party"}, {text: fmt.Sprint(n), col: &goldCol}}, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
				}
			}
			if b.act == "map" { // the map itself
				x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
					a.drawMap(dst, b.icon, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 40)
				}
			}
			r.Append(x)
		}
		e.Append(r)
	}
	// line is a line of icons and numbers.
	line := func(high int, hint string, ss ...sign) {
		x := ui.New("div")
		x.Attrs = map[string]string{"data-hint": hint}
		x.SetStyle("height", px(high))
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			a.icons.signs(dst, ss, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
		}
		e.Append(x)
	}
	sound := button{"sound", "sound", "", "Sound is on"}
	if a.snd.muted {
		sound.icon, sound.hint = "mute", "Sound is off"
	}
	whom := button{"alike", "anyone", "", "Players of about your rank"}
	if h.anyone {
		whom.icon, whom.hint = "anyone", "Players of any rank"
	}
	play := button{"play", "queue", "main", "Play 3v3"}
	aram := button{"aram", "aram", "main", "All random, all middle: one lane, and three heroes to pick from"}
	friends := button{"party", "friends", "", "Friends"}
	if s.Account == "" {
		friends.hint = "Sign in to have friends"
	}
	films := button{"film", "films", "", "Replays"}
	switch {
	case h.filmsOpen():
		h.buildFilms(row)
	case h.conn == nil:
		row(films)
		if !a.opt.ChooseLobby {
			line(40, "Connecting", sign{icon: "plug"}, sign{text: "..."})
			break
		}
		if a.opt.Lobby == "" {
			text("text", "Where is the server?")
		} else {
			text("text", a.opt.Lobby)
		}
		row(button{"computer", "lobby", "main", "Server address"})
	case s.Pick != nil && s.Pick.Begun:
		line(46, "Starting the match")
	case s.Pick != nil:
		ready := button{"check", "ready", "main", "Ready"}
		if h.ready() {
			ready.class, ready.hint = "done", "Ready: press to take back"
		}
		row(button{"door", "leave", "", "Leave"}, ready)
	case s.State == "match" && a.away != "":
		line(34, "Your match goes on on another device", sign{icon: "phone"}, sign{icon: "play"})
		row(button{"swap", "here", "main", "Play it here"})
	case s.State == "match":
		line(40, "Joining the match", sign{icon: "play"}, sign{text: "..."})
	case s.State == "queue":
		var ss []sign
		if s.ARAM {
			ss = append(ss, sign{icon: "aram"})
		}
		full := 2 * a.set.Rules.TeamSize
		for i := range full {
			p := sign{icon: "person", col: &color.RGBA{58, 66, 80, 255}}
			if i < s.Queued {
				p.col = &color.RGBA{140, 196, 255, 255}
			}
			ss = append(ss, p)
		}
		line(26, "Players looking", ss...)
		reach := []sign{{icon: "anyone"}}
		if s.Reach > 0 {
			reach = []sign{{icon: "alike"}, {text: fmt.Sprintf("%d - %d", max(0, s.Around-s.Reach), s.Around+s.Reach)}}
		}
		line(24, "Ratings looked for", reach...)
		line(24, "Bots join after", sign{icon: "robot"}, sign{text: fmt.Sprintf("%d:%02d", s.BotsIn/60, s.BotsIn%60)})
		stop := button{"cross", "leave", "", "Stop looking"}
		if h.leads() {
			row(whom, stop)
		} else {
			row(stop)
		}
		h.buildParty(e)
	case s.Room != nil:
		h.buildRoom(e, line, row)
	case h.friends:
		h.buildFriends(e, line, row)
	case h.custom && !h.leads():
		row(button{"back", "custom", "", "Back"}, button{"key", "join", "main", "Join with a code"})
	case h.custom:
		row(button{"plus", "create", "main", "Create a room"}, button{"key", "join", "main", "Join with a code"})
		row(button{"back", "custom", "", "Back"}, button{"computer", "howto", "", "Host on your own computer"})
		if a.opt.ChooseLobby {
			row(button{"swap", "lobby", "", "Use another server"})
		}
		if h.howto {
			text("text", "Start the match program there with -host, and join with the code it shows.")
		}
	case !h.leads():
		h.buildParty(e)
		line(34, "The party's leader starts", sign{icon: "crown"}, sign{icon: "hourglass"})
		row(friends, button{"people", "custom", "", "Custom game"}, films, sound)
	default:
		h.buildParty(e)
		row(play, aram)
		row(friends, button{"robot", "bots", "", "Practice with bots"}, button{h.where, "map", "", "To practice on: " + a.mapHint(h.where)}, button{"people", "custom", "", "Custom game"}, whom, films, sound)
	}
	if h.conn != nil && s.Pick == nil && s.State != "match" && !h.filmsOpen() {
		h.buildInvites(e)
	}
}

func (h *home) buildRoom(e *ui.Element, line func(int, string, ...sign), row func(...button)) {
	a, r := h.a, h.last.Room
	c := ui.New("div", "code")
	c.Attrs = map[string]string{"data-hint": "Others join with this code"}
	c.Paint = func(dst *ebiten.Image, b image.Rectangle) {
		a.icons.signs(dst, []sign{{icon: "key"}, {text: r.Code, col: &goldCol}}, float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, 2, 0)
	}
	e.Append(c)
	if r.Host != "" {
		line(22, "Runs on this player's computer", sign{icon: "computer"}, sign{text: r.Host})
	}
	pic := func(name string, col *color.RGBA) *ui.Element {
		x := ui.New("div", "pic")
		x.Paint = a.painted(name, 1, col)
		return x
	}
	leader := false
	for team := range 2 {
		box := ui.New("div", "team")
		col := usCol
		if team == 1 {
			col = themCol
		}
		n := 0
		for _, m := range r.Members {
			if m.Team != team {
				continue
			}
			n++
			x := ui.New("div", "seat")
			x.Append(pic("person", &col))
			t := ui.New("div", fmt.Sprintf("t%d", team))
			t.Text = m.Name
			x.Append(t)
			if m.Leader {
				x.Append(pic("crown", nil))
			}
			leader = leader || m.Leader && m.You
			box.Append(x)
		}
		bots := ui.New("div", "seat")
		for ; n < a.set.Rules.TeamSize; n++ {
			bots.Append(pic("robot", nil))
		}
		if len(bots.Children) > 0 {
			box.Append(bots)
		}
		e.Append(box)
	}
	if leader {
		row(button{r.Map, "map", "", "Map: " + a.mapHint(r.Map)}, button{"play", "start", "main", "Start"})
	} else {
		x := ui.New("div")
		x.Attrs = map[string]string{"data-hint": "Map: " + a.mapHint(r.Map)}
		x.SetStyle("height", "46px")
		x.Paint = func(dst *ebiten.Image, b image.Rectangle) {
			a.drawMap(dst, r.Map, float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, 44)
		}
		e.Append(x)
		line(24, "The leader starts the match", sign{icon: "crown"}, sign{icon: "hourglass"})
	}
	row(button{"swap", "team", "", "Change team"}, button{"door", "leave", "", "Leave the room"})
}

func (h *home) draw(dst *ebiten.Image) {
	dst.Fill(color.RGBA{20, 25, 33, 255})
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
}
