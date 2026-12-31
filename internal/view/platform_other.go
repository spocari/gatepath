//go:build !js

package view

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// terminal serves the game in a window, which is for development: it keeps
// nothing beyond the run.
type terminal map[string]string

func thisDevice() Device { return terminal{} }

func (t terminal) Load(k string) string { return t[k] }
func (t terminal) Save(k, v string)     { t[k] = v }

func (terminal) Ask(_ AskKind, what, was string, then func(string)) {
	fmt.Printf("%s [%s]: ", what, was)
	if s, err := bufio.NewReader(os.Stdin).ReadString('\n'); err == nil {
		then(strings.TrimSpace(s))
	}
}

func (terminal) Insets() (top, bottom int)             { return 0, 0 }
func (terminal) Account(lobby, session, _ string) bool { return false }

// SaveFile puts it in a folder of replays where the game was started.
func (terminal) SaveFile(name string, data []byte) error {
	const dir = "replays"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	to := filepath.Join(dir, filepath.Base(name))
	if err := os.WriteFile(to, data, 0o644); err != nil {
		return err
	}
	fmt.Println("saved", to)
	return nil
}

func (t terminal) OpenFile(then func([]byte, error)) {
	t.Ask("", "Replay to open (or drop one on the window)", "", func(s string) {
		if s = strings.Trim(s, `"'`); s != "" {
			then(os.ReadFile(s))
		}
	})
}
