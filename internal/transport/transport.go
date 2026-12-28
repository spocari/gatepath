// Package transport carries messages between a client and a server.
//
// Browsers can't open UDP sockets, so there are two ways in:
//
//   - WebTransport: QUIC, so UDP, with real datagrams. Needs a page from
//     https or localhost.
//   - WebSocket: TCP, for browsers or networks without the first, and for
//     matches relayed through the lobby. Datagrams still arrive, only late
//     instead of never.
//
// Everything above this package sees a Conn and can't tell which it is.
package transport

import (
	"context"
	"errors"
	"io"
	"sync"
)

// MaxMessage is the longest message a Conn takes in.
const MaxMessage = 1 << 20

// ErrClosed is returned once a Conn is closed.
var ErrClosed = errors.New("connection closed")

// ErrSlow closes a Conn whose other end doesn't keep up.
var ErrSlow = errors.New("the other side is too slow")

// Conn is a connection carrying whole messages.
type Conn interface {
	// Send sends a message that arrives, in order, unless the connection
	// ends. It does not wait for the network.
	Send(b []byte) error
	// SendDatagram sends a message that may be lost or arrive out of order.
	SendDatagram(b []byte) error
	// Recv waits for the next message of either sort.
	Recv(ctx context.Context) ([]byte, error)
	// Close ends the connection, telling the other side why if it can.
	Close(reason string)
	// Kind names the transport, for the player to see.
	Kind() string
}

// Pipe returns two ends of a connection within one program, for tests and
// for playing offline. drop, if not nil, says which datagrams to lose.
func Pipe(drop func() bool) (Conn, Conn) {
	ab, ba := make(chan []byte, 1024), make(chan []byte, 1024)
	done := make(chan struct{})
	once := &sync.Once{}
	return &pipe{ab, ba, done, once, drop}, &pipe{ba, ab, done, once, drop}
}

type pipe struct {
	out  chan<- []byte
	in   <-chan []byte
	done chan struct{}
	once *sync.Once
	drop func() bool
}

func (p *pipe) Send(b []byte) error {
	select {
	case <-p.done:
		return ErrClosed
	default:
	}
	select {
	case p.out <- append([]byte(nil), b...):
		return nil
	default:
		p.Close("")
		return ErrSlow
	}
}

func (p *pipe) SendDatagram(b []byte) error {
	if p.drop != nil && p.drop() {
		return nil
	}
	select {
	case p.out <- append([]byte(nil), b...):
	default:
	}
	return nil
}

func (p *pipe) Recv(ctx context.Context) ([]byte, error) {
	select {
	case b := <-p.in:
		return b, nil
	default:
	}
	select {
	case b := <-p.in:
		return b, nil
	case <-p.done:
		return nil, io.EOF
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (p *pipe) Close(string) { p.once.Do(func() { close(p.done) }) }
func (p *pipe) Kind() string { return "local" }
