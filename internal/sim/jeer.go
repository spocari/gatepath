package sim

// Players call them taunts: a face or a gesture over their hero that everybody
// sees, the other team too. It gets the hero off its mount, and does nothing
// else to the match. In the code they are jeers, since a taunt is already an effect that makes somebody attack.

// JeerKind is what a jeer says.
type JeerKind uint8

const (
	Laugh JeerKind = iota
	Bye            // off with you
	Yawn           // is that all?
	Dare           // come and get me
	Tears          // poor you
	JeerKinds
)

// Jeer has a seat's hero make one. The dead may too.
func (w *World) Jeer(seat int, k JeerKind) Refusal {
	if seat < 0 || seat >= len(w.Heroes) || k >= JeerKinds || w.Winner >= 0 {
		return NoAim
	}
	h := w.Heroes[seat].Hero
	if h.jeers < 1 || h.jeer != 0 {
		return NotReady
	}
	h.jeers--
	h.jeer = k + 1
	return OK
}

// stepJeers tells of new ones. Where the hero is isn't said: whoever sees it
// knows.
func (w *World) stepJeers() {
	r := &w.Data.Rules.Jeers
	for _, u := range w.Heroes {
		h := u.Hero
		h.jeers = min(r.Burst, h.jeers+w.Dt/r.Every)
		if h.jeer != 0 {
			w.dismount(u)
			w.emit(Event{Kind: EvJeer, Unit: u.ID, Arg: uint8(h.jeer - 1)})
			h.jeer, h.JeerAt = 0, w.Time
		}
	}
}
