package lobby

import "gatepath/internal/proto"

// The messages are in proto, where the client can use them without this
// package.
type (
	Request = proto.LobbyRequest
	Member  = proto.LobbyMember
	Room    = proto.LobbyRoom
	Ticket  = proto.LobbyTicket
	Status  = proto.LobbyStatus
)
