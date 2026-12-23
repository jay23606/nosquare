package geometry

import (
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/internal/plane"
	"github.com/layer87-labs/nosquare/observation"
)

const floorBuildUp = 130.0 // room for pipes in the floor

func (w *work) systems() {
	gangs := map[string]int{}
	for _, s := range w.b.Systems {
		for _, n := range s.Nodes {
			if n.Gang != nil {
				gangs[n.Gang.ID]++
			}
		}
	}
	for _, p := range w.b.Points {
		if p.Placement != nil {
			if at := w.place(p.ID, p.Placement); at != nil {
				w.placed[p.ID] = at
			}
		}
	}
	nodes := map[string]*Node{}
	ports := map[string]Point3{}
	owned := make([][]*Node, len(w.b.Systems))
	for i, s := range w.b.Systems {
		for _, n := range s.Nodes {
			w.At(n.ID)
			if node := w.node(n, gangs); node != nil {
				nodes[n.ID] = node
				owned[i] = append(owned[i], node)
				for _, p := range node.Ports {
					ports[n.ID+"/"+p.ID] = p.Position
				}
			}
			if w.Err() != nil {
				return
			}
		}
	}
	for i, s := range w.b.Systems {
		result := &System{
			ID: s.ID, Named: s.Named, Type: s.Type, Medium: s.Medium, Source: s.Source, FedBy: s.FedBy, Nodes: owned[i],
			Controls: s.Controls,
		}
		for _, g := range s.Segments {
			segment := w.segment(g, ports, nodes)
			if segment == nil {
				continue
			}
			result.Segments = append(result.Segments, segment)
			result.Length += segment.Length
			for _, end := range []string{g.From, g.To} {
				id, _, _ := strings.Cut(end, "/")
				if !slices.ContainsFunc(owned[i], func(n *Node) bool { return n.ID == id }) {
					result.ForeignNodes = append(result.ForeignNodes, id)
				}
			}
		}
		result.Length = r1(result.Length)
		slices.Sort(result.ForeignNodes)
		result.ForeignNodes = slices.Compact(result.ForeignNodes)
		w.out.Systems = append(w.out.Systems, result)
	}
}

func (w *work) node(n *building.Node, gangs map[string]int) *Node {
	at := w.place(n.ID, n.Placement)
	if at == nil {
		return nil
	}
	size, _ := w.sizes(n.ID, n.Type)
	result := &Node{
		ID: n.ID, Named: n.Named, Type: n.Type, Storey: w.b.Owner(at.room), Room: at.room, Element: at.element,
		Position: at.position, Direction: vector4(at.u), Mount: n.Mount, Size: size,
		MountingHeight: r1(at.position[2] - w.floorZ(at.room, at.position.Plan())), Hidden: n.Hidden, Sigma: at.sigma,
		Props: n.Props, State: n.State.Or(), Provenance: at.provenance, Determined: at.determined,
	}
	if result.Mount == "" {
		result.Mount = w.b.Registry.Mount(n.Type)
	}
	if n.Gang != nil {
		result.Gang = &Gang{n.Gang.ID, n.Gang.Index, gangs[n.Gang.ID]}
	}
	for _, p := range n.Ports {
		offset := w.b.Registry.PortOffset(n.Type, p.Role)
		q := at.position.Plan().Add(offset[0], at.u).Add(offset[2], at.n)
		result.Ports = append(result.Ports, Port{p.ID, p.Role, q.At(at.position[2] + offset[1]).Round()})
	}
	if n.Surface != nil {
		result.Surface = w.heatedSurface(n)
	}
	return result
}

func (w *work) heatedSurface(n *building.Node) *HeatedSurface {
	s := n.Surface
	surface, below := w.floors[s.Host], -40.0
	if s.On == ceiling {
		surface, below = w.ceilings[s.Host], -20
	}
	parts := w.Parts(w.Offset(w.Sound(w.rings[s.Host]), -s.Inset))
	if surface.Empty() || len(parts) == 0 {
		w.skip(n.ID, "undetermined", n.ID)
		return nil
	}
	outline := parts[0].Outline()
	result := &HeatedSurface{On: s.On, Area: plane.Round(outline.SquareMetres(), 2)}
	for _, p := range outline {
		result.Polygon = append(result.Polygon, p.At(surface.Z(p)).Round())
	}
	for _, p := range w.meander(n.ID, w.rings[s.Host], parts[0], numeric(n.Props["hvac.pipe_spacing"], 150)) {
		result.Pattern = append(result.Pattern, p.At(surface.Z(p)+below).Round())
	}
	return result
}

