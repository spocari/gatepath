//go:build !js

package transport

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// A WebSocket (RFC 6455), as much of it as this game needs: binary
// messages, pings and closing. No compression, no text.

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

const (
	opCont   = 0
	opText   = 1
	opBinary = 2
	opClose  = 8
	opPing   = 9
	opPong   = 10
)

const (
	wsQueue     = 512              // messages waiting to go out before the peer counts as too slow
	wsDrop      = 8                // waiting messages from which on datagrams are dropped
	wsIdle      = 30 * time.Second // silence before the peer counts as gone
	wsPingEvery = 10 * time.Second
	wsWriteWait = 10 * time.Second
)

func accept(key string) string {
	h := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

func hasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for t := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}

// AcceptWS turns a request into a WebSocket. anyOrigin lets pages from
// other sites connect; without it a browser's page must come from the same
// host. On an error the response has been written.
func AcceptWS(w http.ResponseWriter, r *http.Request, anyOrigin bool) (Conn, error) {
	fail := func(code int, msg string) (Conn, error) {
		http.Error(w, msg, code)
		return nil, errors.New(msg)
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if r.Method != http.MethodGet || !hasToken(r.Header, "Connection", "upgrade") || !hasToken(r.Header, "Upgrade", "websocket") ||
		key == "" || r.Header.Get("Sec-WebSocket-Version") != "13" {
		return fail(http.StatusBadRequest, "expected a WebSocket")
	}
	if o := r.Header.Get("Origin"); o != "" && !anyOrigin {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return fail(http.StatusForbidden, "wrong origin")
		}
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return fail(http.StatusInternalServerError, "can't take the connection over")
	}
	c, rw, err := hj.Hijack()
	if err != nil {
		return fail(http.StatusInternalServerError, "can't take the connection over")
	}
	_ = c.SetDeadline(time.Now().Add(wsWriteWait))
	if _, err := fmt.Fprintf(c, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept(key)); err != nil {
		c.Close()
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	return newWS(c, rw.Reader, false), nil
}

// DialWS connects to a ws:// or wss:// address.
func DialWS(ctx context.Context, addr string) (Conn, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), map[string]string{"ws": "80", "wss": "443"}[u.Scheme])
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	var c net.Conn
	switch u.Scheme {
	case "ws":
		c, err = d.DialContext(ctx, "tcp", host)
	case "wss":
		c, err = (&tls.Dialer{NetDialer: d}).DialContext(ctx, "tcp", host)
	default:
		return nil, fmt.Errorf("address %q is not ws:// or wss://", addr)
	}
	if err != nil {
		return nil, err
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	key := base64.StdEncoding.EncodeToString(raw[:])
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		u.RequestURI(), u.Host, key); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != accept(key) {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		c.Close()
		return nil, fmt.Errorf("%s: %s %s", u.Redacted(), resp.Status, strings.TrimSpace(string(msg)))
	}
	_ = c.SetDeadline(time.Time{})
	return newWS(c, br, true), nil
}

type wsFrame struct {
	op byte
	b  []byte
}

type wsConn struct {
	c      net.Conn
	r      *bufio.Reader
	client bool // clients mask what they send
	out    chan wsFrame
	in     chan []byte
	done   chan struct{}
	once   sync.Once
	err    error
}

func newWS(c net.Conn, r *bufio.Reader, client bool) *wsConn {
	w := &wsConn{c: c, r: r, client: client, out: make(chan wsFrame, wsQueue), in: make(chan []byte, 64), done: make(chan struct{})}
	go w.read()
	go w.write()
	return w
}

func (w *wsConn) end(err error) {
	w.once.Do(func() {
		w.err = err
		close(w.done)
	})
}

func (w *wsConn) read() {
	err := w.readAll()
	w.end(err)
	w.c.Close()
}

