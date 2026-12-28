//go:build js

package transport

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"syscall/js"
)

func toJS(b []byte) js.Value {
	u := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u, b)
	return u
}

func fromJS(u js.Value) []byte {
	b := make([]byte, u.Get("byteLength").Int())
	js.CopyBytesToGo(b, u)
	return b
}

func jsError(v js.Value) error {
	if v.Type() == js.TypeObject {
		if m := v.Get("message"); m.Type() == js.TypeString && m.String() != "" {
			return errors.New(m.String())
		}
	}
	return errors.New("connection failed")
}

// try runs f, turning a JavaScript exception into an error.
func try(f func() js.Value) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(js.Error); ok {
				err = jsError(e.Value)
				return
			}
			err = fmt.Errorf("%v", r)
		}
	}()
	return f(), nil
}

// await waits for a promise.
func await(ctx context.Context, p js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	var ok, no js.Func
	ok = js.FuncOf(func(_ js.Value, a []js.Value) any {
		r := result{v: js.Undefined()}
		if len(a) > 0 {
			r.v = a[0]
		}
		ch <- r
		return nil
	})
	no = js.FuncOf(func(_ js.Value, a []js.Value) any {
		r := result{err: errors.New("connection failed")}
		if len(a) > 0 {
			r.err = jsError(a[0])
		}
		ch <- r
		return nil
	})
	p.Call("then", ok, no)
	free := func() { ok.Release(); no.Release() }
	select {
	case r := <-ch:
		free()
		return r.v, r.err
	case <-ctx.Done():
		go func() { <-ch; free() }()
		return js.Undefined(), ctx.Err()
	}
}

// inbox is what both browser transports share: messages coming in, and the
// end.
type inbox struct {
	in   chan []byte
	done chan struct{}
	once sync.Once
	err  error
}

func newInbox() inbox { return inbox{in: make(chan []byte, 1024), done: make(chan struct{})} }

func (i *inbox) end(err error) { i.once.Do(func() { i.err = err; close(i.done) }) }

func (i *inbox) closed() bool {
	select {
	case <-i.done:
		return true
	default:
		return false
	}
}

