//go:build js

package view

import (
	"errors"
	"syscall/js"

	"gatepath/internal/replay"
)

// browser is the page the client runs in. web/index.html has the other half.
type browser struct{}

func thisDevice() Device { return browser{} }

func storage() js.Value {
	defer func() { _ = recover() }() // private windows may refuse even to look
	return js.Global().Get("localStorage")
}

func (browser) Load(k string) (v string) {
	defer func() { _ = recover() }()
	if x := storage().Call("getItem", "gatepath-"+k); x.Type() == js.TypeString {
		v = x.String()
	}
	return v
}

func (browser) Save(k, v string) {
	defer func() { _ = recover() }()
	storage().Call("setItem", "gatepath-"+k, v)
}

// Ask uses the browser's own box, which brings a phone's keyboard up as it
// should.
func (browser) Ask(_ AskKind, what, was string, then func(string)) {
	if v := js.Global().Call("prompt", what, was); v.Type() == js.TypeString {
		then(v.String())
	}
}

func (browser) Insets() (top, bottom int) {
	f := js.Global().Get("gatepathInsets")
	if f.Type() != js.TypeFunction {
		return 0, 0
	}
	v := f.Invoke()
	return v.Index(0).Int(), v.Index(1).Int()
}

// Account leaves the lobby to the page, which came from it.
func (browser) Account(_, session, name string) bool {
	f := js.Global().Get("gatepathAccount")
	if f.Type() != js.TypeFunction {
		return false
	}
	f.Invoke(session, name)
	return true
}

// SaveFile downloads it.
func (browser) SaveFile(name string, data []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the browser won't have it")
		}
	}()
	g := js.Global()
	b := g.Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(b, data)
	blob := g.Get("Blob").New([]any{b}, map[string]any{"type": "application/octet-stream"})
	at := g.Get("URL").Call("createObjectURL", blob)
	a := g.Get("document").Call("createElement", "a")
	a.Set("href", at)
	a.Set("download", name)
	a.Call("click")
	var free js.Func
	free = js.FuncOf(func(js.Value, []js.Value) any {
		g.Get("URL").Call("revokeObjectURL", at)
		free.Release()
		return nil
	})
	g.Call("setTimeout", free, 60000) // some browsers take their time to begin
	return nil
}

// picking keeps what the file box calls until it is opened anew: browsers
// don't all say that it was closed without a choice.
var picking []js.Func

func (browser) OpenFile(then func([]byte, error)) {
	for _, f := range picking {
		f.Release()
	}
	picking = nil
	on := func(f func(args []js.Value)) js.Func {
		x := js.FuncOf(func(_ js.Value, args []js.Value) any { f(args); return nil })
		picking = append(picking, x)
		return x
	}
	in := js.Global().Get("document").Call("createElement", "input")
	in.Set("type", "file")
	read := on(func(args []js.Value) {
		a := js.Global().Get("Uint8Array").New(args[0])
		b := make([]byte, a.Length())
		js.CopyBytesToGo(b, a)
		then(b, nil)
	})
	failed := on(func([]js.Value) { then(nil, errors.New("That file can't be read")) })
	in.Call("addEventListener", "change", on(func([]js.Value) {
		f := in.Get("files").Index(0)
		if !f.Truthy() {
			return
		}
		if f.Get("size").Float() > replay.MaxFile {
			then(nil, replay.ErrNone)
			return
		}
		f.Call("arrayBuffer").Call("then", read, failed)
	}))
	in.Call("click")
}
