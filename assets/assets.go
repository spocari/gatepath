// Package assets holds the pictures and sounds, made by cmd/mkassets.
package assets

import "embed"

//go:embed *.png *.it
var FS embed.FS
