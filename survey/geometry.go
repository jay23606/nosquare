package survey

import (
	"slices"

	"github.com/layer87-labs/nosquare/internal/plane"
)

// covers reports whether the straight line from a to b stays inside the ring or within slack of its boundary.
func covers(ring plane.Ring, a, b plane.P2, slack float64) bool {
	d := b.Sub(a)
	cuts := []float64{0, 1}
	for i, p := range ring {
		e := ring[(i+1)%len(ring)].Sub(p)
		if den := d.Cross(e); den != 0 {
			t, u := p.Sub(a).Cross(e)/den, p.Sub(a).Cross(d)/den
			if t > 0 && t < 1 && u >= 0 && u <= 1 {
				cuts = append(cuts, t)
			}
		}
		// a corner near the line also splits it
		if l := d.Dot(d); l > 0 {
			if t := p.Sub(a).Dot(d) / l; t > 0 && t < 1 {
				cuts = append(cuts, t)
			}
		}
	}
	slices.Sort(cuts)
	for i := 0; i+1 < len(cuts); i++ {
		m := a.Add((cuts[i]+cuts[i+1])/2, d)
		if _, distance := ring.Nearest(m); distance > slack && !ring.Contains(m) {
			return false
		}
	}
	return true
}
