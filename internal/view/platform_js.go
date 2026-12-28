//go:build js

package view

import "syscall/js"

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
