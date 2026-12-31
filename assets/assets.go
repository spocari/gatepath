// Package assets holds the pictures and sounds, made by cmd/mkassets.
package assets

import "embed"

//go:embed *.png *.it *.json
var FS embed.FS
