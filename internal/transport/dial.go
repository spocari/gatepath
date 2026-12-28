package transport

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Offer is the ways a server can be reached, best first.
type Offer struct {
	WebTransport string   `json:"webTransport,omitempty"` // https:// address
	Hashes       []string `json:"hashes,omitempty"`       // SHA-256 of its certificate, hex, if self-made
	WebSocket    string   `json:"webSocket,omitempty"`    // ws:// or wss:// address, or a path on the lobby's host
}

// Dial connects to a server, trying WebTransport first and falling back to
// the WebSocket.
func Dial(ctx context.Context, o Offer) (Conn, error) {
	var first error
	if o.WebTransport != "" && canWebTransport() {
		c, cancel := context.WithTimeout(ctx, 4*time.Second) // UDP may be blocked: don't wait long to find out
		conn, err := dialWebTransport(c, o.WebTransport, o.Hashes)
		cancel()
		if err == nil {
			return conn, nil
		}
		first = err
	}
	if o.WebSocket != "" {
		conn, err := DialWS(ctx, o.WebSocket)
		if err == nil {
			return conn, nil
		}
		return nil, errors.Join(first, err)
	}
	if first == nil {
		first = fmt.Errorf("the server offered no way in that works here")
	}
	return nil, first
}
