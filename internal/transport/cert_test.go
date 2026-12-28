//go:build !js

package transport

import (
	"crypto/tls"
	"net"
	"testing"
	"time"
)

// A client takes the certificate the lobby named, and no other.
func TestTrusting(t *testing.T) {
	cert, hash, err := SelfSigned("10.0.0.7")
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := SelfSigned("10.0.0.7")
	if err != nil {
		t.Fatal(err)
	}
	try := func(hashes ...string) error {
		l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		go func() {
			if c, err := l.Accept(); err == nil {
				_ = c.(*tls.Conn).Handshake()
				_ = c.Close()
			}
		}()
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", l.Addr().String(), trusting(hashes))
		if err == nil {
			_ = c.Close()
		}
		return err
	}
	if err := try(other, hash); err != nil {
		t.Errorf("the named one: %v", err)
	}
	if try(other) == nil {
		t.Error("took one that wasn't named")
	}
	if try() == nil {
		t.Error("took one that nobody vouches for")
	}
}
