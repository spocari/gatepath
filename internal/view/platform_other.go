//go:build !js

package view

import (
	"bufio"
	"fmt"
	"os"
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
