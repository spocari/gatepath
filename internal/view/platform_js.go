//go:build js

package view

import "syscall/js"

// What the client asks of the browser it runs in. web/index.html has the
// other half.

func storage() js.Value {
	defer func() { _ = recover() }() // private windows may refuse even to look
	return js.Global().Get("localStorage")
}

func load(k string) (v string) {
	defer func() { _ = recover() }()
	if x := storage().Call("getItem", "gatepath-"+k); x.Type() == js.TypeString {
		v = x.String()
	}
	return v
}

func save(k, v string) {
	defer func() { _ = recover() }()
	storage().Call("setItem", "gatepath-"+k, v)
}

// prompt asks for a line of text with the browser's own box, which brings a
// phone's keyboard up as it should.
func prompt(what, was string) (string, bool) {
	v := js.Global().Call("prompt", what, was)
	if v.Type() != js.TypeString {
		return "", false
	}
	return v.String(), true
}

// insets is the room at the top and bottom of the screen that a notch or a
// home bar takes.
func insets() (top, bottom int) {
	f := js.Global().Get("gatepathInsets")
	if f.Type() != js.TypeFunction {
		return 0, 0
	}
	v := f.Invoke()
	return v.Index(0).Int(), v.Index(1).Int()
}

// account opens the page's sign-in form, or for somebody signed in the one
// to sign out.
func account(session, name string) bool {
	f := js.Global().Get("gatepathAccount")
	if f.Type() != js.TypeFunction {
		return false
	}
	f.Invoke(session, name)
	return true
}
