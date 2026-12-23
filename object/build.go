package object

import (
	"math"
	"slices"

	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/internal/plane"
)

type (
	point2 = plane.P2
	point3 = plane.P3
)

const (
	thinnest = 0.5 // mm; what is thinner is left out
	ridge    = 1.0 // mm; an edge at the top of a wedge is this wide, so that every ring keeps an area
	flatRun  = 1.0 // a tube that rises less than this times its run lies, otherwise it stands
)

// builder evaluates expressions and keeps the first error.
type builder struct {
	values values
	err    error
}

func (b *builder) number(e Expr) float64 {
	value, err := e.eval(b.values)
	if err != nil && b.err == nil {
		b.err = err
	}
	return value
}

func (b *builder) point(e [3]Expr) point3 {
	return point3{b.number(e[0]), b.number(e[1]), b.number(e[2])}
}

func (b *builder) positive(e Expr) float64 {
	value := b.number(e)
	if value < 0 && b.err == nil {
		b.err = fault.New(fault.Schema, string(e), "a size cannot be negative")
	}
	return value
}

func (p Part) build(v values, room int) ([]Solid, error) {
	b := &builder{values: v}
	at := b.point(p.At)
	solids := b.shape(p)
	if b.err != nil {
		return nil, b.err
	}
	// seen from above y points down here, so the sense of rotation is the other one
	if turn := -b.number(p.Turn) * math.Pi / 180; turn != 0 {
		sin, cos := math.Sincos(turn)
		move(solids, func(q point3) point3 { return point3{cos*q[0] - sin*q[1], sin*q[0] + cos*q[1], q[2]} })
	}
	move(solids, func(q point3) point3 { return point3{q[0] + at[0], q[1] + at[1], q[2] + at[2]} })
	for _, r := range p.Repeat {
		step, count := b.point(r.Step), math.Round(b.number(r.Count))
		if r.Span != nil && count > 1 {
			step = b.point(*r.Span)
			for i := range step {
				step[i] /= count - 1
			}
		}
		if b.err != nil {
			return nil, b.err
		}
		if count < 0 || count*float64(len(solids)) > float64(room) {
			return nil, fault.New(fault.Limit, p.Name, "an object may have %d solids", MaxSolids)
		}
		var copies []Solid
		for k := range int(count) {
			for _, s := range solids {
				c := Solid{slices.Clone(s.Bottom), slices.Clone(s.Top)}
				move([]Solid{c}, func(q point3) point3 {
					return point3{q[0] + float64(k)*step[0], q[1] + float64(k)*step[1], q[2] + float64(k)*step[2]}
				})
				copies = append(copies, c)
			}
		}
		solids = copies
	}
	if len(solids) > room {
		return nil, fault.New(fault.Limit, p.Name, "an object may have %d solids", MaxSolids)
	}
	for _, s := range solids {
		for _, q := range slices.Concat(s.Bottom, s.Top) {
			if far := max(math.Abs(q[0]), math.Abs(q[1]), math.Abs(q[2])); !(far <= MaxExtent) {
				return nil, fault.New(fault.Limit, p.Name, "reaches further than %d mm", MaxExtent)
			}
		}
	}
	return solids, b.err
}

func move(solids []Solid, to func(point3) point3) {
	for _, s := range solids {
		for _, ring := range [][]point3{s.Bottom, s.Top} {
			for i, q := range ring {
				ring[i] = to(q)
			}
		}
	}
}

// shape builds a part at the origin.
func (b *builder) shape(p Part) []Solid {
	switch p.Shape {
	case "box":
		if len(p.Size) != 3 {
			b.err = fault.New(fault.Schema, p.Name, "a box has three sizes")
			return nil
		}
		return cuboid(b.positive(p.Size[0]), b.positive(p.Size[1]), b.positive(p.Size[2]))
	case "board":
		if len(p.Size) != 2 {
			b.err = fault.New(fault.Schema, p.Name, "a board has two sizes and a thickness")
			return nil
		}
		first, second, thickness := b.positive(p.Size[0]), b.positive(p.Size[1]), b.positive(p.Thickness)
		switch p.Lies {
		case "front":
			return cuboid(first, thickness, second)
		case "side":
			return cuboid(thickness, first, second)
		default:
			return cuboid(first, second, thickness)
		}
	case "wedge":
		if len(p.Size) != 3 {
			b.err = fault.New(fault.Schema, p.Name, "a wedge has three sizes")
			return nil
		}
		width, depth, back, front := b.positive(p.Size[0]), b.positive(p.Size[1]), b.positive(p.Size[2]), b.positive(p.Front)
		return drawn("x", []point2{{0, 0}, {depth, 0}, {depth, front}, {0, back}}, width)
	case "cylinder":
		radius, length := b.positive(p.Radius), b.positive(p.Length)
		top := radius
		if p.RadiusTop != "" {
			top = b.positive(p.RadiusTop)
		}
		if length < thinnest || max(radius, top) < thinnest {
			return nil
		}
		n := corners(max(radius, top))
		return []Solid{{disc(point3{}, max(radius, thinnest), n), disc(point3{0, 0, length}, max(top, thinnest), n)}}
	case "tube":
		from, to := b.point(p.At), b.point(p.To)
		return tube(point3{to[0] - from[0], to[1] - from[1], to[2] - from[2]}, b.positive(p.Radius))
	case "prism":
		outline := make([]point2, len(p.Outline))
		for i, q := range p.Outline {
			outline[i] = point2{b.number(q[0]), b.number(q[1])}
		}
		if b.err == nil && plane.Ring(outline).Crossing() {
			b.err = fault.New(fault.Geometry, p.Name, "the outline crosses itself")
			return nil
		}
		return drawn(p.Along, outline, b.positive(p.Length))
	}
	return nil
}

