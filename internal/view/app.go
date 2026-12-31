// Package view is the game client: menus, the match on screen, input by
// touch, mouse and keyboard, and sound. It draws with Ebitengine, lays its
// boxes out with spocari/ui and draws models with ebistack.
package view

import (
	"context"
	"math"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/transport"
)

// Options are how the client was started.
type Options struct {
	Lobby string // address of the lobby, such as http://localhost:8080; empty in a browser, where it is the page's own
	Name  string
	Hero  string
	Map   string // for practice and rooms of one's own
	Bots  bool   // start a match with bots at once

	Replay []byte // a replay to begin with

	// ChooseLobby lets the player say where the lobby is. What they said
	// last is used while Lobby is empty.
	ChooseLobby bool
	Device      Device // nil for the browser, or in a desktop build the terminal
}

// App is the whole client, an ebiten.Game.
type App struct {
	opt         Options
	dev         Device
	back        atomic.Bool // the back button was pressed and is still to be answered
	inside      atomic.Bool // there is something to go back from
	set         *data.Set
	maps        []*mapfile.Map
	w, h        int // of the screen the game draws, in its own pixels
	top, bottom int // room the device keeps for itself: notch, home bar
	scale       int
	in          input
	models      *models
	icons       *icons
	snd         *sounds
	home        *home
	match       *matchScene
	joining     <-chan joined
	films       chan joined       // replays that have been read
	last        taping            // of the match played last
	ticket      proto.LobbyTicket // of the match being played or joined
	away        string            // a match this player went on with on another device
	ticks       int
	retry       int // ticks before trying to connect again
	fails       int
}

// New makes the client.
func New(opt Options) (*App, error) {
	set, err := data.Load()
	if err != nil {
		return nil, err
	}
	a := &App{opt: opt, dev: opt.Device, set: set, w: 390, h: 844, films: make(chan joined, 1)}
	if a.dev == nil {
		a.dev = thisDevice()
	}
	if opt.ChooseLobby && opt.Lobby == "" {
		a.opt.Lobby = a.dev.Load("lobby")
	}
	if a.maps, err = loadMaps(); err != nil {
		return nil, err
	}
	if a.models, err = loadModels(); err != nil {
		return nil, err
	}
	if a.icons, err = loadIcons(); err != nil {
		return nil, err
	}
	if a.snd, err = loadSounds(); err != nil {
		return nil, err
	}
	a.setMuted(a.dev.Load("muted") == "1")
	if a.home, err = newHome(a); err != nil {
		return nil, err
	}
	if opt.Replay != nil {
		a.watch(opt.Replay, nil)
	}
	return a, nil
}

func (a *App) setMuted(on bool) {
	a.snd.mute(on)
	v := "0"
	if on {
		v = "1"
	}
	a.dev.Save("muted", v)
}

// Layout picks a screen whose shorter side is some 400 pixels, whole times
// smaller than the window. On a phone that is one pixel to a CSS pixel, so
// a button of 48 is as big as a finger needs.
func (a *App) Layout(ow, oh int) (int, int) {
	a.scale = max(1, int(math.Round(float64(min(ow, oh))/450)))
	a.w, a.h = max(1, (ow+a.scale-1)/a.scale), max(1, (oh+a.scale-1)/a.scale)
	t, b := a.dev.Insets()
	a.top, a.bottom = t/a.scale, b/a.scale
	return a.w, a.h
}

