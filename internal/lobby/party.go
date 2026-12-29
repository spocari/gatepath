package lobby

import (
	"errors"
	"slices"
	"strings"
	"time"

	"gatepath/internal/account"
)

// Friends see when each other are here and can ask each other into a party.
// A party looks for a match, practices and goes into rooms together, on one
// team. Its leader says where to. It belongs to accounts, not connections,
// so it outlasts a reload and a match.

const (
	absence = time.Minute     // how long a party keeps the place of somebody whose connection broke
	askFor  = 2 * time.Minute // how long an invitation stands
)

type party struct {
	mates   []*mate // the first is the leader
	invites []*invite
}

type mate struct {
	key, name string
	gone      time.Time // since when they have had no connection; zero if they have
}

type invite struct {
	to         *party
	key, name  string // who is invited
	by, byName string
	ends       time.Time
}

func (pt *party) mate(key string) int {
	return slices.IndexFunc(pt.mates, func(m *mate) bool { return m.key == key })
}

// follows reports whether somebody is in a party that another leads.
func (l *Lobby) follows(key string) bool {
	pt := l.parties[key]
	return pt != nil && pt.mates[0].key != key
}

// updateKey updates a player wherever they are connected.
func (l *Lobby) updateKey(key string) {
	for _, p := range l.here[key] {
		l.update(p)
	}
}

// sayTo has a player told something the next time they are updated.
func (l *Lobby) sayTo(key, what string) {
	if what == "" {
		return
	}
	for _, p := range l.here[key] {
		p.err = what
	}
}

func (l *Lobby) updateParty(pt *party) {
	for _, m := range pt.mates {
		l.updateKey(m.key)
	}
	for _, v := range pt.invites {
		l.updateKey(v.key)
	}
}

// playing reports whether somebody is in a match, or picking heroes for one.
func (l *Lobby) playing(key string) bool { return l.byKey[key] != nil || l.picking[key] != nil }

// tellFriends updates a player's friends who are here, when the player
// comes, goes or starts or ends a match.
func (l *Lobby) tellFriends(key string) {
	for _, f := range l.cfg.Accounts.Friends(key) {
		if !f.Asks && !f.Asked {
			l.updateKey(f.ID)
		}
	}
}

// friends is a player's friends as they may see them: whether somebody is
// here only shows once both have said yes.
func (l *Lobby) friends(key string) []Friend {
	var here, away []Friend
	for _, f := range l.cfg.Accounts.Friends(key) {
		x := Friend{Name: f.Name, Asks: f.Asks, Asked: f.Asked}
		if !f.Asks && !f.Asked && len(l.here[f.ID]) > 0 {
			x.Online, x.Playing = true, l.playing(f.ID)
		}
		if x.Asks || x.Online {
			here = append(here, x)
		} else {
			away = append(away, x)
		}
	}
	return append(here, away...)
}

// partyOf is a player's party as its members see it.
func (l *Lobby) partyOf(key string) *Party {
	pt := l.parties[key]
	if pt == nil {
		return nil
	}
	v := &Party{}
	for i, m := range pt.mates {
		v.Members = append(v.Members, PartyMember{Name: m.name, Leader: i == 0, You: m.key == key, Away: len(l.here[m.key]) == 0})
	}
	for _, x := range pt.invites {
		v.Invited = append(v.Invited, x.name)
	}
	return v
}