func cuboid(width, depth, height float64) []Solid {
	if min(width, depth, height) < thinnest {
		return nil
	}
	ring := plane.Ring{{0, 0}, {width, 0}, {width, depth}, {0, depth}}
	return []Solid{{lift(ring, 0), lift(ring, height)}}
}

func lift(ring []point2, z float64) []point3 {
	result := make([]point3, len(ring))
	for i, p := range ring {
		result[i] = p.At(z)
	}
	return result
}

// corners of a circle: enough to look round, few enough for a file.
func corners(radius float64) int {
	switch {
	case radius < 40:
		return 8
	case radius < 250:
		return 12
	default:
		return 20
	}
}

func disc(at point3, radius float64, n int) []point3 {
	ring := make([]point3, n)
	for i := range ring {
		sin, cos := math.Sincos(2 * math.Pi * (float64(i) + 0.5) / float64(n))
		ring[i] = point3{at[0] + radius*cos, at[1] + radius*sin, at[2]}
	}
	return ring
}

// band is a trapezoid between two heights of an upright outline.
type band struct{ low, high, left, right, leftTop, rightTop float64 }

// bands cuts an outline of a horizontal coordinate and a height into trapezoids at the height of every corner. Solids
// lie on level rings, so that a floor plan can cut them; this is how something round or sloping gets such rings.
func bands(outline []point2) []band {
	var heights []float64
	for _, p := range outline {
		heights = append(heights, p[1])
	}
	slices.Sort(heights)
	var result []band
	low := heights[0]
	for _, high := range heights[1:] {
		if high-low < thinnest {
			continue
		}
		type side struct{ middle, bottom, top float64 }
		var sides []side
		for i, p := range outline {
			q := outline[(i+1)%len(outline)]
			if p[1] > q[1] {
				p, q = q, p
			}
			middle := (low + high) / 2
			if p[1] >= middle || q[1] <= middle {
				continue
			}
			x := func(z float64) float64 {
				share := min(max((z-p[1])/(q[1]-p[1]), 0), 1)
				return p[0] + (q[0]-p[0])*share
			}
			sides = append(sides, side{x(middle), x(low), x(high)})
		}
		slices.SortFunc(sides, func(a, b side) int {
			if a.middle < b.middle {
				return -1
			}
			return 1
		})
		for i := 0; i+1 < len(sides); i += 2 {
			l, r := sides[i], sides[i+1]
			if r.middle-l.middle < thinnest {
				continue
			}
			result = append(result, band{low, high, l.bottom, wide(l.bottom, r.bottom), l.top, wide(l.top, r.top)})
		}
		low = high
	}
	return result
}

func wide(left, right float64) float64 { return max(right, left+ridge) }

// drawn is an outline drawn out along an axis.
func drawn(along string, outline []point2, length float64) []Solid {
	if length < thinnest {
		return nil
	}
	if along == "" || along == "z" {
		if plane.Ring(outline).DoubleArea() < 0 {
			slices.Reverse(outline)
		}
		if math.Abs(plane.Ring(outline).DoubleArea()) < 1 {
			return nil
		}
		return []Solid{{lift(outline, 0), lift(outline, length)}}
	}
	var solids []Solid
	for _, b := range bands(outline) {
		ring := func(left, right, z float64) []point3 {
			if along == "x" {
				return []point3{{0, left, z}, {length, left, z}, {length, right, z}, {0, right, z}}
			}
			return []point3{{left, 0, z}, {right, 0, z}, {right, length, z}, {left, length, z}}
		}
		solids = append(solids, Solid{ring(b.left, b.right, b.low), ring(b.leftTop, b.rightTop, b.high)})
	}
	return solids
}

// tube leads from the origin to another point. A steep one is cut level at its ends, a flat one upright.
func tube(to point3, radius float64) []Solid {
	run, rise := math.Hypot(to[0], to[1]), math.Abs(to[2])
	if radius < thinnest || run+rise < thinnest {
		return nil
	}
	n := corners(radius)
	if rise > run*flatRun {
		low, high := point3{}, to
		if to[2] < 0 {
			low, high = to, point3{}
		}
		return []Solid{{disc(low, radius, n), disc(high, radius, n)}}
	}
	u := point2{to[0] / run, to[1] / run}
	v := plane.Left(u)
	circle := make([]point2, n)
	for i, p := range disc(point3{}, radius, n) {
		circle[i] = p.Plan()
	}
	var solids []Solid
	for _, b := range bands(circle) {
		ring := func(left, right, z float64) []point3 {
			at := func(along, side, z float64) point3 {
				return point2{u[0]*along + v[0]*side, u[1]*along + v[1]*side}.At(z)
			}
			return []point3{at(0, left, z), at(0, right, z), at(run, right, z+to[2]), at(run, left, z+to[2])}
		}
		s := Solid{ring(b.left, b.right, b.low), ring(b.leftTop, b.rightTop, b.high)}
		if plane.PlanRing(s.Bottom).DoubleArea() < 0 {
			slices.Reverse(s.Bottom)
			slices.Reverse(s.Top)
		}
		solids = append(solids, s)
	}
	return solids
}
