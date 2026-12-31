package nav

import "math"

// OrderKind is a way of telling a hero what to do.
type OrderKind uint8

const (
	Idle       OrderKind = iota // stand, and attack what comes in reach
	Dir                         // walk in direction At (a thumb stick)
	Point                       // walk to At
	AttackMove                  // walk to At, attacking what comes in reach
	Attack                      // attack Target, following it
	Stop                        // stand and do nothing
	Home                        // stand and return to spawn; Target tells one try from the next
	Mount                       // stand and mount up; Target as for Home
)

// Order is what a player last told their hero to do. It stays in force
// until the next.
type Order struct {
	Kind   OrderKind
	At     Vec
	Target uint16
}

// Finite reports whether v is an ordinary point.
func Finite(v Vec) bool {
	return math.Abs(v.X) < 1e4 && math.Abs(v.Y) < 1e4 // false for NaN too
}

// Valid reports whether the order makes sense; they come off the network.
func (o Order) Valid() bool { return o.Kind <= Mount && Finite(o.At) }
