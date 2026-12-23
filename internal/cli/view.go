package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"slices"
	"time"

	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/viewer"
)

func viewCommand(a *app, flags *flag.FlagSet) func(context.Context, []string) (result, error) {
	port := flags.Int("port", 0, "port on this computer (default: a free one)")
	quiet := flags.Bool("no-browser", false, "only print the address")
	return a.withResult(0, func(ctx context.Context, d derived, _ []string) (result, error) {
		list := []viewer.Building{{ID: "building", Name: d.title(), Names: d.b.Info.Names}}
		handler, err := viewer.Handler(list, func(ctx context.Context, _ string) ([]byte, error) {
			_, r, err := a.derive(ctx, d.store) // again, so that a reload shows new measurements
			if err != nil {
				return nil, err
			}
			return canon.JSON(r.Geometry)
		})
		if err != nil {
			return result{}, err
		}
		listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", *port))
		if err != nil {
			return result{}, fault.Wrap(fault.IO, "--port", err)
		}
		host := listener.Addr().String()
		address := "http://" + host + "/"
		fmt.Fprintf(a.Err, "%s shows %s; Ctrl+C ends it\n", address, d.title())
		if !*quiet {
			openBrowser(ctx, address)
		}
		if err := serve(ctx, listener, onlyLocal(host, handler)); err != nil {
			return result{}, fault.Wrap(fault.IO, address, err)
		}
		return result{data: struct {
			Address string `json:"address"`
		}{address}, next: "nosquare status"}, nil
	})
}

// onlyLocal refuses requests under another name, with which a web page could reach the server by a changed DNS entry.
func onlyLocal(host string, next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(host)
	allowed := []string{host, net.JoinHostPort("localhost", port)}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(allowed, r.Host) {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// serve runs until the context ends.
func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(grace)
	})
	err := server.Serve(listener)
	if !stop() {
		<-stopped
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// openBrowser is a convenience; the address is printed anyway.
func openBrowser(ctx context.Context, address string) {
	name, args := "xdg-open", []string{address}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", address}
	}
	if c := exec.CommandContext(ctx, name, args...); c.Start() == nil {
		go func() { _ = c.Wait() }()
	}
}
