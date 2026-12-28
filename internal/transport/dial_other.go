//go:build !js

package transport

import (
	"context"
	"errors"
)

// Desktop builds are for development and use the WebSocket.
func canWebTransport() bool { return false }

func dialWebTransport(context.Context, string, []string) (Conn, error) {
	return nil, errors.New("no WebTransport here")
}
