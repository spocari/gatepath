package lobby

import "gatepath/internal/transport"

// Request is what a client sends the lobby, JSON.
//
//	hello   Session, Name     first; Session finds a match again after a reload
//	queue   Hero              matchmaking
//	bots    Hero              a match at once, bots in the other seats
//	create                    open a room on the lobby's own servers
//	join    Code
//	hero    Hero              in a room
//	team    Team              in a room
//	start                     in a room, its leader only
//	leave                     the queue, room or match
type Request struct {
	Type    string `json:"type"`
	Session string `json:"session,omitempty"`
	Name    string `json:"name,omitempty"`
	Hero    string `json:"hero,omitempty"`
	Code    string `json:"code,omitempty"`
	Team    int    `json:"team,omitempty"`
	Version int    `json:"version,omitempty"`
}

// Member is somebody in a room.
type Member struct {
	Name   string `json:"name"`
	Team   int    `json:"team"`
	Hero   string `json:"hero"`
	Leader bool   `json:"leader,omitempty"`
	You    bool   `json:"you,omitempty"`
}

// Room is a custom game being put together.
type Room struct {
	Code    string   `json:"code"`
	Host    string   `json:"host,omitempty"` // whose machine runs it; empty for the lobby's own
	Members []Member `json:"members"`
}

// Ticket is the way into a match.
type Ticket struct {
	Match  string          `json:"match"`
	Token  string          `json:"token"`
	Offer  transport.Offer `json:"offer"`
	Custom bool            `json:"custom,omitempty"`
}

// Status is what the lobby tells a client whenever something about it
// changes.
type Status struct {
	State  string  `json:"state"`            // idle, queue, room, match
	Online int     `json:"online"`           // people connected
	Queued int     `json:"queued,omitempty"` // people waiting
	Waited int     `json:"waited,omitempty"` // seconds in the queue
	Room   *Room   `json:"room,omitempty"`
	Ticket *Ticket `json:"ticket,omitempty"`
	Error  string  `json:"error,omitempty"`
}
