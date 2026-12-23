package plane

import (
	"cmp"
	"slices"

	"github.com/peterstace/simplefeatures/geom"
)

// weave gives shapes that touch the same corners: a corner that lies on a side of another shape, but for rounding,
// becomes a corner of that side. Otherwise the library can lose whole pieces, without an error.
func (k *Kit) weave(shapes []geom.Geometry) {
	rings := make([][][]Ring, len(shapes)) // shape, polygon, ring
	var corners []P2
	for i, g := range shapes {
		for _, part := range g.Dump() {
			p, ok := part.AsPolygon()
			if !ok || p.IsEmpty() {
				continue
			}
			var all []Ring
			for _, l := range p.DumpRings() {
				r := ringOf(l)
				all, corners = append(all, r), append(corners, r...)
			}
			rings[i] = append(rings[i], all)
		}
	}
	slices.SortFunc(corners, P2.Compare)
	corners = slices.Compact(corners)
	for i, polygons := range rings {
		if k.stopped() {
			return
		}
		woven := false
		for _, p := range polygons {
			for j, r := range p {
				p[j] = withCorners(r, corners)
				woven = woven || len(p[j]) > len(r)
			}
		}
		if !woven {
			continue
		}
		parts := make([]geom.Polygon, len(polygons))
		for j, p := range polygons {
			lines := make([]geom.LineString, len(p))
			for n, r := range p {
				lines[n] = lineString(r, true)
			}
			parts[j] = geom.NewPolygon(lines)
		}
		shapes[i] = k.repair(Shape{g: geom.NewMultiPolygon(parts).AsGeometry(), raw: true}).g
	}
}

const reach = 2 * grid

// withCorners adds the corners that lie on a side of the ring. They have to be in order.
func withCorners(r Ring, corners []P2) Ring {
	result := make(Ring, 0, len(r))
	for i, a := range r {
		b := r[(i+1)%len(r)]
		result = append(result, a)
		low, high := P2{min(a[0], b[0]) - reach, min(a[1], b[1]) - reach}, P2{max(a[0], b[0]) + reach, max(a[1], b[1]) + reach}
		first, _ := slices.BinarySearchFunc(corners, low[0], func(c P2, x float64) int { return cmp.Compare(c[0], x) })
		before := len(result)
		for _, c := range corners[first:] {
			if c[0] > high[0] {
				break
			}
			if c[1] >= low[1] && c[1] <= high[1] && SegmentDistance(c, a, b) <= reach && Dist(c, a) > reach && Dist(c, b) > reach {
				result = append(result, c)
			}
		}
		slices.SortFunc(result[before:], func(p, q P2) int { return cmp.Compare(p.Sub(a).Dot(b.Sub(a)), q.Sub(a).Dot(b.Sub(a))) })
	}
	return result
}