// befriend does what somebody asks about friends and parties, and says
// whether that was it. l.mu is held.
func (l *Lobby) befriend(p *player, q Request) bool {
	switch q.Type {
	case "friend", "unfriend", "invite", "accept", "decline", "quit", "remove":
	default:
		return false
	}
	if !p.account {
		p.err = "Sign in to have friends."
		return true
	}
	name := strings.TrimSpace(q.Name)
	switch q.Type {
	case "friend", "unfriend":
		if !l.limits.friends.take(p.key) {
			p.err = "Too many requests. Wait a few minutes."
			break
		}
		do := l.cfg.Accounts.Befriend
		if q.Type == "unfriend" {
			do = l.cfg.Accounts.Unfriend
		}
		other, err := do(p.key, name)
		var said account.Error
		switch {
		case errors.As(err, &said):
			p.err = string(said)
		case err != nil:
			l.cfg.Log("friends: " + err.Error())
			p.err = "The server couldn't save that. Try again later."
		default:
			l.updateKey(other)
			l.updateKey(p.key)
		}
	case "invite":
		l.invite(p, name)
	case "accept", "decline":
		i := slices.IndexFunc(l.invited[p.key], func(v *invite) bool { return strings.EqualFold(v.byName, name) })
		if i < 0 {
			p.err = "That invitation is over."
			break
		}
		v := l.invited[p.key][i]
		if q.Type == "accept" {
			l.joinParty(p, v)
			break
		}
		l.uninvite(v)
		l.sayTo(v.by, p.name+" can't join now.")
		l.tidy(v.to)
	case "quit":
		l.quit(p.key, "")
	case "remove":
		pt := l.parties[p.key]
		if pt == nil || pt.mates[0].key != p.key {
			break
		}
		if i := slices.IndexFunc(pt.mates, func(m *mate) bool { return strings.EqualFold(m.name, name) }); i > 0 {
			l.quit(pt.mates[i].key, "You were taken out of the party.")
		}
	}
	return true
}

// invite asks a friend into the player's party, which begins with that if
// there is none.
func (l *Lobby) invite(p *player, name string) {
	fs := l.cfg.Accounts.Friends(p.key)
	i := slices.IndexFunc(fs, func(f account.Friend) bool { return !f.Asks && !f.Asked && strings.EqualFold(f.Name, name) })
	if i < 0 {
		p.err = "You can only invite friends."
		return
	}
	f, pt := fs[i], l.parties[p.key]
	switch {
	case pt != nil && pt.mate(f.ID) >= 0:
		return
	case pt != nil && slices.ContainsFunc(pt.invites, func(v *invite) bool { return v.key == f.ID }):
		return
	case len(l.here[f.ID]) == 0:
		p.err = f.Name + " isn't here."
		return
	case l.playing(f.ID):
		p.err = f.Name + " is in a match."
		return
	case pt != nil && len(pt.mates)+len(pt.invites) >= l.cfg.Set.Rules.TeamSize:
		p.err = "Your party is full."
		return
	case !l.limits.invites.take(p.key):
		p.err = "Too many invitations. Wait a moment."
		return
	}
	if pt == nil {
		pt = &party{mates: []*mate{{key: p.key, name: p.name}}}
		l.parties[p.key] = pt
	}
	v := &invite{to: pt, key: f.ID, name: f.Name, by: p.key, byName: p.name, ends: time.Now().Add(askFor)}
	pt.invites = append(pt.invites, v)
	l.invited[f.ID] = append(l.invited[f.ID], v)
	l.updateParty(pt)
}

// uninvite forgets an invitation and updates who had it.
func (l *Lobby) uninvite(v *invite) {
	is := func(x *invite) bool { return x == v }
	v.to.invites = slices.DeleteFunc(v.to.invites, is)
	if l.invited[v.key] = slices.DeleteFunc(l.invited[v.key], is); len(l.invited[v.key]) == 0 {
		delete(l.invited, v.key)
	}
	l.updateKey(v.key)
}

// joinParty takes an invitation up.
func (l *Lobby) joinParty(p *player, v *invite) {
	pt := v.to
	l.uninvite(v)
	l.quit(p.key, "") // the one they were in, if any
	// Both looked for a match as they were before.
	for _, key := range []string{p.key, pt.mates[0].key} {
		l.stopLooking(key, p.name+" joined the party.")
	}
	pt.mates = append(pt.mates, &mate{key: p.key, name: p.name})
	l.parties[p.key] = pt
	l.updateParty(pt)
}

// quit takes a player out of their party, telling them why if it wasn't
// their own idea.
func (l *Lobby) quit(key, why string) {
	pt := l.parties[key]
	if pt == nil {
		return
	}
	i := pt.mate(key)
	name := pt.mates[i].name
	l.stopLooking(key, name+" left the party.")
	delete(l.parties, key)
	pt.mates = slices.Delete(pt.mates, i, i+1)
	for _, v := range slices.Clone(pt.invites) {
		if v.by == key {
			l.uninvite(v)
		}
	}
	if why != "" {
		l.sayTo(key, why)
	}
	l.updateKey(key)
	for _, m := range pt.mates {
		l.sayTo(m.key, name+" left the party.")
	}
	l.tidy(pt)
}

