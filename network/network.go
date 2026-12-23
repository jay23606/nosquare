// Package network answers questions about pipes, cables and ducts: how something is connected to its source and what
// shuts it off. It works on a derived geometry.
package network

import (
	"maps"
	"slices"
	"strings"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/geometry"
)

type link struct{ node, segment string }

type links map[string][]link

func linksOf(segments []*geometry.Segment, use func(*geometry.Segment) bool) links {
	result := links{}
	for _, s := range segments {
		if use(s) {
			a, b := ends(s)
			result[a] = append(result[a], link{b, s.ID})
			result[b] = append(result[b], link{a, s.ID})
		}
	}
	return result
}

func ends(s *geometry.Segment) (from, to string) {
	from, _, _ = strings.Cut(s.From, "/")
	to, _, _ = strings.Cut(s.To, "/")
	return from, to
}

// present tells what stands in the building from what exists only on paper or is gone.
func present(s *geometry.Segment) bool {
	return s.State == building.Existing || s.State == building.UnderConstruction
}

func every(*geometry.Segment) bool { return true }

// reach walks from the starting nodes over all links and calls visit once for every node; visit says whether the
// way goes on behind the node.
func (l links) reach(start []string, visit func(node string) bool) {
	seen := map[string]bool{}
	todo := slices.Clone(start)
	for len(todo) > 0 {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[n] {
			continue
		}
		seen[n] = true
		if visit(n) {
			for _, next := range l[n] {
				todo = append(todo, next.node)
			}
		}
	}
}

// Trace returns the shortest way from the source of a system to a node as node, segment, node, …, or nil when there
// is none. What exists only on paper is used when there is no other way, i.e. for planned nodes.
func Trace(s *geometry.System, node string) []string {
	if s.Source == nil {
		return nil
	}
	if path := linksOf(s.Segments, present).path(*s.Source, node); path != nil {
		return path
	}
	return linksOf(s.Segments, every).path(*s.Source, node)
}

func (l links) path(from, to string) []string {
	came := map[string]link{from: {}}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		here := queue[0]
		if here == to {
			path := []string{here}
			for here != from {
				previous := came[here]
				path = append(path, previous.segment, previous.node)
				here = previous.node
			}
			slices.Reverse(path)
			return path
		}
		for _, next := range l[here] {
			if _, ok := came[next.node]; !ok {
				came[next.node] = link{here, next.segment}
				queue = append(queue, next.node)
			}
		}
	}
	return nil
}

// ShutOff returns the nearest valves to close so that nothing flows to a pipe or device any more, sorted by id, or nil
// when there is an open way to a source. With an empty system the first one that contains the object is taken. When no
// valve lies between the object and the source, the search goes on in the system that feeds the source.
func ShutOff(g *geometry.Geometry, id, system string) ([]string, error) {
	systems, valves := map[string]*geometry.System{}, map[string]bool{}
	for _, s := range g.Systems {
		systems[s.ID] = s
		if system == "" && contains(s, id) {
			system = s.ID
		}
		for _, n := range s.Nodes {
			if shuts := g.Types[n.Type].ShutOff; shuts != nil && *shuts {
				valves[n.ID] = true
			}
		}
	}
	here := systems[system]
	if here == nil {
		return nil, notConnected(id)
	}
	for seen := map[string]bool{}; here != nil && here.Source != nil && !seen[here.ID]; {
		seen[here.ID] = true
		open, closed := valvesTowardsSource(here, id, valves)
		if !open {
			slices.Sort(closed)
			return closed, nil
		}
		id = *here.Source
		if here.FedBy == nil {
			break
		}
		here = systems[*here.FedBy]
	}
	return nil, nil
}

func notConnected(id string) error { return fault.New(fault.Ref, id, "is not part of a system") }

func contains(s *geometry.System, id string) bool {
	return slices.ContainsFunc(s.Segments, func(x *geometry.Segment) bool {
		a, b := ends(x)
		return x.ID == id || a == id || b == id
	})
}

