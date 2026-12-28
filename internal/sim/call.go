package sim

import "gatepath/internal/nav"

// Players call them pings: a mark on the map that tells one's own team
// something without words. In the code they are calls, since proto.Ping
// already measures the network.

// CallKind is what a call says.
type CallKind uint8

const (
	Look    CallKind = iota // look here
	Help                    // come and help
	Defend                  // hold this
	Attack                  // go for this
	Retreat                 // get away from here
	CallKinds
)

// Call is a ping still fresh.
type Call struct {
	ID   int // counted up from 1
	Kind CallKind
	Seat int
	Team int
	Pos  Vec
	On   uint16 // the unit it was put on, 0 for the ground
	At   float64
	// Taken is set once somebody answered.
	Taken bool
}

// Heed is how long bots act on a kind of call.
func (w *World) Heed(k CallKind) float64 {
	p := &w.Data.Rules.Pings
	return [CallKinds]float64{p.Look, p.Help, p.Defend, p.Attack, p.Retreat}[k]
}

// Call makes one for a seat's team. The dead may call too: they have the
// time to look around.
func (w *World) Call(seat int, k CallKind, at Vec, on uint16) Refusal {
	if seat < 0 || seat >= len(w.Heroes) || k >= CallKinds || !nav.Finite(at) || w.Winner >= 0 {
		return NoAim
	}
	u := w.Heroes[seat]
	if u.Hero.calls < 1 {
		return NotReady
	}
	u.Hero.calls--
	if v := w.Unit(on); v != nil && v.Alive && v.Seen[u.Team] && v != u {
		at = v.Pos()
	} else {
		on = 0
	}
	at.X, at.Y = max(0, min(float64(w.Grid.W), at.X)), max(0, min(float64(w.Grid.H), at.Y))
	w.callID++
	w.Calls = append(w.Calls, Call{ID: w.callID, Kind: k, Seat: seat, Team: u.Team, Pos: at, On: on, At: w.Time})
	return OK
}

// Answer has a seat's hero say that it acts on a call.
func (w *World) Answer(seat, id int) {
	for i := range w.Calls {
		if c := &w.Calls[i]; c.ID == id {
			c.Taken = true
			w.emit(Event{Kind: EvAnswer, Unit: w.Heroes[seat].ID, Arg: uint8(c.Kind), Pos: w.Heroes[seat].Pos()})
		}
	}
}

// stepCalls tells of new calls and forgets old ones.
func (w *World) stepCalls() {
	p := &w.Data.Rules.Pings
	for _, u := range w.Heroes {
		u.Hero.calls = min(p.Burst, u.Hero.calls+w.Dt/p.Every)
	}
	keep := w.Calls[:0]
	for _, c := range w.Calls {
		if c.ID > w.toldID {
			w.toldID = c.ID
			w.emit(Event{Kind: EvCall, Unit: w.Heroes[c.Seat].ID, Src: c.On, Arg: uint8(c.Kind), Pos: c.Pos})
		}
		if w.Time-c.At < w.Heed(c.Kind) {
			keep = append(keep, c)
		}
	}
	w.Calls = keep
}
