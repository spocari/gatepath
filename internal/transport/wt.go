//go:build !js && !noquic

package transport

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/quic-go/webtransport-go"
)

// HaveQUIC says whether this build can serve WebTransport. Build with
// -tags noquic to leave it out.
const HaveQUIC = true

// quicConfig has the two extensions that WebTransport needs from QUIC.
func quicConfig() *quic.Config {
	return &quic.Config{
		MaxIdleTimeout: 15 * time.Second, KeepAlivePeriod: 5 * time.Second,
		EnableDatagrams: true, EnableStreamResetPartialDelivery: true,
	}
}

// ServeWebTransport serves sessions at /wt on a UDP socket until ctx ends,
// handing each to serve, which may take as long as the session lasts.
func ServeWebTransport(ctx context.Context, udp net.PacketConn, cert tls.Certificate, serve func(Conn)) error {
	mux := http.NewServeMux()
	h3 := &http3.Server{
		Handler:    mux,
		TLSConfig:  &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{http3.NextProtoH3}, MinVersion: tls.VersionTLS13},
		QUICConfig: quicConfig(),
	}
	webtransport.ConfigureHTTP3Server(h3) // tells clients that there is WebTransport here
	// Any page may connect: what lets a client in is its token, not where
	// its page came from.
	s := &webtransport.Server{H3: h3, CheckOrigin: func(*http.Request) bool { return true }}
	mux.HandleFunc("/wt", func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.Upgrade(w, r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		actx, cancel := context.WithTimeout(ctx, 5*time.Second)
		st, err := sess.AcceptStream(actx)
		cancel()
		if err != nil {
			_ = sess.CloseWithError(1, "no stream")
			return
		}
		serve(newWT(sess, st))
	})
	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()
	err := s.Serve(udp)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

type wtConn struct {
	s    *webtransport.Session
	st   *webtransport.Stream
	out  chan []byte
	in   chan []byte
	done chan struct{}
	once sync.Once
	err  error
}

func newWT(s *webtransport.Session, st *webtransport.Stream) *wtConn {
	c := &wtConn{s: s, st: st, out: make(chan []byte, 512), in: make(chan []byte, 256), done: make(chan struct{})}
	go c.write()
	go c.readStream()
	go c.readDatagrams()
	return c
}

func (c *wtConn) end(err error, reason string) {
	c.once.Do(func() {
		c.err = err
		close(c.done)
		go func() {
			time.Sleep(200 * time.Millisecond) // let the last messages out
			_ = c.s.CloseWithError(0, reason)
		}()
	})
}

func (c *wtConn) write() {
	put := func(b []byte) bool {
		if _, err := c.st.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...)); err != nil {
			c.end(err, "")
			return false
		}
		return true
	}
	for {
		select {
		case b := <-c.out:
			if !put(b) {
				return
			}
		case <-c.done:
			for {
				select {
				case b := <-c.out:
					if !put(b) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

func (c *wtConn) readStream() {
	for {
		var h [4]byte
		if _, err := io.ReadFull(c.st, h[:]); err != nil {
			c.end(err, "")
			return
		}
		n := binary.BigEndian.Uint32(h[:])
		if n > MaxMessage {
			c.end(errors.New("message too long"), "message too long")
			return
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(c.st, b); err != nil {
			c.end(err, "")
			return
		}
		select {
		case c.in <- b:
		case <-c.done:
			return
		}
	}
}

func (c *wtConn) readDatagrams() {
	for {
		b, err := c.s.ReceiveDatagram(c.s.Context())
		if err != nil {
			c.end(err, "")
			return
		}
		select {
		case c.in <- b:
		default:
		}
	}
}

func (c *wtConn) Send(b []byte) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	select {
	case c.out <- append([]byte(nil), b...):
		return nil
	default:
		c.end(ErrSlow, "too slow")
		return ErrSlow
	}
}

func (c *wtConn) SendDatagram(b []byte) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	var long *quic.DatagramTooLargeError
	if err := c.s.SendDatagram(b); errors.As(err, &long) {
		return c.Send(b)
	}
	return nil
}

func (c *wtConn) Recv(ctx context.Context) ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	default:
	}
	select {
	case b := <-c.in:
		return b, nil
	case <-c.done:
		return nil, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *wtConn) Close(reason string) { c.end(ErrClosed, reason) }
func (c *wtConn) Kind() string        { return "WebTransport" }
