// Package synth builds random crooked storeys with known coordinates, surveys them like a layperson would, and
// measures how well the solver does. It is not part of the released program.
package synth

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/layer87-labs/nosquare/internal/plane"
)

// Everything in mm.
const (
	columns, rows = 3, 2
	nodeShift     = 120.0 // wall axes run askew by up to this much per end
	cornerJitter  = 8.0   // every corner on top of that, 1 sigma
	usualBulge    = 2.0   // opening edge off the straight wall line, 1 sigma
	revealSkew    = 10.0  // far jamb shifted along the wall, 1 sigma
	cornerGap     = 150.0 // wall left between a corner and an opening
)

type point = plane.P2

// axis is the part of a wall axis between two crossings.
type axis struct {
	vertical bool
	i, j     int
}

// outside returns the outline side of an axis, or -1 inside the house.
func (a axis) outside() int {
	switch {
	case !a.vertical && a.j == 0:
		return 0
	case a.vertical && a.i == columns:
		return 1
	case !a.vertical && a.j == rows:
		return 2
	case a.vertical && a.i == 0:
		return 3
	}
	return -1
}

// room has its corners counter-clockwise; onSide has the points on the side that starts at a corner.
type room struct {
	id     string
	ring   []string
	onSide map[string][]string
}

type side struct {
	room       *room
	start, end string
}

func (r *room) sides() []side {
	result := make([]side, len(r.ring))
	for i, p := range r.ring {
		result[i] = side{r, p, r.ring[(i+1)%len(r.ring)]}
	}
	return result
}

func (r *room) points() []string {
	var result []string
	for _, p := range r.ring {
		result = append(append(result, p), r.onSide[p]...)
	}
	return result
}

// opening is a door between two sides or a window in an outside wall. Its edges follow the ring of the near room.
type opening struct {
	id        string
	near, far side // far has no room for a window
	edges     [2]string
	farEdges  [2]string // opposite edges
}

func (o *opening) window() bool { return o.far.room == nil }

// wall has one or two rooms.
type wall struct {
	axis  axis
	sides []side
}

// House is a storey with the true place of every point.
type House struct {
	rooms    []*room
	openings []*opening
	outline  []string
	walls    []*wall
	truth    map[string]point
}

func (h *House) distance(p, q string) float64 { return plane.Dist(h.truth[p], h.truth[q]) }

// offset is the distance of p to the left of a -> b.
func (h *House) offset(p, a, b string) float64 {
	chord := h.truth[b].Sub(h.truth[a])
	return chord.Cross(h.truth[p].Sub(h.truth[a])) / math.Hypot(chord[0], chord[1])
}

func (h *House) corners() []string {
	var result []string
	for _, r := range h.rooms {
		result = append(result, r.ring...)
	}
	return result
}

type source struct{ *rand.Rand }

func newSource(seed, stream uint64) source { return source{rand.New(rand.NewPCG(seed, stream))} }

func (s source) between(low, high float64) float64 { return low + s.Float64()*(high-low) }

// NewHouse builds the house of a seed. drawn: the same house as an architect would draw it, with straight walls and
// right angles.
func NewHouse(seed uint64, bulge float64, drawn bool) *House {
	b := &houseBuilder{House: &House{truth: map[string]point{}}, random: newSource(seed, 1), bulge: bulge, crooked: 1}
	if drawn {
		b.bulge, b.crooked = 0, 0
	}
	b.crossings()
	b.thicknesses()
	b.allRooms()
	b.outside()
	b.doors()
	b.windows()
	for _, r := range b.rooms {
		for start, stops := range r.onSide {
			a, u := b.truth[start], plane.Unit(b.truth[start], b.truth[r.ring[(slices.Index(r.ring, start)+1)%len(r.ring)]])
			slices.SortFunc(stops, func(p, q string) int {
				return cmp.Compare(b.truth[p].Sub(a).Dot(u), b.truth[q].Sub(a).Dot(u))
			})
		}
	}
	return b.House
}

type houseBuilder struct {
	*House
	random  source
	bulge   float64
	crooked float64
	nodes   [columns + 1][rows + 1]point
	half    map[axis][2]float64 // half the wall thickness at both ends
	byAxis  map[axis]*wall
}

// crossings of the wall axes; the four outside walls stay straight.
func (b *houseBuilder) crossings() {
	var x [columns + 1]float64
	var y [rows + 1]float64
	for i := range columns {
		x[i+1] = x[i] + b.random.between(3300, 5200)
	}
	for j := range rows {
		y[j+1] = y[j] + b.random.between(3200, 4800)
	}
	for i := range x {
		for j := range y {
			b.nodes[i][j] = point{
				x[i] + b.crooked*b.random.between(-nodeShift, nodeShift), y[j] + b.crooked*b.random.between(-nodeShift, nodeShift),
			}
		}
	}
	onto := func(p, from, to point) point {
		u := plane.Unit(from, to)
		return from.Add(p.Sub(from).Dot(u), u)
	}
	for i := 1; i < columns; i++ {
		for _, j := range []int{0, rows} {
			b.nodes[i][j] = onto(b.nodes[i][j], b.nodes[0][j], b.nodes[columns][j])
		}
	}
	for j := 1; j < rows; j++ {
		for _, i := range []int{0, columns} {
			b.nodes[i][j] = onto(b.nodes[i][j], b.nodes[i][0], b.nodes[i][rows])
		}
	}
}

