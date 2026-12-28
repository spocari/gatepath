// Package maps holds the maps that ship with the game: a folder each, with
// map.json (tiles, lanes, structures) and the script it names.
package maps

import "embed"

//go:embed */*.json */*.js
var FS embed.FS

// Default is the map a match plays unless told otherwise.
const Default = "twinroads"
