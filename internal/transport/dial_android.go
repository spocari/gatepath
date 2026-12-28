//go:build android && !noquic

package transport

import (
	"context"

	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

// The app speaks WebTransport itself, on plain http lobbies too, where
// browsers don't. Built with -tags noquic it uses the WebSocket only.
func canWebTransport() bool { return true }

func dialWebTransport(ctx context.Context, addr string, hashes []string) (Conn, error) {
	t := trusting(hashes)
	t.NextProtos = []string{http3.NextProtoH3}
	d := webtransport.Transport{TLSClientConfig: t, QUICConfig: quicConfig()}
	_, s, err := d.Dial(ctx, addr, nil)
	if err != nil {
		return nil, err
	}
	st, err := s.OpenStreamSync(ctx)
	if err != nil {
		_ = s.CloseWithError(1, "no stream")
		return nil, err
	}
	return newWT(s, st), nil
}