// thicknesses: one inner wall is a wedge.
func (b *houseBuilder) thicknesses() {
	b.half = map[axis][2]float64{}
	var inner []axis
	add := func(a axis) {
		t := 160.0
		if a.outside() < 0 {
			t = b.random.between(60, 110)
			inner = append(inner, a)
		}
		b.half[a] = [2]float64{t, t}
	}
	for i := range columns + 1 {
		for j := range rows {
			add(axis{true, i, j})
		}
	}
	for i := range columns {
		for j := range rows + 1 {
			add(axis{false, i, j})
		}
	}
	wedge := [2]float64{75, 150}
	if b.random.Float64() < 0.5 {
		wedge = [2]float64{150, 75}
	}
	b.half[inner[b.random.IntN(len(inner))]] = wedge
}

func (b *houseBuilder) jitter(p point, times float64) point {
	d := times * cornerJitter * b.crooked
	return p.Add(1, point{d * b.random.NormFloat64(), d * b.random.NormFloat64()})
}

func (b *houseBuilder) allRooms() {
	b.byAxis = map[axis]*wall{}
	notched := b.random.IntN(columns * rows)
	for j := range rows {
		for i := range columns {
			r := &room{id: string(rune('a' + j*columns + i)), onSide: map[string][]string{}}
			corners := [4]point{b.nodes[i][j], b.nodes[i+1][j], b.nodes[i+1][j+1], b.nodes[i][j+1]}
			axes := [4]axis{{false, i, j}, {true, i + 1, j}, {false, i, j + 1}, {true, i, j}}
			var lines [4][2]point
			for k, a := range axes {
				t := b.half[a]
				if k >= 2 { // these run against the direction of the axis
					t[0], t[1] = t[1], t[0]
				}
				p, q := corners[k], corners[(k+1)%4]
				left := plane.Left(plane.Unit(p, q))
				lines[k] = [2]point{p.Add(t[0], left), q.Add(t[1], left)}
			}
			walls := map[string]axis{} // by the corner where the wall starts
			for k := range 4 {
				name := r.id + strconv.Itoa(k+1)
				r.ring = append(r.ring, name)
				b.truth[name] = b.jitter(meet(lines[(k+3)%4], lines[k]), 1)
				walls[name] = axes[k]
			}
			if j*columns+i == notched {
				b.notch(r, walls)
			}
			b.rooms = append(b.rooms, r)
			for _, s := range r.sides() {
				a, ok := walls[s.start]
				if !ok {
					continue
				}
				if b.byAxis[a] == nil {
					b.byAxis[a] = &wall{axis: a}
					b.walls = append(b.walls, b.byAxis[a])
				}
				b.byAxis[a].sides = append(b.byAxis[a].sides, s)
			}
		}
	}
}

// notch cuts a boxed-in chimney or closet out of one corner: the room becomes L-shaped.
func (b *houseBuilder) notch(r *room, walls map[string]axis) {
	k := b.random.IntN(4)
	corner := r.ring[k]
	c, before, after := b.truth[corner], b.truth[r.ring[(k+3)%4]], b.truth[r.ring[(k+1)%4]]
	p := c.Add(b.random.between(900, 1500), plane.Unit(c, before))
	q := c.Add(b.random.between(900, 1500), plane.Unit(c, after))
	b.truth[corner+"a"], b.truth[corner+"b"] = p, q
	b.truth[corner+"r"] = b.jitter(p.Add(1, q.Sub(c)), 2)
	delete(b.truth, corner)
	walls[corner+"b"] = walls[corner]
	delete(walls, corner)
	r.ring = slices.Replace(r.ring, k, k+1, corner+"a", corner+"r", corner+"b")
}

func (b *houseBuilder) outside() {
	c := [4]point{b.nodes[0][0], b.nodes[columns][0], b.nodes[columns][rows], b.nodes[0][rows]}
	var lines [4][2]point
	for k := range 4 {
		p, q := c[k], c[(k+1)%4]
		left := plane.Left(plane.Unit(p, q))
		lines[k] = [2]point{p.Add(-160, left), q.Add(-160, left)}
	}
	for k := range 4 {
		name := "x" + strconv.Itoa(k+1)
		b.outline = append(b.outline, name)
		b.truth[name] = meet(lines[(k+3)%4], lines[k])
	}
}

