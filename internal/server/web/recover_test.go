package web

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/layer87-labs/nosquare/internal/server/obs"
	"github.com/layer87-labs/nosquare/internal/server/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The SDK runs a tool in a goroutine of its own, where a panic would end the program for everybody.
func TestAPanicInAToolStaysInItsRequest(t *testing.T) {
	var log bytes.Buffer
	m := &client{s: &Server{Log: obs.NewLogger(&log)}, r: httptest.NewRequest("POST", "/mcp", nil), c: &call{origin: store.Origin{TraceID: "0123abcd"}}}
	_, err := m.around(func(context.Context, string, mcp.Request) (mcp.Result, error) { panic("Living room") })(t.Context(), "tools/call", nil)
	if err == nil || !strings.Contains(err.Error(), "E_INTERNAL") || !strings.Contains(err.Error(), "0123abcd") {
		t.Errorf("answer: %v", err)
	}
	if !strings.Contains(log.String(), "stack") || strings.Contains(log.String(), "Living room") {
		t.Errorf("log: %s", log.String())
	}
}