func numeric(value any, standard float64) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	return standard
}

// meander is a schematic run parallel to the longest side; only for convex rooms.
func (w *work) meander(id string, room plane.Ring, inner plane.Shape, spacing float64) []Point2 {
	outline := inner.Rings()[0]
	if inner.Area() < 0.98*plane.Hull(outline...).Area() {
		return nil
	}
	longest, u := -1.0, Point2{}
	for i, a := range room {
		c := room[(i+1)%len(room)]
		if d := r1(plane.Dist(a, c)); d > longest {
			longest, u = d, plane.Unit(a, c)
		}
	}
	v := plane.Left(u)
	turned := make(plane.Ring, len(outline)) // the longest side becomes the x axis
	for i, p := range outline {
		turned[i] = Point2{p.Dot(u), p.Dot(v)}
	}
	low, high := turned.Bounds()
	if !w.countable(id, spacing, high[1]-low[1]) {
		return nil
	}
	const within = 1e-3 // mm; a run exactly on the edge still counts
	count := math.Floor((high[1] - low[1] + within) / spacing)
	shape := plane.Polygon(turned)
	var line []Point2
	for k, rows := 0.0, 0; k <= count; k++ {
		y := low[1] + (high[1]-low[1]-count*spacing)/2 + k*spacing
		spans := shape.Crossings(min(max(y, low[1]+within), high[1]-within))
		if len(spans) == 0 {
			continue
		}
		from, to := spans[0][0], spans[len(spans)-1][1]
		if to-from < spacing {
			continue
		}
		if rows++; rows%2 == 0 {
			from, to = to, from
		}
		line = append(line, Point2{}.Add(from, u).Add(y, v), Point2{}.Add(to, u).Add(y, v))
	}
	return line
}

func (w *work) segment(g *building.Segment, ports map[string]Point3, nodes map[string]*Node) *Segment {
	from, okFrom := ports[g.From]
	to, okTo := ports[g.To]
	if !okFrom || !okTo || slices.ContainsFunc(g.Route, func(v building.Via) bool { return w.placed[v.Via] == nil }) {
		w.skip(g.ID, "position_missing", g.ID)
		return nil
	}
	result := &Segment{
		ID: g.ID, Named: g.Named, Type: g.Type, From: g.From, To: g.To, Points: []*string{nil}, Polyline: []Point3{from},
		Size: g.Props["core.size"], Props: g.Props, State: g.State.Or(), Determined: true,
	}
	var provenance []Provenance
	use := func(sigma float64, p Provenance, determined bool) {
		result.Sigma, result.Determined = max(result.Sigma, sigma), result.Determined && determined
		provenance = append(provenance, p)
	}
	for _, end := range []string{g.From, g.To} {
		id, _, _ := strings.Cut(end, "/")
		use(nodes[id].Sigma, nodes[id].Provenance, nodes[id].Determined)
	}
	for _, v := range g.Route {
		at := w.placed[v.Via]
		result.Points, result.Polyline = append(result.Points, pointer(v.Via)), append(result.Polyline, at.position)
		use(at.sigma, at.provenance, at.determined)
	}
	result.Points, result.Polyline = append(result.Points, nil), append(result.Polyline, to)
	result.Provenance = observation.Weakest(provenance...)
	low, high := from[2], from[2]
	for i, p := range result.Polyline {
		low, high = min(low, p[2]), max(high, p[2])
		if i > 0 {
			result.Length += plane.Dist3(result.Polyline[i-1], p)
		}
	}
	result.Length = r1(result.Length)
	// pipes in the floor belong to the storey they supply, not to the one below
	result.Storeys = w.storeysBetween(low, high, floorBuildUp)
	return result
}