func (i *inbox) Recv(ctx context.Context) ([]byte, error) {
	select {
	case b := <-i.in:
		return b, nil
	default:
	}
	select {
	case b := <-i.in:
		return b, nil
	case <-i.done:
		return nil, i.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type jsWS struct {
	inbox
	ws    js.Value
	funcs []js.Func
}

// DialWS connects to a WebSocket. A path alone means this page's host.
func DialWS(ctx context.Context, addr string) (Conn, error) {
	if len(addr) > 0 && addr[0] == '/' {
		loc := js.Global().Get("location")
		scheme := "ws://"
		if loc.Get("protocol").String() == "https:" {
			scheme = "wss://"
		}
		addr = scheme + loc.Get("host").String() + addr
	}
	ws, err := try(func() js.Value { return js.Global().Get("WebSocket").New(addr) })
	if err != nil {
		return nil, err
	}
	ws.Set("binaryType", "arraybuffer")
	c := &jsWS{inbox: newInbox(), ws: ws}
	open := make(chan struct{})
	on := func(name string, f func(e js.Value)) {
		fn := js.FuncOf(func(_ js.Value, a []js.Value) any { f(a[0]); return nil })
		c.funcs = append(c.funcs, fn)
		ws.Call("addEventListener", name, fn)
	}
	on("open", func(js.Value) { close(open) })
	on("message", func(e js.Value) {
		d := e.Get("data")
		if d.Type() != js.TypeObject {
			return
		}
		select { // these callbacks must not block
		case c.in <- fromJS(js.Global().Get("Uint8Array").New(d)):
		default:
			c.end(ErrSlow)
			ws.Call("close")
		}
	})
	on("close", func(e js.Value) {
		err := ErrClosed
		if r := e.Get("reason").String(); r != "" {
			err = fmt.Errorf("%w: %s", ErrClosed, r)
		}
		c.end(err)
	})
	select {
	case <-open:
		return c, nil
	case <-c.done:
		return nil, fmt.Errorf("can't reach %s", addr)
	case <-ctx.Done():
		ws.Call("close")
		return nil, ctx.Err()
	}
}

func (c *jsWS) Send(b []byte) error {
	if c.closed() {
		return ErrClosed
	}
	_, err := try(func() js.Value { return c.ws.Call("send", toJS(b)) })
	return err
}

func (c *jsWS) SendDatagram(b []byte) error {
	if !c.closed() && c.ws.Get("bufferedAmount").Int() > 4096 {
		return nil // behind already
	}
	return c.Send(b)
}

func (c *jsWS) Close(reason string) {
	c.end(ErrClosed)
	_, _ = try(func() js.Value { return c.ws.Call("close", 1000, short(reason)) })
}

func (c *jsWS) Kind() string { return "WebSocket" }

func short(s string) string { return s[:min(len(s), 120)] }

type jsWT struct {
	inbox
	wt     js.Value
	ctx    context.Context
	cancel context.CancelFunc
	out    chan []byte
	dw     js.Value
	max    int
	ignore js.Func
}

func canWebTransport() bool {
	g := js.Global()
	return g.Get("WebTransport").Type() == js.TypeFunction && g.Get("isSecureContext").Truthy()
}

func dialWebTransport(ctx context.Context, addr string, hashes []string) (Conn, error) {
	opts := js.Global().Get("Object").New()
	if len(hashes) > 0 {
		l := js.Global().Get("Array").New()
		for _, h := range hashes {
			b, err := hex.DecodeString(h)
			if err != nil {
				return nil, err
			}
			o := js.Global().Get("Object").New()
			o.Set("algorithm", "sha-256")
			o.Set("value", toJS(b))
			l.Call("push", o)
		}
		opts.Set("serverCertificateHashes", l)
	}
	wt, err := try(func() js.Value { return js.Global().Get("WebTransport").New(addr, opts) })
	if err != nil {
		return nil, err
	}
	fail := func(err error) (Conn, error) {
		_, _ = try(func() js.Value { return wt.Call("close") })
		return nil, fmt.Errorf("WebTransport: %w", err)
	}
	if _, err := await(ctx, wt.Get("ready")); err != nil {
		return fail(err)
	}
	st, err := await(ctx, wt.Call("createBidirectionalStream"))
	if err != nil {
		return fail(err)
	}
	c := &jsWT{inbox: newInbox(), wt: wt, out: make(chan []byte, 256), max: 1200}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.ignore = js.FuncOf(func(js.Value, []js.Value) any { return nil })
	dg := wt.Get("datagrams")
	if m := dg.Get("maxDatagramSize"); m.Type() == js.TypeNumber {
		c.max = m.Int()
	}
	w := dg.Get("writable")
	if w.IsUndefined() { // newer drafts make the writer with a call
		if w, err = try(func() js.Value { return dg.Call("createWritable") }); err != nil {
			return fail(err)
		}
	}
	c.dw = w.Call("getWriter")
	go c.write(st.Get("writable").Call("getWriter"))
	go c.readStream(st.Get("readable").Call("getReader"))
	go c.readDatagrams(dg.Get("readable").Call("getReader"))
	go func() {
		_, _ = await(c.ctx, wt.Get("closed"))
		c.stop(ErrClosed)
	}()
	return c, nil
}

func (c *jsWT) stop(err error) {
	c.end(err)
	c.cancel()
}

func (c *jsWT) write(w js.Value) {
	for {
		select {
		case b := <-c.out:
			f := append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)
			if _, err := await(c.ctx, w.Call("write", toJS(f))); err != nil {
				c.stop(err)
				return
			}
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *jsWT) readStream(r js.Value) {
	var buf []byte
	for {
		v, err := await(c.ctx, r.Call("read"))
		if err != nil || v.Get("done").Bool() {
			c.stop(ErrClosed)
			return
		}
		buf = append(buf, fromJS(v.Get("value"))...)
		for len(buf) >= 4 {
			n := int(binary.BigEndian.Uint32(buf))
			if n > MaxMessage {
				c.stop(errors.New("message too long"))
				return
			}
			if len(buf) < 4+n {
				break
			}
			select {
			case c.in <- append([]byte(nil), buf[4:4+n]...):
			case <-c.done:
				return
			}
			buf = buf[4+n:]
		}
	}
}

func (c *jsWT) readDatagrams(r js.Value) {
	for {
		v, err := await(c.ctx, r.Call("read"))
		if err != nil || v.Get("done").Bool() {
			return
		}
		select {
		case c.in <- fromJS(v.Get("value")):
		default: // late anyway
		}
	}
}

func (c *jsWT) Send(b []byte) error {
	if c.closed() {
		return ErrClosed
	}
	select {
	case c.out <- append([]byte(nil), b...):
		return nil
	default:
		c.stop(ErrSlow)
		return ErrSlow
	}
}

func (c *jsWT) SendDatagram(b []byte) error {
	if c.closed() {
		return ErrClosed
	}
	if len(b) > c.max {
		return c.Send(b)
	}
	// Nobody waits for it, but a rejection must not go unhandled either.
	c.dw.Call("write", toJS(b)).Call("catch", c.ignore)
	return nil
}

func (c *jsWT) Close(reason string) {
	c.stop(ErrClosed)
	o := js.Global().Get("Object").New()
	o.Set("closeCode", 0)
	o.Set("reason", short(reason))
	_, _ = try(func() js.Value { return c.wt.Call("close", o) })
}

func (c *jsWT) Kind() string { return "WebTransport" }
