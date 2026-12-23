// Package obs is what an operator sees of the server: log lines, trace ids, metrics and health.
package obs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"slices"
	"strings"
)

// allowed are the only fields that reach the log. Anything else is replaced, so that a new log call cannot leak an
// address, a token or the content of a building by accident.
var allowed = []string{
	slog.TimeKey, slog.LevelKey, slog.MessageKey, "trace_id", "route", "method", "status", "duration_ms", "actor_kind",
	"account_id", "building_id", "code", "error", "listen", "ops_listen", "version", "count", "kind", "domain", "attempt",
	"input_hash", "network", "migration", "result", "stack",
}

type traceKey struct{}

// WithTrace puts a trace id into the context.
func WithTrace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceKey{}, id)
}

// Trace returns the trace id of the context, or "".
func Trace(ctx context.Context) string {
	id, _ := ctx.Value(traceKey{}).(string)
	return id
}

// NewTrace returns a random W3C trace id.
func NewTrace() string {
	var id [16]byte
	rand.Read(id[:]) // never fails
	return hex.EncodeToString(id[:])
}

// ParseTraceparent returns the trace id of a W3C traceparent header, or "" when it is not valid.
func ParseTraceparent(header string) string {
	parts := strings.Split(header, "-")
	if len(parts) != 4 || len(parts[0]) != 2 || len(parts[1]) != 32 || len(parts[2]) != 16 || len(parts[3]) != 2 {
		return ""
	}
	if raw, err := hex.DecodeString(parts[1]); err != nil || !slices.ContainsFunc(raw, func(b byte) bool { return b != 0 }) {
		return ""
	}
	return strings.ToLower(parts[1])
}

type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, record slog.Record) error {
	if id := Trace(ctx); id != "" {
		record.AddAttrs(slog.String("trace_id", id))
	}
	return h.Handler.Handle(ctx, record)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{h.Handler.WithAttrs(attrs)}
}
func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }

// NewLogger writes one JSON object per line.
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(handler{slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if !slices.Contains(allowed, a.Key) {
				return slog.String(a.Key, "[not logged]")
			}
			return a
		},
	})})
}
