// Package examples holds the invented buildings of the repository, as the program shows them to visitors.
package examples

import "embed"

// Names in the order in which they are shown.
var Names = []string{"detached-house", "terraced-house", "office"}

//go:embed */derived/geometry.json
var files embed.FS

// Geometry returns the computed geometry of an example. Tests make sure that it is what the core computes.
func Geometry(name string) ([]byte, error) { return files.ReadFile(name + "/derived/geometry.json") }
