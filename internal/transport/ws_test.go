//go:build !js

package transport

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func pair(t *testing.T) (client, server Conn) {
	t.Helper()
	ch := make(chan Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := AcceptWS(w, r, false)
		if err != nil {
			t.Error(err)
			return
		}
		ch <- c
	}))
	t.Cleanup(s.Close)
	c, err := DialWS(context.Background(), "ws"+strings.TrimPrefix(s.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	return c, <-ch
}

func recv(t *testing.T, c Conn) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := c.Recv(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWebSocket(t *testing.T) {
	a, b := pair(t)
	for _, n := range []int{0, 1, 125, 126, 65535, 65536, 400000} {
		m := bytes.Repeat([]byte{7, 9, 200}, n/3+1)[:n]
		if err := a.Send(m); err != nil {
			t.Fatal(err)
		}
		if got := recv(t, b); !bytes.Equal(got, m) {
			t.Fatalf("%d bytes up came out as %d", n, len(got))
		}
		if err := b.Send(m); err != nil {
			t.Fatal(err)
		}
		if got := recv(t, a); !bytes.Equal(got, m) {
			t.Fatalf("%d bytes down came out as %d", n, len(got))
		}
	}
	_ = b.Send([]byte("last"))
	b.Close("match over")
	if string(recv(t, a)) != "last" {
		t.Error("lost the message before closing")
	}
	_, err := a.Recv(context.Background())
	if err == nil || !strings.Contains(err.Error(), "match over") {
		t.Errorf("closing said %v", err)
	}
}

func TestWebSocketRefusesOtherSites(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := AcceptWS(w, r, false); err == nil {
			t.Error("let another site in")
		}
	}))
	defer s.Close()
	r, _ := http.NewRequest("GET", s.URL, nil)
	for k, v := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13",
		"Sec-WebSocket-Key": "AAAAAAAAAAAAAAAAAAAAAA==", "Origin": "https://elsewhere.example"} {
		r.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Error(resp.Status)
	}
}

func TestRelay(t *testing.T) {
	a, ra := pair(t)
	b, rb := pair(t)
	done := make(chan bool)
	go func() { Relay(context.Background(), ra, rb, nil); close(done) }()
	_ = a.Send([]byte("hi"))
	if string(recv(t, b)) != "hi" {
		t.Error("lost on the way")
	}
	_ = b.Send([]byte("yes"))
	if string(recv(t, a)) != "yes" {
		t.Error("lost on the way back")
	}
	a.Close("")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the relay outlived its client")
	}
	if _, err := b.Recv(context.Background()); err == nil {
		t.Error("the host wasn't told")
	}
}
