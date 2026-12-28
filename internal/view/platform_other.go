//go:build !js

package view

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

var kept = map[string]string{}

func load(k string) string { return kept[k] }
func save(k, v string)     { kept[k] = v }

// prompt asks in the terminal: desktop builds are for development.
func prompt(what, was string) (string, bool) {
	fmt.Printf("%s [%s]: ", what, was)
	s, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(s), err == nil
}

func insets() (top, bottom int) { return 0, 0 }

// account has no form to open: accounts are the page's business.
func account(session, name string) bool { return false }
