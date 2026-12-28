package view

import "testing"

func TestLobbyAddr(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.5":               "http://192.168.1.5:8080",
		" 192.168.1.5:9000/ ":       "http://192.168.1.5:9000",
		"http://192.168.1.5":        "http://192.168.1.5",
		"MyPC":                      "http://mypc:8080",
		"mypc.local":                "http://mypc.local:8080",
		"[fd00::5]":                 "http://[fd00::5]:8080",
		"play.example.com":          "https://play.example.com",
		"play.example.com:8080":     "http://play.example.com:8080",
		"play.example.com:443":      "https://play.example.com:443",
		"https://play.example.com/": "https://play.example.com",
		"":                          "",
		"ftp://play.example.com":    "",
		"not an address":            "",
		"http://":                   "",
	} {
		if got, ok := lobbyAddr(in); got != want || ok != (want != "") {
			t.Errorf("%q became %q, not %q", in, got, want)
		}
	}
}
