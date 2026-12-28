package proto

import (
	"crypto/rand"
	"encoding/hex"

	"gatepath/internal/transport"
)

// LobbyRequest is what a client sends the lobby, JSON.
//
//	hello   Session, Name     first; Session finds a match again after a reload
//	queue   Anyone            matchmaking; again while in it changes Anyone
//	bots                      practice, bots in the other seats
//	create                    open a room on the lobby's own servers
//	join    Code
//	team    Team              in a room
//	hero    Hero              when picking heroes before a match
//	ready   Ready             when picking; the match starts once all are
//	start                     in a room, its leader only
//	here                      go on with a match that is on elsewhere
//	leave                     the queue, room or match; when picking, calls the match off
//
// Any of them may carry Hero, the one to start picking with.
type LobbyRequest struct {
	Type    string `json:"type"`
	Session string `json:"session,omitempty"`
	Name    string `json:"name,omitempty"`
	Hero    string `json:"hero,omitempty"`
	Code    string `json:"code,omitempty"`
	Team    int    `json:"team,omitempty"`
	Map     string `json:"map,omitempty"`    // for bots, create and map: a map's id, empty for any
	Anyone  bool   `json:"anyone,omitempty"` // meet players of any rating
	Ready   bool   `json:"ready,omitempty"`
	Version int    `json:"version,omitempty"`
}

// LobbyMember is somebody in a room.
type LobbyMember struct {
	Name   string `json:"name"`
	Team   int    `json:"team"`
	Leader bool   `json:"leader,omitempty"`
	You    bool   `json:"you,omitempty"`
}

// LobbyRoom is a custom game being put together.
type LobbyRoom struct {
	Code    string        `json:"code"`
	Host    string        `json:"host,omitempty"` // whose machine runs it; empty for the lobby's own
	Map     string        `json:"map,omitempty"`  // empty for any
	Members []LobbyMember `json:"members"`
}

// LobbyPick is the players of the next match picking their heroes.
type LobbyPick struct {
	Left  int         `json:"left"`            // milliseconds until the match starts
	Begun bool        `json:"begun,omitempty"` // it is starting: too late to change
	Team  int         `json:"team"`            // the player's own
	Map   string      `json:"map"`             // where it will be
	Seats []LobbySeat `json:"seats"`           // team 0's, then team 1's
}

// LobbySeat is somebody in the next match.
type LobbySeat struct {
	Name  string `json:"name"`
	Team  int    `json:"team"`
	Hero  string `json:"hero,omitempty"` // empty on the other team: that stays hidden
	Bot   bool   `json:"bot,omitempty"`
	Ready bool   `json:"ready,omitempty"`
	You   bool   `json:"you,omitempty"`
}

// LobbyTicket is the way into a match.
type LobbyTicket struct {
	Match  string          `json:"match"`
	Token  string          `json:"token"`
	Offer  transport.Offer `json:"offer"`
	Custom bool            `json:"custom,omitempty"`
	// Elsewhere says that the player is on it in another window or on another
	// device: join only once they ask for it here, with "here".
	Elsewhere bool `json:"elsewhere,omitempty"`
}

// LobbyStatus is what the lobby tells a client whenever something about it
// changes.
type LobbyStatus struct {
	State  string `json:"state"`            // idle, queue, room, pick, match
	Online int    `json:"online"`           // people connected
	Queued int    `json:"queued,omitempty"` // people waiting
	Waited int    `json:"waited,omitempty"` // seconds in the queue
	Reach  int    `json:"reach,omitempty"`  // how far from Rating the queue looks now; 0 anywhere
	BotsIn int    `json:"botsIn,omitempty"` // seconds until bots take the empty seats
	// Account is the name of the account signed in, empty for a guest.
	Account string       `json:"account,omitempty"`
	Rating  int          `json:"rating,omitempty"`
	Rank    string       `json:"rank,omitempty"`   // the name for Rating
	Games   int          `json:"games,omitempty"`  // that counted
	Change  int          `json:"change,omitempty"` // what the last of them did to Rating
	Room    *LobbyRoom   `json:"room,omitempty"`
	Pick    *LobbyPick   `json:"pick,omitempty"`
	Ticket  *LobbyTicket `json:"ticket,omitempty"`
	Error   string       `json:"error,omitempty"`
}

// AccountRequest is the body of a POST to /account/register, login, logout
// or reset. Session is the client's own, as in hello: it is what gets signed
// in or out.
type AccountRequest struct {
	Session  string `json:"session"`
	Name     string `json:"name,omitempty"`
	Password string `json:"password,omitempty"` // the new one, for reset
	Code     string `json:"code,omitempty"`     // for reset: the recovery code
}

// AccountAnswer is the answer: Error, or how things stand now.
type AccountAnswer struct {
	Error    string `json:"error,omitempty"`
	Name     string `json:"name,omitempty"`     // who is signed in
	Recovery string `json:"recovery,omitempty"` // a new recovery code, shown this once
}

// NewSession makes a random name for a client nobody can guess.
func NewSession() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
