package view

// Device is what the client asks of whatever it runs on, a screen and a
// speaker aside.
type Device interface {
	// Load gives back what Save kept, in this run or an earlier one.
	Load(key string) string
	Save(key, value string)
	// Ask asks the player for a line of text. If they give one, then is
	// called with it from inside App.Update, at once or later.
	Ask(kind AskKind, what, was string, then func(string))
	// Insets is the room at the top and bottom of the screen that a notch or
	// a home bar takes, in the units Layout gets.
	Insets() (top, bottom int)
	// Account opens a form to sign in at a lobby, or, for somebody signed in
	// under a name, to sign out. False means that there is none here.
	Account(lobby, session, name string) bool
	// SaveFile gives the player a file to keep. Where the player is asked
	// for a place first, it doesn't wait for that.
	SaveFile(name string, data []byte) error
	// OpenFile has the player choose a file. If they do, then is called with
	// what is in it, or why it can't be read, from any goroutine.
	OpenFile(then func([]byte, error))
}

// AskKind helps a phone bring up the right keyboard.
type AskKind string

const (
	AskName    AskKind = "name"
	AskCode    AskKind = "code"    // of a room
	AskAddress AskKind = "address" // of a lobby
)
