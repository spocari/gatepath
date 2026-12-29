package account

import (
	"slices"
	"strings"
)

// Friends are asked for by name and have to say yes. Only accounts can have
// them: a guest is somebody else in the next browser.

const (
	errNobody = Error("No account has that name.")
	errSelf   = Error("That is you.")
	errKnown  = Error("You are friends already.")
	errAsked  = Error("You have asked them already.")
	errMany   = Error("You have as many friends as there is room for.")
	errFull   = Error("They have too many requests waiting.")
)

// maxFriends is how many an account can have, those it has asked included,
// and how many requests can wait for its answer.
const maxFriends = 50

// Friend is somebody an account knows, or a request between the two.
type Friend struct {
	ID, Name string
	Asks     bool // they asked and wait for an answer
	Asked    bool // the account asked them
}

// with and without leave the old slice alone, so that it can be put back.
func with(ids []string, id string) []string { return append(slices.Clip(ids), id) }

func without(ids []string, id string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(x string) bool { return x == id })
}

// Friends lists an account's friends and requests: those who wait for an
// answer first, then by name.
func (s *Store) Friends(id string) []Friend {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.byID[id]
	if a == nil {
		return nil
	}
	var out []Friend
	add := func(ids []string, f Friend) {
		n := len(out)
		for _, x := range ids {
			if o := s.byID[x]; o != nil {
				f.ID, f.Name = x, o.Name
				out = append(out, f)
			}
		}
		slices.SortFunc(out[n:], func(a, b Friend) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
	}
	add(a.Asks, Friend{Asks: true})
	add(a.Friends, Friend{})
	add(a.Asked, Friend{Asked: true})
	return out
}

// Befriend asks somebody to be friends, or says yes if they have asked. It
// gives the other's id.
func (s *Store) Befriend(id, name string) (string, error) {
	return s.between(id, name, func(a, o *account) error {
		switch {
		case a == o:
			return errSelf
		case slices.Contains(a.Friends, o.ID):
			return errKnown
		case slices.Contains(a.Asked, o.ID):
			return errAsked
		case len(a.Friends)+len(a.Asked) >= maxFriends:
			return errMany
		case slices.Contains(a.Asks, o.ID): // who asked has kept a place free
			a.Asks, o.Asked = without(a.Asks, o.ID), without(o.Asked, a.ID)
			a.Friends, o.Friends = with(a.Friends, o.ID), with(o.Friends, a.ID)
		case len(o.Asks) >= maxFriends:
			return errFull
		default:
			a.Asked, o.Asks = with(a.Asked, o.ID), with(o.Asks, a.ID)
		}
		return nil
	})
}

// Unfriend ends a friendship, turns a request down or takes one back.
func (s *Store) Unfriend(id, name string) (string, error) {
	return s.between(id, name, func(a, o *account) error {
		a.Friends, o.Friends = without(a.Friends, o.ID), without(o.Friends, a.ID)
		a.Asks, o.Asked = without(a.Asks, o.ID), without(o.Asked, a.ID)
		a.Asked, o.Asks = without(a.Asked, o.ID), without(o.Asks, a.ID)
		return nil
	})
}

// between changes something between an account and the one with a name, and
// writes it down. If that fails nothing has changed.
func (s *Store) between(id, name string, change func(a, o *account) error) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, o := s.byID[id], s.byName[strings.ToLower(strings.TrimSpace(name))]
	if a == nil || o == nil {
		return "", errNobody
	}
	wasA, wasO := a.circle, o.circle
	if err := change(a, o); err != nil {
		return "", err
	}
	if err := s.save(); err != nil {
		a.circle, o.circle = wasA, wasO
		return "", err
	}
	return o.ID, nil
}