// tidy ends a party that is down to one and waits for nobody, and updates
// those in it.
func (l *Lobby) tidy(pt *party) {
	if len(pt.mates) == 1 && len(pt.invites) == 0 {
		key := pt.mates[0].key
		delete(l.parties, key)
		l.updateKey(key)
		return
	}
	l.updateParty(pt)
}

// watchParties lets invitations run out, and gives the places of people up
// who have been gone for too long.
func (l *Lobby) watchParties() {
	now := time.Now()
	seen := map[*party]bool{}
	for _, pt := range l.parties {
		seen[pt] = true
	}
	for pt := range seen {
		for _, v := range slices.Clone(pt.invites) {
			if now.After(v.ends) {
				l.uninvite(v)
				l.tidy(pt)
			}
		}
		for _, m := range slices.Clone(pt.mates) {
			if len(l.here[m.key]) > 0 {
				m.gone = time.Time{}
			} else if m.gone.IsZero() {
				m.gone = now
			} else if now.Sub(m.gone) > absence {
				l.quit(m.key, "")
			}
		}
	}
}

// waiting is the connection somebody is in the queue with, or nil. A party
// is there with one connection of each member, and the others show it too.
func (l *Lobby) waiting(p *player) *player {
	if slices.Contains(l.queue, p) {
		return p
	}
	if l.parties[p.key] != nil {
		if i := slices.IndexFunc(l.queue, func(o *player) bool { return o.key == p.key }); i >= 0 {
			return l.queue[i]
		}
	}
	return nil
}

// stopLooking takes somebody out of the queue, and their party with them:
// it plays together or not at all. The others are told why, unless that is
// empty.
func (l *Lobby) stopLooking(key, why string) {
	if !slices.ContainsFunc(l.queue, func(p *player) bool { return p.key == key }) {
		return
	}
	pt := l.parties[key]
	l.queue = slices.DeleteFunc(l.queue, func(p *player) bool {
		return p.key == key || pt != nil && pt.mate(p.key) >= 0
	})
	l.updateKey(key)
	if pt == nil {
		return
	}
	for _, m := range pt.mates {
		if m.key != key {
			l.sayTo(m.key, why)
			l.updateKey(m.key)
		}
	}
}

// free takes somebody out of the queue and rooms, whichever connection they
// went there with. A leader who goes elsewhere takes the party along, which
// sees that for itself.
func (l *Lobby) free(p *player) {
	if l.parties[p.key] == nil {
		l.leave(p)
		return
	}
	why := ""
	if l.follows(p.key) {
		why = p.name + " stopped looking for a match."
	}
	l.stopLooking(p.key, why)
	for _, o := range slices.Clone(l.here[p.key]) {
		if o.room != nil {
			l.leave(o)
			l.update(o)
		}
	}
}

// bring gathers those who go where a player goes: themselves and, if they
// lead a party, the rest of it, a connection each. If they can't go now p is
// told why, and bring gives nobody.
func (l *Lobby) bring(p *player) []*player {
	ps := []*player{p}
	pt := l.parties[p.key]
	if pt == nil {
		return ps
	}
	if l.follows(p.key) {
		p.err = "The leader of your party starts."
		return nil
	}
	for _, m := range pt.mates[1:] {
		o := l.here[m.key]
		switch {
		case len(o) == 0:
			p.err = m.name + " isn't here just now."
			return nil
		case l.playing(m.key):
			p.err = m.name + " is still in a match."
			return nil
		}
		ps = append(ps, o[len(o)-1]) // where they came last
	}
	return ps
}

// together reports whether all of a member's party is in a draft and still
// there, so that it can go back to the queue as it was. Whoever has no party
// is.
func (l *Lobby) together(d *draft, key string, left *member) bool {
	pt := l.parties[key]
	if pt == nil {
		return true
	}
	return !slices.ContainsFunc(pt.mates, func(x *mate) bool {
		i := slices.IndexFunc(d.members, func(m *member) bool { return m.key == x.key })
		return i < 0 || d.members[i] == left || l.reached(d.members[i]) == nil
	})
}
