package survey

import (
	"cmp"
	"math"
	"slices"

	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/internal/plane"
)

// Wall finds the straight wall between two corner numbers. It returns its ends in the direction of the ring, which has
// the room on its left, and the end that belongs to the number from; without one, the first.
func (r *Room) Wall(ring []string, marks [2]string, from string) (ends []string, anchor string, err error) {
	ends = make([]string, 2)
	for i, mark := range marks {
		if ends[i], err = corner(r, mark); err != nil {
			return nil, "", err
		}
	}
	first, last := slices.Index(ring, ends[0]), slices.Index(ring, ends[1])
	if first < 0 || last < 0 {
		return nil, "", fault.New(fault.Usage, "wall", "both ends have to be corners of the room")
	}
	straight := func(from, to int) bool {
		a, z := r.Positions[ring[from]], r.Positions[ring[to]]
		for i := from; i != to; i = (i + 1) % len(ring) {
			if math.Abs(r.Positions[ring[i]].Sub(a).Dot(plane.Left(plane.Unit(a, z)))) > 50 {
				return false
			}
		}
		return from != to
	}
	if !straight(first, last) {
		if !straight(last, first) {
			return nil, "", fault.New(fault.Usage, "wall", "from %s to %s is not one straight wall", marks[0], marks[1])
		}
		slices.Reverse(ends)
	}
	if anchor, err = corner(r, cmp.Or(from, r.Marks[ends[0]])); err != nil {
		return nil, "", err
	}
	if !slices.Contains(ends, anchor) {
		return nil, "", fault.New(fault.Usage, "corner", "has to be one end of the wall")
	}
	return ends, anchor, nil
}