// Update runs 60 times a second.
func (a *App) Update() error {
	a.ticks++
	a.in.update()
	a.in.back = a.back.Swap(false) || key(ebiten.KeyEscape)
	defer func() { a.inside.Store(a.match != nil || a.home.nested()) }()
	defer func() { // whatever happened, the music goes with it
		a.snd.turn(a.song())
		a.snd.update()
	}()
	a.home.net()
	a.screening()
	if a.match != nil {
		a.match.update()
		if a.match != nil && a.match.c.Err != nil && a.match.over < 0 {
			a.lost()
		}
	} else {
		a.home.update()
		if a.home.last.State == "" { // connecting: the music can wait
			return nil
		}
		a.snd.intensity(0)
	}
	if a.joining != nil {
		select {
		case j := <-a.joining:
			a.joining = nil
			if j.err != nil {
				a.fails++
				a.retry = 60 * min(a.fails, 5)
				a.home.err = "Can't join the match: " + j.err.Error()
				if a.fails > 4 {
					a.giveUp()
				}
				break
			}
			a.fails = 0
			a.tape(j.c)
			a.match = newMatch(a, j.c)
			a.home.err = ""
			a.in.cancel()
			// Ebitengine may draw before it updates again, and drawing needs
			// the camera and HUD laid out.
			a.match.update()
		default:
		}
	}
	if a.retry > 0 {
		a.retry--
	}
	if a.joining == nil && a.retry == 0 && a.ticket.Match != "" && (a.match == nil || a.match.c.Err != nil && a.match.over < 0) {
		a.enter()
	}
	return nil
}

// song is the music for where the player is now.
func (a *App) song() string {
	if m := a.match; m != nil {
		switch {
		case m.over < 0:
			return a.snd.songOf(m.c.Welcome.Map.ID, m.c.Welcome.Map.Night)
		case m.over == m.c.Team:
			return "victory"
		}
		return "defeat"
	}
	switch a.home.last.State {
	case "": // no word from the lobby yet, or not just now
		if a.snd.next == "lobby" {
			return "lobby"
		}
	case "queue", "room", "pick":
		return "lobby"
	case "match":
		if a.ticket.Match != "" { // on the way in
			return "lobby"
		}
	}
	return "menu"
}

// Back is a phone's back button, which does what Escape does. It says whether
// there is anything to go back from; if not, the app is what to leave. It may
// be called from any goroutine.
func (a *App) Back() bool {
	if !a.inside.Load() {
		return false
	}
	a.back.Store(true)
	return true
}

// Draw draws the screen.
func (a *App) Draw(dst *ebiten.Image) {
	if a.match != nil {
		a.match.draw(dst)
		return
	}
	a.home.draw(dst)
}

// found is called whenever the lobby says which match this player is in.
func (a *App) found(t *proto.LobbyTicket) {
	if t == nil {
		a.away = ""
		if a.match == nil {
			a.ticket = proto.LobbyTicket{}
		}
		return
	}
	if t.Elsewhere && a.match == nil && a.ticket.Match != t.Match {
		a.away = t.Match
	}
	if t.Match == a.away {
		return
	}
	if t.Match == a.ticket.Match {
		a.ticket.Offer = t.Offer
		return
	}
	a.ticket = *t
	a.fails, a.retry = 0, 0
}

// enter connects to the match of the ticket.
func (a *App) enter() {
	t := a.ticket
	a.retry = 60
	a.joining = join(context.Background(), func(ctx context.Context) (*netclient.Client, error) {
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		o := t.Offer
		if len(o.WebSocket) > 0 && o.WebSocket[0] == '/' {
			o.WebSocket = wsBase(a.opt.Lobby) + o.WebSocket
		}
		c, err := transport.Dial(ctx, o)
		if err != nil {
			return nil, err
		}
		return netclient.Join(ctx, c, t.Token)
	})
}

// lost is a match whose connection broke: phones do that whenever they
// change networks. Keep the picture up and connect again.
func (a *App) lost() {
	if a.match.c.Moved {
		// Coming back would only throw the other device out.
		a.away, a.ticket = a.ticket.Match, proto.LobbyTicket{}
		a.match.shut()
		return
	}
	if a.ticket.Match == "" {
		a.match.leave()
	}
}

// here takes a match back from another device.
func (a *App) here() {
	a.away = ""
	a.home.ask(proto.LobbyRequest{Type: "here"})
}

func (a *App) giveUp() {
	a.fails = 0
	a.ticket = proto.LobbyTicket{}
	if a.match != nil {
		a.match.leave()
	} else {
		a.home.ask(proto.LobbyRequest{Type: "leave"})
	}
}
