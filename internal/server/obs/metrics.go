package obs

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/layer87-labs/nosquare/internal/server/product"
)

// Metrics keeps counters, histograms and gauges and writes them in the Prometheus text format. Labels come from a
// fixed set of values in the code, never from a request.
type Metrics struct {
	mu       sync.Mutex
	families []*Family
}

// Family is one metric with all its label values.
type Family struct {
	name, help, kind string
	labels           []string
	buckets          []float64
	mu               sync.Mutex
	series           map[string]*series
	read             func() float64
}

type series struct {
	sum     float64
	count   uint64
	buckets []uint64
}

func (m *Metrics) add(f *Family) *Family {
	m.mu.Lock()
	defer m.mu.Unlock()
	f.name = product.MetricPrefix + f.name
	f.series = map[string]*series{}
	m.families = append(m.families, f)
	return f
}

// Counter declares a number that only grows.
func (m *Metrics) Counter(name, help string, labels ...string) *Family {
	return m.add(&Family{name: name, help: help, kind: "counter", labels: labels})
}

// Seconds declares a histogram of durations.
func (m *Metrics) Seconds(name, help string, labels ...string) *Family {
	return m.add(&Family{name: name, help: help, kind: "histogram", labels: labels,
		buckets: []float64{.005, .025, .1, .25, .5, 1, 2.5, 5, 10}})
}

// Gauge declares a value that is read when the metrics are fetched.
func (m *Metrics) Gauge(name, help string, read func() float64) {
	m.add(&Family{name: name, help: help, kind: "gauge", read: read})
}

func (f *Family) get(values []string) *series {
	if len(values) != len(f.labels) {
		panic("obs: wrong number of labels for " + f.name)
	}
	pairs := make([]string, len(values))
	for i, v := range values {
		pairs[i] = f.labels[i] + "=" + strconv.Quote(v)
	}
	key := strings.Join(pairs, ",")
	s, ok := f.series[key]
	if !ok {
		s = &series{buckets: make([]uint64, len(f.buckets))}
		f.series[key] = s
	}
	return s
}

// Inc adds one to a counter.
func (f *Family) Inc(labels ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.get(labels).count++
}

// Observe adds a duration to a histogram.
func (f *Family) Observe(d time.Duration, labels ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.get(labels)
	s.count++
	s.sum += d.Seconds()
	for i, limit := range f.buckets {
		if d.Seconds() <= limit {
			s.buckets[i]++
		}
	}
}

// Write prints all metrics.
func (m *Metrics) Write(w io.Writer) {
	m.mu.Lock()
	families := slices.Clone(m.families)
	m.mu.Unlock()
	for _, f := range families {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", f.name, f.help, f.name, f.kind)
		if f.read != nil {
			fmt.Fprintf(w, "%s %g\n", f.name, f.read())
			continue
		}
		f.write(w)
	}
}

func (f *Family) write(w io.Writer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := make([]string, 0, len(f.series))
	for key := range f.series {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		s := f.series[key]
		if f.kind == "counter" {
			fmt.Fprintf(w, "%s%s %d\n", f.name, braces(key), s.count)
			continue
		}
		for i, limit := range f.buckets {
			fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, braces(key, fmt.Sprintf("le=\"%g\"", limit)), s.buckets[i])
		}
		fmt.Fprintf(w, "%s_bucket%s %d\n", f.name, braces(key, `le="+Inf"`), s.count)
		fmt.Fprintf(w, "%s_sum%s %g\n%s_count%s %d\n", f.name, braces(key), s.sum, f.name, braces(key), s.count)
	}
}

func braces(pairs ...string) string {
	pairs = slices.DeleteFunc(pairs, func(p string) bool { return p == "" })
	if len(pairs) == 0 {
		return ""
	}
	return "{" + strings.Join(pairs, ",") + "}"
}
