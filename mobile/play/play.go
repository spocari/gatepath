// Package play is the client for phones. ebitenmobile makes a library of it
// for the app in mobile/android: what is exported here is what the app's own
// code can call, and Phone is what the app does for the game.
//
// The tool can only pass on strings, numbers, errors and interfaces, so what
// is exported stays that plain.
package play

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/proto"
	"gatepath/internal/replay"
	"gatepath/internal/view"
)

// Phone is what the app does for the game. The game calls it from its own
// thread and doesn't wait for the player.
type Phone interface {
	Load(key string) string
	Save(key, value string)
	// Ask shows a box for a line of text. The app gives it to Answer with
	// the same number, or nothing at all if the player cancels. kind is
	// "name", "code" or "address".
	Ask(number int, kind, what, was string)
	// SignIn opens the form to sign in, or, for somebody signed in under a
	// name, the one to sign out. It works through Account.
	SignIn(name string)
	// SaveFile has the player choose where to keep a file.
	SaveFile(name string, data []byte)
	// OpenFile has the player choose a file. The app gives what is in it to
	// Opened with the same number, or nothing at all if the player cancels.
	OpenFile(number int)
}

var game = &shell{} // bind.go hands it to Ebitengine

// Start tells the game about its phone. lobby is the address of the lobby
// this app was built for; if it is empty the player is asked. The game is
// blank until then.
func Start(p Phone, lobby string) {
	game.mu.Lock()
	defer game.mu.Unlock()
	if game.phone != nil {
		// Android made the app's window anew. The game goes on in it.
		game.phone.set(p)
		return
	}
	game.phone = &phone{app: p}
	game.lobby = strings.TrimSpace(lobby)
}

// Answer is what the player wrote into the box with this number.
func Answer(number int, text string) { game.later(number, text) }

// Opened is what is in the file the player chose. If it couldn't be read, or
// is longer than MaxFile, failed says so in words for the player.
func Opened(number int, data []byte, failed string) {
	game.mu.Lock()
	open := game.open
	if number != game.opened || open == nil {
		game.mu.Unlock()
		return
	}
	game.open = nil
	game.mu.Unlock()
	if failed != "" {
		open(nil, errors.New(failed))
		return
	}
	open(bytes.Clone(data), nil) // the app's bytes are only lent
}

// MaxFile is how many bytes a file to open can have.
const MaxFile = replay.MaxFile

// Insets says how much room at the top and bottom of the screen a notch
// takes, in dp.
func Insets(top, bottom int) {
	game.mu.Lock()
	defer game.mu.Unlock()
	game.top, game.bottom = top, bottom
}

// Back is the back button. If it says false, the game has no use for it.
func Back() bool {
	game.mu.Lock()
	a := game.app
	game.mu.Unlock()
	return a != nil && a.Back()
}

// Plain says whether what is sent to the lobby can be read on the way.
func Plain() bool {
	game.mu.Lock()
	defer game.mu.Unlock()
	return !strings.HasPrefix(game.signLobby, "https://")
}

// Account does what the sign-in form is for: "login", "register", "reset" or
// "logout". It takes as long as the lobby does, so don't call it from the
// app's main thread. It gives the new recovery code if there is one. The
// error is worded for the player.
func Account(what, name, code, password string) (string, error) {
	game.mu.Lock()
	lobby, session := game.signLobby, game.session
	game.mu.Unlock()
	return account(lobby, session, what, name, code, password)
}

const cantReach = "Can't reach the server."

func account(lobby, session, what, name, code, password string) (string, error) {
	q, _ := json.Marshal(proto.AccountRequest{Session: session, Name: strings.TrimSpace(name), Code: code, Password: password})
	far := errors.New(cantReach)
	c := http.Client{Timeout: 15 * time.Second}
	res, err := c.Post(lobby+"/account/"+what, "application/json", bytes.NewReader(q))
	if err != nil {
		return "", far
	}
	defer res.Body.Close()
	var a proto.AccountAnswer
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&a) != nil {
		return "", far
	}
	if a.Error != "" {
		return "", errors.New(a.Error)
	}
	return a.Recovery, nil
}

// shell is the game as Ebitengine knows it. The view inside can only be made
// once the app has said what phone it is on.
type shell struct {
	mu          sync.Mutex
	phone       *phone
	lobby       string
	app         *view.App
	err         error
	top, bottom int
	asked       int
	then        func(string) // waits for the answer to the box asked last
	ready       []func()     // to be run by Update
	opened      int
	open        func([]byte, error) // waits for the file asked for last

	signLobby, session string // of the sign-in form
}

func (s *shell) later(number int, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if number != s.asked || s.then == nil {
		return
	}
	then := s.then
	s.then = nil
	s.ready = append(s.ready, func() { then(text) })
}

// view gives the client, which it makes the first time that it can.
func (s *shell) view() *view.App {
	s.mu.Lock()
	a, p, lobby, err := s.app, s.phone, s.lobby, s.err
	s.mu.Unlock()
	if a != nil || p == nil || err != nil {
		return a
	}
	// Making it calls Load and the like, which take the lock.
	a, err = view.New(view.Options{Lobby: lobby, ChooseLobby: lobby == "", Device: p})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.app, s.err = a, err
	return a
}

func (s *shell) Layout(w, h int) (int, int) {
	if a := s.view(); a != nil {
		return a.Layout(w, h)
	}
	return max(1, w), max(1, h)
}

func (s *shell) Update() error {
	s.mu.Lock()
	a, err, ready := s.app, s.err, s.ready
	s.ready = nil
	s.mu.Unlock()
	if a == nil || err != nil {
		return err
	}
	for _, f := range ready {
		f()
	}
	return a.Update()
}

func (s *shell) Draw(dst *ebiten.Image) {
	s.mu.Lock()
	a := s.app
	s.mu.Unlock()
	if a != nil {
		a.Draw(dst)
	}
}

// phone is the app's Phone as the view wants its device.
type phone struct {
	mu  sync.Mutex
	app Phone
}

func (p *phone) set(a Phone) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.app = a
}

func (p *phone) get() Phone {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.app
}

func (p *phone) Load(k string) string { return p.get().Load(k) }
func (p *phone) Save(k, v string)     { p.get().Save(k, v) }

func (p *phone) Ask(kind view.AskKind, what, was string, then func(string)) {
	game.mu.Lock()
	game.asked++
	n := game.asked
	game.then = then
	game.mu.Unlock()
	p.get().Ask(n, string(kind), what, was)
}

func (p *phone) SaveFile(name string, data []byte) error {
	p.get().SaveFile(name, data)
	return nil
}

func (p *phone) OpenFile(then func([]byte, error)) {
	game.mu.Lock()
	game.opened++
	n := game.opened
	game.open = then
	game.mu.Unlock()
	p.get().OpenFile(n)
}

func (p *phone) Insets() (top, bottom int) {
	game.mu.Lock()
	defer game.mu.Unlock()
	return game.top, game.bottom
}

func (p *phone) Account(lobby, session, name string) bool {
	game.mu.Lock()
	game.signLobby, game.session = lobby, session
	game.mu.Unlock()
	p.get().SignIn(name)
	return true
}
