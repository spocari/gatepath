package lobby

import "gatepath/internal/proto"

// The messages are in proto, where the client can use them without this
// package.
type (
	Request = proto.LobbyRequest
	Member  = proto.LobbyMember
	Room    = proto.LobbyRoom
	Pick    = proto.LobbyPick
	Seat    = proto.LobbySeat
	Ticket  = proto.LobbyTicket
	Friend  = proto.LobbyFriend
	Party   = proto.LobbyParty
	Status  = proto.LobbyStatus

	PartyMember = proto.LobbyPartyMember
)