// valvesTowardsSource reports whether the source is reached without a valve, and else the first valves on the ways
// that lead to it.
func valvesTowardsSource(s *geometry.System, id string, valves map[string]bool) (open bool, first []string) {
	start := []string{id}
	// the way to the source must not lead through the broken pipe itself
	l := linksOf(s.Segments, func(x *geometry.Segment) bool {
		if x.ID == id {
			a, b := ends(x)
			start = []string{a, b}
			return false
		}
		return present(x)
	})
	free := map[string]bool{}
	l.reach(start, func(n string) bool {
		if valves[n] {
			first = append(first, n)
			return false
		}
		free[n] = true
		return true
	})
	if free[*s.Source] {
		return true, nil
	}
	first = slices.DeleteFunc(first, func(valve string) bool {
		leads := false
		l.reach([]string{valve}, func(n string) bool {
			leads = leads || n == *s.Source
			return !leads && !free[n]
		})
		return !leads
	})
	return false, first
}

// Connection says how an object hangs on one system.
type Connection struct {
	System  string   `json:"system"`
	Type    string   `json:"type"`
	Path    []string `json:"path" canon:"nullable"`     // from the source as node, segment, node, …
	ShutOff []string `json:"shut_off" canon:"nullable"` // valves to close
}

// Connections returns the way from the source and the valves for every system an object belongs to.
func Connections(g *geometry.Geometry, id string) ([]Connection, error) {
	var result []Connection
	for _, s := range g.Systems {
		if !contains(s, id) {
			continue
		}
		path := Trace(s, id)
		for _, x := range s.Segments {
			if x.ID == id { // the longer way passes the segment itself
				from, to := ends(x)
				path = Trace(s, from)
				if other := Trace(s, to); len(other) > len(path) {
					path = other
				}
				break
			}
		}
		valves, err := ShutOff(g, id, s.ID)
		if err != nil {
			return nil, err
		}
		result = append(result, Connection{s.ID, s.Type, path, valves})
	}
	if len(result) == 0 {
		return nil, notConnected(id)
	}
	return result, nil
}

// Unconnected returns the nodes of a system that do not reach its source, sorted. Without a source the first node
// counts. Nodes that only control others need no segment.
func Unconnected(s *geometry.System) []string {
	if len(s.Segments) == 0 {
		return nil
	}
	var nodes []string
	for _, n := range s.Nodes {
		nodes = append(nodes, n.ID)
	}
	nodes = append(nodes, s.ForeignNodes...)
	var source string
	switch {
	case s.Source != nil:
		source = *s.Source
	case len(nodes) > 0:
		source = nodes[0]
	}
	l, reached := linksOf(s.Segments, every), map[string]bool{}
	l.reach([]string{source}, func(n string) bool { reached[n] = true; return true })
	for _, c := range s.Controls {
		for _, n := range []string{c.From, c.To} {
			reached[n] = reached[n] || len(l[n]) == 0
		}
	}
	nodes = slices.DeleteFunc(nodes, func(n string) bool { return reached[n] })
	slices.Sort(nodes)
	return nodes
}

// ControlledBy returns everything that acts on a node, directly or through the same channel of an actuator, sorted.
func ControlledBy(systems []*geometry.System, node string) []string {
	type control struct {
		node    string
		channel string // empty: any
	}
	seen, found := map[control]bool{}, map[string]bool{}
	for todo := []control{{node: node}}; len(todo) > 0; {
		target := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, s := range systems {
			for _, c := range s.Controls {
				channel := ""
				if c.Channel != nil {
					channel = *c.Channel
				}
				from := control{c.From, channel}
				other := channel != "" && target.channel != "" && channel != target.channel
				if c.To != target.node || seen[from] || other {
					continue
				}
				seen[from], found[c.From] = true, true
				todo = append(todo, from)
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}
