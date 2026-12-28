package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gatepath/internal/match"
	"gatepath/internal/proto"
	"gatepath/internal/transport"
)

// A player can run custom games on their own machine. That machine only
// ever connects out: one control connection to the lobby, and one more for
// each player, which the lobby joins to that player's own. So it works from
// behind any NAT, and players never learn the host's address, nor it
// theirs.
//
// The host simulates the match, so whoever runs it could cheat. That is why
// only custom games can be hosted this way, and the lobby marks their
// results as such.

// Control is a message on the control connection, JSON.
type Control struct {
	Type    string        `json:"type"`
	Version int           `json:"version,omitempty"`
	Name    string        `json:"name,omitempty"`
	Code    string        `json:"code,omitempty"`   // code: what players type to join
	Config  *match.Config `json:"config,omitempty"` // start
	ID      string        `json:"id,omitempty"`     // the match meant
	Relay   string        `json:"relay,omitempty"`  // player: ticket for the connection to open
	Result  *match.Result `json:"result,omitempty"` // over
	Text    string        `json:"text,omitempty"`   // error
}

func sendControl(c transport.Conn, m Control) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return c.Send(b)
}

func recvControl(ctx context.Context, c transport.Conn) (m Control, err error) {
	b, err := c.Recv(ctx)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

// Ticket makes a random name nobody can guess.
func Ticket() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Remote is the lobby's side of a player's machine.
type Remote struct {
	Name string
	conn transport.Conn

	mu      sync.Mutex
	matches map[string]*remote
	starts  map[string]chan error
	waiting map[string]chan transport.Conn // relays asked for, by ticket
	gone    chan struct{}
}

// AcceptRemote greets a machine that wants to host and gives it the code
// for its room.
func AcceptRemote(ctx context.Context, c transport.Conn, code func(name string) string) (*Remote, error) {
	hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	m, err := recvControl(hctx, c)
	if err != nil || m.Type != "hello" {
		c.Close("expected a hello")
		return nil, errors.New("host didn't say hello")
	}
	if m.Version != proto.Version {
		c.Close("this host is of another version than the lobby")
		return nil, errors.New("host of another version")
	}
	r := &Remote{Name: match.CleanName(m.Name), conn: c, matches: map[string]*remote{}, starts: map[string]chan error{},
		waiting: map[string]chan transport.Conn{}, gone: make(chan struct{})}
	return r, sendControl(c, Control{Type: "code", Code: code(r.Name)})
}

// Run handles the control connection until the host leaves.
func (r *Remote) Run(ctx context.Context) {
	defer func() {
		close(r.gone)
		r.mu.Lock()
		defer r.mu.Unlock()
		for id, m := range r.matches {
			m.end(match.Result{ID: id, Winner: -1})
		}
	}()
	for {
		m, err := recvControl(ctx, r.conn)
		if err != nil {
			r.conn.Close("")
			return
		}
		r.mu.Lock()
		switch m.Type {
		case "ready", "error":
			if ch := r.starts[m.ID]; ch != nil {
				delete(r.starts, m.ID)
				if m.Type == "error" {
					ch <- errors.New(m.Text)
				} else {
					ch <- nil
				}
			}
		case "over":
			if x := r.matches[m.ID]; x != nil && m.Result != nil {
				delete(r.matches, m.ID)
				x.end(match.Result{ID: m.ID, Winner: m.Result.Winner, Seconds: m.Result.Seconds})
			}
		}
		r.mu.Unlock()
	}
}

// Gone is closed once the host has left.
func (r *Remote) Gone() <-chan struct{} { return r.gone }

// Close sends the host away.
func (r *Remote) Close(why string) { r.conn.Close(why) }

// Arrived takes a connection the host opened for a player, and reports
// whether its ticket was good.
func (r *Remote) Arrived(ticket string, c transport.Conn) bool {
	r.mu.Lock()
	ch := r.waiting[ticket]
	delete(r.waiting, ticket)
	r.mu.Unlock()
	if ch == nil {
		return false
	}
	ch <- c
	return true
}

type remote struct {
	r    *Remote
	id   string
	done chan match.Result
	once sync.Once
}

func (m *remote) end(res match.Result) { m.once.Do(func() { m.done <- res }) }

// Start has the host start a match.
func (r *Remote) Start(ctx context.Context, cfg match.Config) (Running, error) {
	ch := make(chan error, 1)
	m := &remote{r: r, id: cfg.ID, done: make(chan match.Result, 1)}
	r.mu.Lock()
	r.starts[cfg.ID], r.matches[cfg.ID] = ch, m
	r.mu.Unlock()
	fail := func(err error) (Running, error) {
		r.mu.Lock()
		delete(r.starts, cfg.ID)
		delete(r.matches, cfg.ID)
		r.mu.Unlock()
		return nil, err
	}
	if err := sendControl(r.conn, Control{Type: "start", Config: &cfg, ID: cfg.ID}); err != nil {
		return fail(err)
	}
	select {
	case err := <-ch:
		if err != nil {
			return fail(fmt.Errorf("the host couldn't start the match: %w", err))
		}
		return m, nil
	case <-r.gone:
		return fail(errors.New("the host left"))
	case <-time.After(10 * time.Second):
		return fail(errors.New("the host didn't answer"))
	case <-ctx.Done():
		return fail(ctx.Err())
	}
}

func (m *remote) Direct(string) transport.Offer { return transport.Offer{} }

func (m *remote) Dial(ctx context.Context) (transport.Conn, error) {
	t := Ticket()
	ch := make(chan transport.Conn, 1)
	m.r.mu.Lock()
	m.r.waiting[t] = ch
	m.r.mu.Unlock()
	fail := func(err error) (transport.Conn, error) {
		m.r.mu.Lock()
		delete(m.r.waiting, t)
		m.r.mu.Unlock()
		select { // it may have come just now
		case c := <-ch:
			c.Close("too late")
		default:
		}
		return nil, err
	}
	if err := sendControl(m.r.conn, Control{Type: "player", ID: m.id, Relay: t}); err != nil {
		return fail(err)
	}
	select {
	case c := <-ch:
		return c, nil
	case <-m.r.gone:
		return fail(errors.New("the host left"))
	case <-time.After(8 * time.Second):
		return fail(errors.New("the host didn't answer"))
	case <-ctx.Done():
		return fail(ctx.Err())
	}
}

func (m *remote) Done() <-chan match.Result { return m.done }

func (m *remote) Stop() { _ = sendControl(m.r.conn, Control{Type: "stop", ID: m.id}) }

// Offer is the player's side: it registers with the lobby at address
// (http or https) and runs the matches it is asked to until ctx ends or the
// lobby leaves. code hears the room's code.
func Offer(ctx context.Context, address, name string, l *Local, code func(string)) error {
	base := strings.TrimSuffix(address, "/")
	switch {
	case strings.HasPrefix(base, "http"):
		base = "ws" + strings.TrimPrefix(base, "http")
	case !strings.HasPrefix(base, "ws"):
		return fmt.Errorf("the lobby's address %q must start with http:// or https://", address)
	}
	c, err := transport.DialWS(ctx, base+"/host")
	if err != nil {
		return err
	}
	defer c.Close("host closed")
	if err := sendControl(c, Control{Type: "hello", Version: proto.Version, Name: name}); err != nil {
		return err
	}
	running := map[string]Running{}
	over := make(chan match.Result)
	in := make(chan Control)
	ended := make(chan error, 1)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		for {
			m, err := recvControl(ctx, c)
			if err != nil {
				ended <- err
				return
			}
			select {
			case in <- m:
			case <-ctx.Done():
				return
			}
		}
	}()
	defer func() {
		for _, r := range running {
			r.Stop()
		}
	}()
	for {
		select {
		case err := <-ended:
			return err
		case r := <-over:
			delete(running, r.ID)
			_ = sendControl(c, Control{Type: "over", ID: r.ID, Result: &r})
		case m := <-in:
			switch m.Type {
			case "code":
				code(m.Code)
			case "start":
				if m.Config == nil {
					continue
				}
				if len(running) >= 4 {
					_ = sendControl(c, Control{Type: "error", ID: m.ID, Text: "busy with other matches"})
					continue
				}
				r, err := l.Start(ctx, *m.Config)
				if err != nil {
					_ = sendControl(c, Control{Type: "error", ID: m.ID, Text: err.Error()})
					continue
				}
				running[m.ID] = r
				go func() {
					select {
					case res := <-r.Done():
						select {
						case over <- res:
						case <-ctx.Done():
						}
					case <-ctx.Done():
					}
				}()
				_ = sendControl(c, Control{Type: "ready", ID: m.ID})
			case "player":
				r := running[m.ID]
				if r == nil {
					continue
				}
				go func() {
					out, err := transport.DialWS(ctx, base+"/host/relay?ticket="+m.Relay)
					if err != nil {
						l.Log("relay: " + err.Error())
						return
					}
					to, err := r.Dial(ctx)
					if err != nil {
						out.Close(err.Error())
						return
					}
					transport.Relay(ctx, out, to, nil)
				}()
			case "stop":
				if r := running[m.ID]; r != nil {
					r.Stop()
				}
			}
		}
	}
}
