package view

import (
	"bytes"
	"errors"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/replay"
)

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{
		"Twin Roads":                     "twinroads",
		"../..\\x:y*?":                   "xy",
		"":                               "match",
		"月":                              "match",
		"abcdefghijklmnopqrstuvwxyz0123": "abcdefghijklmnopqrstuvwx",
	} {
		if got := fileName(in); got != want {
			t.Errorf("%q became %q, not %q", in, got, want)
		}
	}
}

func TestClockAt(t *testing.T) {
	r := &data.Rules{TickRate: 30, WarmUp: 10}
	for tick, want := range map[float64]string{0: "0:00", 299: "0:00", 329: "0:00", 330: "0:01", 30 * 75: "1:05"} {
		if got := clockAt(r, tick); got != want {
			t.Errorf("tick %g: %s, not %s", tick, got, want)
		}
	}
}

type endless struct{}

func (endless) Read(b []byte) (int, error) { return len(b), nil }

// A file that is far too long isn't read to its end.
func TestReadReplay(t *testing.T) {
	if b, err := readReplay(bytes.NewReader([]byte("abc"))); err != nil || string(b) != "abc" {
		t.Errorf("%q, %v", b, err)
	}
	if _, err := readReplay(endless{}); !errors.Is(err, replay.ErrNone) {
		t.Errorf("endless: %v", err)
	}
}
