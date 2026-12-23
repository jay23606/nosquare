package obs

import (
	"strings"
	"testing"
	"time"
)

func TestLoggerWritesOnlyKnownFields(t *testing.T) {
	var out strings.Builder
	log := NewLogger(&out)
	log.InfoContext(WithTrace(t.Context(), "4f2a"), "signed in", "account_id", "a1", "email", "ada@example.org")
	line := out.String()
	if !strings.Contains(line, `"trace_id":"4f2a"`) || !strings.Contains(line, `"account_id":"a1"`) {
		t.Errorf("fields are missing: %s", line)
	}
	if strings.Contains(line, "ada@") {
		t.Errorf("address in the log: %s", line)
	}
}

func TestParseTraceparent(t *testing.T) {
	for in, want := range map[string]string{
		"00-4BF92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01": "4bf92f3577b34da6a3ce929d0e0e4736",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01": "",
		"00-<script>alert(1)</script>xxxxxxx-00f067aa0ba902b7-01": "",
		"4bf92f3577b34da6a3ce929d0e0e4736":                        "",
	} {
		if got := ParseTraceparent(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestMetrics(t *testing.T) {
	var m Metrics
	requests := m.Counter("requests_total", "Requests.", "status")
	requests.Inc("200")
	requests.Inc("200")
	m.Seconds("derive_seconds", "Time.").Observe(300 * time.Millisecond)
	m.Gauge("queue", "Waiting.", func() float64 { return 3 })
	var out strings.Builder
	m.Write(&out)
	for _, line := range []string{
		`requests_total{status="200"} 2`, `derive_seconds_bucket{le="0.25"} 0`, `derive_seconds_bucket{le="0.5"} 1`,
		`derive_seconds_bucket{le="+Inf"} 1`, `derive_seconds_sum 0.3`, `derive_seconds_count 1`, `queue 3`,
	} {
		if !strings.Contains(out.String(), line+"\n") {
			t.Errorf("%s is missing in\n%s", line, out.String())
		}
	}
}
