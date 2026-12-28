// Package host runs matches for the lobby, wherever they run:
//
//   - Proc: a match server process on the lobby's machine, one for each
//     match. This is what matchmade games use.
//   - Local: inside the lobby's own process, for development and tests.
//   - Remote: on a player's machine that registered with the lobby, for
//     custom games. See remote.go.
//
// The lobby reaches all of them the same way.
package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/match"
	"gatepath/internal/transport"
)

// Host can run matches.
type Host interface {
	Start(ctx context.Context, cfg match.Config) (Running, error)
}

// Running is a match some host runs.
type Running interface {
	// Direct is how clients can reach the match without the lobby in
	// between, if at all. name is the host name the client knows the lobby
	// by.
	Direct(name string) transport.Offer
	// Dial connects to the match on a client's behalf, for relaying.
	Dial(ctx context.Context) (transport.Conn, error)
	// Done gives the result once the match is over; Winner is -1 if it
	// broke off.
	Done() <-chan match.Result
	Stop()
}

// Local runs matches inside this process.
type Local struct {
	Set  *data.Set
	Maps fs.FS
	Log  func(string)
}

type local struct {
	m      *match.Match
	ctx    context.Context
	cancel context.CancelFunc
	done   chan match.Result
}

// Start starts a match.
func (l *Local) Start(_ context.Context, cfg match.Config) (Running, error) {
	m, err := match.New(cfg, l.Set, l.Maps, l.Log)
	if err != nil {
		return nil, err
	}
	r := &local{m: m, done: make(chan match.Result, 1)}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	go func() {
		r.done <- m.Run(r.ctx)
		r.cancel()
	}()
	return r, nil
}

func (r *local) Direct(string) transport.Offer { return transport.Offer{} }
func (r *local) Dial(context.Context) (transport.Conn, error) {
	a, b := transport.Pipe(nil)
	go r.m.Serve(r.ctx, b)
	return a, nil
}
func (r *local) Done() <-chan match.Result { return r.done }
func (r *local) Stop()                     { r.cancel() }

// Line is what a match process prints, one JSON object to a line, for the
// lobby that started it.
type Line struct {
	Ready  *Ready        `json:"ready,omitempty"`
	Result *match.Result `json:"result,omitempty"`
	Error  string        `json:"error,omitempty"`
}

// Ready says where a match process listens.
type Ready struct {
	TCP  int    `json:"tcp"`            // WebSocket port
	UDP  int    `json:"udp,omitempty"`  // WebTransport port
	Hash string `json:"hash,omitempty"` // of its certificate, if self-made
}

// Proc runs each match in a process of its own, so that one that crashes
// or runs away takes nobody else with it.
type Proc struct {
	Path string   // the match program
	Args []string // more flags for it, such as -cert
	Log  func(string)
}

type proc struct {
	cmd   *exec.Cmd
	in    io.Closer
	ready Ready
	done  chan match.Result
	once  sync.Once
}

// Start starts a match process and waits until it listens.
func (p *Proc) Start(ctx context.Context, cfg match.Config) (Running, error) {
	c := exec.Command(p.Path, append([]string{"-config", "-"}, p.Args...)...)
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("match server: %w", err)
	}
	r := &proc{cmd: c, in: in, done: make(chan match.Result, 1)}
	// The config goes in on standard input, not in the arguments, where
	// other users of the machine could read the players' tokens. The pipe
	// then stays open: when it closes, the match knows the lobby is gone.
	if err := json.NewEncoder(in).Encode(cfg); err != nil {
		r.Stop()
		return nil, err
	}
	ready := make(chan error, 1)
	go func() {
		res := match.Result{ID: cfg.ID, Winner: -1}
		said := false
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			var l Line
			if json.Unmarshal(sc.Bytes(), &l) != nil {
				continue
			}
			switch {
			case l.Ready != nil && !said:
				r.ready, said = *l.Ready, true
				ready <- nil
			case l.Error != "" && !said:
				said = true
				ready <- errors.New(l.Error)
			case l.Result != nil:
				res = *l.Result
			}
		}
		err := c.Wait()
		if !said {
			ready <- fmt.Errorf("match server ended: %v", err)
		}
		r.done <- res
	}()
	select {
	case err := <-ready:
		if err != nil {
			r.Stop()
			return nil, err
		}
		return r, nil
	case <-time.After(10 * time.Second):
		r.Stop()
		return nil, errors.New("the match server didn't start")
	case <-ctx.Done():
		r.Stop()
		return nil, ctx.Err()
	}
}

func (r *proc) Direct(name string) transport.Offer {
	if r.ready.UDP == 0 || name == "" {
		return transport.Offer{}
	}
	o := transport.Offer{WebTransport: "https://" + net.JoinHostPort(name, strconv.Itoa(r.ready.UDP)) + "/wt"}
	if r.ready.Hash != "" {
		o.Hashes = []string{r.ready.Hash}
	}
	return o
}

func (r *proc) Dial(ctx context.Context) (transport.Conn, error) {
	return transport.DialWS(ctx, "ws://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(r.ready.TCP))+"/ws")
}

func (r *proc) Done() <-chan match.Result { return r.done }

func (r *proc) Stop() {
	r.once.Do(func() {
		r.in.Close()
		t := time.AfterFunc(5*time.Second, func() { _ = r.cmd.Process.Kill() })
		_ = t
	})
}

// ServeOptions are how a match process listens.
type ServeOptions struct {
	TCP  string // address of the WebSocket; only the lobby needs to reach it
	UDP  string // address of WebTransport; empty for none
	Cert string // files of a real certificate, or empty
	Key  string
}

// Serve is the body of a match process: it runs one match, writing Lines to
// out, until it is over or ctx ends.
func Serve(ctx context.Context, m *match.Match, o ServeOptions, out io.Writer, log func(string)) error {
	say := func(l Line) {
		b, _ := json.Marshal(l)
		fmt.Fprintf(out, "%s\n", b)
	}
	fail := func(err error) error {
		say(Line{Error: err.Error()})
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	l, err := net.Listen("tcp", o.TCP)
	if err != nil {
		return fail(err)
	}
	r := Ready{TCP: l.Addr().(*net.TCPAddr).Port}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, q *http.Request) {
		// The token in the hello is what lets a client in, so any page may
		// try.
		if c, err := transport.AcceptWS(w, q, true); err == nil {
			m.Serve(ctx, c)
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()

	if o.UDP != "" && transport.HaveQUIC {
		cert, hash, err := certificate(o)
		if err != nil {
			return fail(err)
		}
		u, err := net.ListenPacket("udp", o.UDP)
		if err != nil {
			return fail(err)
		}
		defer u.Close()
		r.UDP, r.Hash = u.LocalAddr().(*net.UDPAddr).Port, hash
		go func() {
			if err := transport.ServeWebTransport(ctx, u, cert, func(c transport.Conn) { m.Serve(ctx, c) }); err != nil {
				log("WebTransport: " + err.Error())
			}
		}()
	}
	say(Line{Ready: &r})
	res := m.Run(ctx)
	say(Line{Result: &res})
	time.Sleep(300 * time.Millisecond) // let the goodbyes out
	return nil
}
