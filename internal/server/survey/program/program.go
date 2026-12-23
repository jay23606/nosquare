// Package program builds the real program for tests that compute: the limits of the kernel are meant for it and not
// for a test binary, least of all one with the race detector, which needs many times the memory.
package program

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Path is the program, once Main runs.
var Path string

// Main builds the program and runs the tests of a package; call it from TestMain.
func Main(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "nosquare-program-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer func() { _ = os.RemoveAll(dir) }()
		Path = filepath.Join(dir, "nosquare")
		build := exec.Command("go", "build", "-trimpath", "-o", Path, "github.com/layer87-labs/nosquare/cmd/nosquare")
		build.Env = append(os.Environ(), "CGO_ENABLED=0") // as in the image; stacks of threads of C count as data
		build.Stdout, build.Stderr = os.Stderr, os.Stderr
		if err := build.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "build the program:", err)
			return 1
		}
		return m.Run()
	}())
}
