// Command nosquare surveys a building as text data.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/layer87-labs/nosquare/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.Main(ctx, os.Args[1:], cli.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}))
}
