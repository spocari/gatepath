// Command build holds the project's gobl tasks. From the project's folder:
//
//	go -C tools/build run .        lists them
//	go -C tools/build run . watch  builds, serves, and does so again on changes
package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	. "github.com/kettek/gobl"
)

func main() {
	root()
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	lobby := filepath.Join("bin", "lobby"+exe)

	// The browser build: web/dist, which the lobby serves.
	Task("wasm").
		Env("GOOS=js", "GOARCH=wasm").
		Exec("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "web/dist/client.wasm", "./cmd/client")
	Task("pack").
		Exec("go", "run", "./tools/pack")
	Task("web").
		Run("wasm").
		Run("pack")

	// bin/lobby and bin/match.
	Task("servers").
		Exec("go", "build", "-trimpath", "-o", "bin/", "./cmd/lobby", "./cmd/match")
	Task("all").
		Run("web").
		Run("servers")

	// run plays as in production, each match a process of its own. serve
	// keeps matches inside the lobby, so that watch leaves none behind.
	Task("run").
		Run("all").
		Exec(lobby)
	Task("serve").
		Exec(lobby, "-inprocess", "-bots-after", "5s")
	Task("watch").
		Watch("cmd/*/*.go", "internal/*/*", "internal/data/heroes/*", "maps/*/*", "assets/*", "web/*.*").
		Run("web").
		Run("servers").
		Run("serve")

	// The game in a window, against a lobby on this machine.
	Task("desktop").
		Exec("go", "run", "./cmd/client", "-bots")

	// The Android app. It needs Android Studio's SDK and NDK; the README says
	// how. GATEPATH_LOBBY names the lobby to build it for.
	Task("android").
		Exec("go", "run", "./tools/android")
	Task("android-install").
		Exec("go", "run", "./tools/android", "-install")

	// Pictures and sounds are drawn and written by code: change
	// cmd/mkassets, then run this.
	Task("assets").
		Exec("go", "run", "./cmd/mkassets")

	Task("test").
		Exec("go", "vet", "./...").
		Exec("go", "test", "./...")
	Task("balance").
		Exec("go", "run", "./cmd/botmatch", "-n", "40")

	if len(os.Args) < 2 {
		Go()
		return
	}
	if r := <-RunTask(os.Args[1]); r.Error != nil {
		os.Exit(1)
	}
}

// root goes to the project's folder, two up from this file's.
func root() {
	dir, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	for {
		b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && len(b) > 16 && string(b[:16]) == "module gatepath\n" {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			log.Fatal("run this inside the project's folder")
		}
		dir = up
	}
	if err := os.Chdir(dir); err != nil {
		log.Fatal(err)
	}
}