// edge puts a point on a side at the foot of xy, slightly off the straight line.
func (b *houseBuilder) edge(s side, xy point, tag string) string {
	a, u := b.truth[s.start], plane.Unit(b.truth[s.start], b.truth[s.end])
	name := s.room.id + "-" + tag
	b.truth[name] = a.Add(xy.Sub(a).Dot(u), u).Add(b.bulge*b.random.NormFloat64(), plane.Left(u))
	s.room.onSide[s.start] = append(s.room.onSide[s.start], name)
	return name
}

func (b *houseBuilder) doors() {
	var inner []*wall
	for _, w := range b.walls {
		if len(w.sides) == 2 {
			inner = append(inner, w)
		}
	}
	for _, w := range b.connecting(inner) {
		near, far := w.sides[0], w.sides[1]
		a, u := b.truth[near.start], plane.Unit(b.truth[near.start], b.truth[near.end])
		along := func(p string) float64 { return b.truth[p].Sub(a).Dot(u) }
		low, high := max(0, along(far.end))+cornerGap, min(along(near.end), along(far.start))-cornerGap
		width := b.random.between(700, 900)
		from := b.random.between(low, high-width)
		tag := "door" + strconv.Itoa(len(b.openings)+1)
		o := &opening{id: tag, near: near, far: far}
		for i, at := range [2]float64{from, from + width} {
			o.edges[i] = b.edge(near, a.Add(at, u), tag+"lr"[i:i+1])
		}
		for i := range 2 {
			o.farEdges[i] = b.edge(far, b.truth[o.edges[i]].Add(b.random.NormFloat64()*revealSkew, u), tag+"rl"[i:i+1])
		}
		b.openings = append(b.openings, o)
	}
}

// connecting chooses doors so that every room is reachable, plus half of the remaining walls.
func (b *houseBuilder) connecting(walls []*wall) []*wall {
	group := map[*room]*room{}
	for _, r := range b.rooms {
		group[r] = r
	}
	chosen := map[*wall]bool{}
	for _, n := range b.random.Perm(len(walls)) {
		p, q := group[walls[n].sides[0].room], group[walls[n].sides[1].room]
		if p != q {
			for r, g := range group {
				if g == q {
					group[r] = p
				}
			}
			chosen[walls[n]] = true
		} else if b.random.Float64() < 0.5 {
			chosen[walls[n]] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(walls), func(w *wall) bool { return !chosen[w] })
}

func (b *houseBuilder) windows() {
	for facade := range 4 {
		var walls []*wall
		for _, w := range b.walls {
			if w.axis.outside() == facade {
				walls = append(walls, w)
			}
		}
		glazed := make([]bool, len(walls))
		for i := range glazed {
			glazed[i] = b.random.Float64() < 0.8
		}
		glazed[b.random.IntN(len(walls))] = true // no facade without a window
		for i, w := range walls {
			if !glazed[i] {
				continue
			}
			s := w.sides[0]
			a, c := b.truth[s.start], b.truth[s.end]
			length, u, count := plane.Dist(a, c), plane.Unit(a, c), 1.0
			if length > 4000 && b.random.Float64() < 0.5 {
				count = 2
			}
			slot := length / count
			for n := range int(count) {
				width := b.random.between(800, 1300)
				from := float64(n)*slot + b.random.between(cornerGap, slot-width-cornerGap)
				tag := "win" + strconv.Itoa(len(b.openings)+1)
				o := &opening{id: tag, near: s, far: side{start: b.outline[facade], end: b.outline[(facade+1)%4]}}
				for k, at := range [2]float64{from, from + width} {
					o.edges[k] = b.edge(s, a.Add(at, u), tag+"lr"[k:k+1])
				}
				b.openings = append(b.openings, o)
			}
		}
	}
}

func meet(first, second [2]point) point {
	u, v := first[1].Sub(first[0]), second[1].Sub(second[0])
	return first[0].Add(second[0].Sub(first[0]).Cross(v)/u.Cross(v), u)
}

// inSight reports whether the straight line between two points of the ring runs inside it.
func (h *House) inSight(names []string, p, q string) bool {
	i, j := slices.Index(names, p), slices.Index(names, q)
	ring := make(plane.Ring, len(names))
	for k, name := range names {
		ring[k] = h.truth[name]
	}
	left := func(o, a, b point) float64 { return a.Sub(o).Cross(b.Sub(o)) }
	for k := range ring {
		l := (k + 1) % len(ring)
		if k == i || k == j || l == i || l == j {
			continue
		}
		a, b := ring[k], ring[l]
		if left(ring[i], ring[j], a)*left(ring[i], ring[j], b) < 0 && left(a, b, ring[i])*left(a, b, ring[j]) < 0 {
			return false
		}
	}
	return ring.Contains(plane.Mid(ring[i], ring[j]))
}

func (h *House) diagonals(r *room) [][2]string {
	var result [][2]string
	n := len(r.ring)
	for i := range n {
		for j := i + 2; j < n; j++ {
			if j-i < n-1 && h.inSight(r.ring, r.ring[i], r.ring[j]) {
				result = append(result, [2]string{r.ring[i], r.ring[j]})
			}
		}
	}
	return result
}
