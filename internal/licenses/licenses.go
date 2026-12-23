// Package licenses holds the licence texts of everything that is part of the program.
package licenses

import _ "embed"

// Text is written by internal/cmd/licenses.
//
//go:embed THIRD_PARTY.txt
var Text string
