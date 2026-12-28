// Command pack finishes the browser build in web/dist: the page and Go's
// loader beside client.wasm, and client.wasm.gz for the lobby to send. Run it
// from the project's folder.
package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("pack: ")
	out := filepath.Join("web", "dist")
	page, err := filepath.Glob("web/*.*")
	if err != nil {
		log.Fatal(err)
	}
	b, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		log.Fatal("go env GOROOT: ", err)
	}
	// The loader has to be from the Go release that built client.wasm.
	page = append(page, filepath.Join(strings.TrimSpace(string(b)), "lib", "wasm", "wasm_exec.js"))
	for _, p := range page {
		if err := copyTo(filepath.Join(out, filepath.Base(p)), p, false); err != nil {
			log.Fatal(err)
		}
	}
	wasm := filepath.Join(out, "client.wasm")
	if err := copyTo(wasm+".gz", wasm, true); err != nil {
		log.Fatal(err)
	}
	a, _ := os.Stat(wasm)
	z, _ := os.Stat(wasm + ".gz")
	fmt.Printf("%s: %.1f MB, %.1f MB to download\n", out, float64(a.Size())/1e6, float64(z.Size())/1e6)
}

func copyTo(to, from string, press bool) (err error) {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(to)
	if err != nil {
		return err
	}
	defer func() {
		if e := w.Close(); err == nil {
			err = e
		}
	}()
	if !press {
		_, err = io.Copy(w, r)
		return err
	}
	z, _ := gzip.NewWriterLevel(w, gzip.BestCompression)
	if _, err = io.Copy(z, r); err != nil {
		return err
	}
	return z.Close()
}