func (w *wsConn) readAll() error {
	var msg []byte
	in := false // a message is under way
	for {
		_ = w.c.SetReadDeadline(time.Now().Add(wsIdle))
		var h [2]byte
		if _, err := io.ReadFull(w.r, h[:]); err != nil {
			return err
		}
		fin, op, masked, n := h[0]&0x80 != 0, h[0]&0x0f, h[1]&0x80 != 0, uint64(h[1]&0x7f)
		if h[0]&0x70 != 0 || masked == w.client {
			return errors.New("websocket: bad frame")
		}
		switch n {
		case 126:
			var x [2]byte
			if _, err := io.ReadFull(w.r, x[:]); err != nil {
				return err
			}
			n = uint64(binary.BigEndian.Uint16(x[:]))
		case 127:
			var x [8]byte
			if _, err := io.ReadFull(w.r, x[:]); err != nil {
				return err
			}
			n = binary.BigEndian.Uint64(x[:])
		}
		if n > MaxMessage || uint64(len(msg))+n > MaxMessage || op >= opClose && (n > 125 || !fin) {
			return errors.New("websocket: frame too long")
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(w.r, mask[:]); err != nil {
				return err
			}
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(w.r, b); err != nil {
			return err
		}
		if masked {
			for i := range b {
				b[i] ^= mask[i&3]
			}
		}
		switch op {
		case opPing:
			w.queue(wsFrame{opPong, b})
			continue
		case opPong:
			continue
		case opClose:
			w.queue(wsFrame{opClose, nil})
			if len(b) > 2 {
				return fmt.Errorf("%w: %s", ErrClosed, b[2:])
			}
			return ErrClosed
		case opBinary, opText:
			if in {
				return errors.New("websocket: message inside a message")
			}
			in, msg = true, b
		case opCont:
			if !in {
				return errors.New("websocket: stray continuation")
			}
			msg = append(msg, b...)
		default:
			return errors.New("websocket: unknown frame")
		}
		if !fin {
			continue
		}
		select {
		case w.in <- msg:
		case <-w.done:
			return w.err
		}
		in, msg = false, nil
	}
}

func (w *wsConn) write() {
	t := time.NewTicker(wsPingEvery)
	defer t.Stop()
	defer w.c.Close()
	put := func(f wsFrame) bool {
		_ = w.c.SetWriteDeadline(time.Now().Add(wsWriteWait))
		if _, err := w.c.Write(w.frame(f)); err != nil {
			w.end(err)
			return false
		}
		return f.op != opClose
	}
	for {
		select {
		case f := <-w.out:
			if !put(f) {
				return
			}
		case <-t.C:
			if !put(wsFrame{op: opPing}) {
				return
			}
		case <-w.done:
			// Send what is waiting, the reason for closing above all.
			for {
				select {
				case f := <-w.out:
					if !put(f) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

func (w *wsConn) frame(f wsFrame) []byte {
	b := make([]byte, 0, len(f.b)+14)
	b = append(b, 0x80|f.op)
	m := byte(0)
	if w.client {
		m = 0x80
	}
	switch n := len(f.b); {
	case n < 126:
		b = append(b, m|byte(n))
	case n < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, m|126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, m|127), uint64(n))
	}
	if !w.client {
		return append(b, f.b...)
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	b = append(b, mask[:]...)
	for i, x := range f.b {
		b = append(b, x^mask[i&3])
	}
	return b
}

func (w *wsConn) queue(f wsFrame) bool {
	select {
	case w.out <- f:
		return true
	default:
		return false
	}
}

func (w *wsConn) Send(b []byte) error {
	select {
	case <-w.done:
		return ErrClosed
	default:
	}
	if !w.queue(wsFrame{opBinary, append([]byte(nil), b...)}) {
		w.end(ErrSlow)
		return ErrSlow
	}
	return nil
}

func (w *wsConn) SendDatagram(b []byte) error {
	select {
	case <-w.done:
		return ErrClosed
	default:
	}
	if len(w.out) >= wsDrop {
		return nil // behind already; a newer one will follow
	}
	w.queue(wsFrame{opBinary, append([]byte(nil), b...)})
	return nil
}

func (w *wsConn) Recv(ctx context.Context) ([]byte, error) {
	select { // what came before the end still counts
	case b := <-w.in:
		return b, nil
	default:
	}
	select {
	case b := <-w.in:
		return b, nil
	case <-w.done:
		return nil, w.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (w *wsConn) Close(reason string) {
	if len(reason) > 120 {
		reason = reason[:120]
	}
	w.queue(wsFrame{opClose, append([]byte{0x03, 0xe8}, reason...)}) // 1000, normal
	w.end(ErrClosed)
}

func (w *wsConn) Kind() string { return "WebSocket" }

// Relay passes messages between two connections until either ends.
func Relay(ctx context.Context, a, b Conn, limit func() bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	one := func(from, to Conn) {
		defer wg.Done()
		defer cancel()
		for {
			m, err := from.Recv(ctx)
			if err != nil || limit != nil && !limit() || to.Send(m) != nil {
				return
			}
		}
	}
	wg.Add(2)
	go one(a, b)
	go one(b, a)
	wg.Wait()
	a.Close("the other side left")
	b.Close("the other side left")
}
