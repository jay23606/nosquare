//go:build !linux

package survey

import "os"

var itself = func() string { name, _ := os.Executable(); return name }()

// confine does nothing: only Linux is meant for a server that strangers can reach.
func confine(int64, int) error { return nil }

// Hide does nothing either.
func Hide() error { return nil }
