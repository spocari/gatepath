//go:build !js && noquic

package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
)

// HaveQUIC says whether this build can serve WebTransport.
const HaveQUIC = false

// ServeWebTransport is left out of this build.
func ServeWebTransport(context.Context, net.PacketConn, tls.Certificate, func(Conn)) error {
	return errors.New("built without QUIC")
}
