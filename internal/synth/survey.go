package synth

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/observation"
	"github.com/layer87-labs/nosquare/storage"
)

const (
	laser            = 3.0 // mm, 1 sigma
	foldingRule      = 2.0
	foldingRuleReach = 2000.0
	planSigma        = 50.0
	smallestError    = 30.0
)

// Profile says which measurements are taken. The sides of the rooms and one thickness per door always are.
type Profile struct {
	Placed    string // how openings are placed on their wall: "", near (one distance and the width) or all
	Doors     bool   // thickness at both edges and both distances from edge to opposite edge; windows as well
	Diagonals string // "", two (what fixes the shape and checks it) or all
	Checks    bool   // subtotals on walls with two openings and one brace per room
	Outside   bool   // lengths of the outside walls
	Bows      bool   // distance of every opening edge from a taut string along the wall
}

// Profiles by name.
var Profiles = map[string]Profile{
	"minimal":        {},
	"minimal+placed": {Placed: "near"},
	"minimal+doors":  {Placed: "all", Doors: true},
	"normal":         {Placed: "all", Doors: true, Diagonals: "two"},
	"full":           {Placed: "all", Doors: true, Diagonals: "all", Checks: true, Outside: true},
	"full+bows":      {Placed: "all", Doors: true, Diagonals: "all", Checks: true, Outside: true, Bows: true},
}

// value is a measurement and what it is for.
type value struct {
	observation.Observation
	group string
}

func (v value) with(number float64) value {
	v.Value = observation.Value{number}
	return v
}

// Building is the house as a model without measurements. plan adds corner positions read from a drawing.
func (h *House) Building(ctx context.Context, plan *House) (*building.Building, error) {
	type object = map[string]any
	names := func(points ...string) []string {
		result := make([]string, len(points))
		for i, p := range points {
			result[i] = "p-" + p
		}
		return result
	}
	face := func(s side) object {
		if s.room == nil {
			return object{"outline": "s-1", "edge": names(s.start, s.end)}
		}
		return object{"room": "r-" + s.room.id, "edge": names(s.start, s.end)}
	}
	var points, rooms, walls, openings []object
	for _, r := range h.rooms {
		for _, s := range r.sides() {
			points = append(points, object{"id": "p-" + s.start, "kind": "corner"})
			for _, p := range r.onSide[s.start] {
				points = append(points, object{"id": "p-" + p, "kind": "opening_edge", "on": names(s.start, s.end)})
			}
		}
		rooms = append(rooms, object{
			"id": "r-" + r.id, "name": r.id, "type": "core:room", "lod": 2, "boundary": names(r.points()...),
			"floor": object{"surface": "level"}, "ceiling": object{"surface": "level"},
		})
	}
	for _, p := range h.outline {
		points = append(points, object{"id": "p-" + p, "kind": "outline"})
	}
	for _, w := range h.walls {
		far := side{}
		if k := w.axis.outside(); k >= 0 {
			far.start, far.end = h.outline[k], h.outline[(k+1)%4]
		} else {
			far = w.sides[1]
		}
		walls = append(walls, object{"id": wallID(w.sides[0]), "type": "core:wall", "faces": []object{face(w.sides[0]), face(far)}})
	}
	for _, o := range h.openings {
		jambs, kind := object{"inside": names(o.edges[:]...)}, "core:window"
		if !o.window() {
			jambs["outside"], kind = names(o.farEdges[:]...), "core:door"
		}
		openings = append(openings, object{
			"id": "op-" + o.id, "type": kind, "host": wallID(o.near), "reference": "finished", "jambs": jambs,
		})
	}
	first := h.rooms[0].ring
	files := map[string][]byte{}
	for name, content := range map[string]any{
		"nosquare.yaml": object{
			"schema": 1, "nosquare": ">=0.1,<0.2", "locale": "en",
			"instruments": object{"laser": object{"sigma": laser}, "folding_rule": object{"sigma": foldingRule}, "plan": object{"sigma": planSigma}},
		},
		"model/building.yaml": object{
			"building": object{"id": "bldg-synth", "name": "Synthetic house", "datum": object{
				"storey": "s-1", "point": "p-" + first[0], "x_axis_to": "p-" + first[1],
			}},
			"storeys": []object{{"id": "s-1", "name": "Storey"}},
		},
		"model/storeys/1.yaml": object{
			"storey": object{"id": "s-1", "outline": names(h.outline...)},
			"points": points, "rooms": rooms, "walls": walls, "openings": openings,
		},
	} {
		data, err := json.Marshal(content) // JSON is YAML
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	b, err := building.Load(ctx, storage.NewMemory(files), building.Limits{})
	if err != nil {
		return nil, fmt.Errorf("synthetic house: %w", err)
	}
	if plan != nil {
		origin := plan.truth[first[0]]
		for _, p := range append(h.corners(), h.outline...) {
			at := plan.truth[p].Sub(origin)
			b.Observations = append(b.Observations, &observation.Observation{
				ID: "o-plan-" + p, Kind: observation.Coordinate, At: "p-" + p, Sigma: planSigma, Source: "plan",
				Value: observation.Value{math.Round(at[0]), math.Round(at[1])},
			})
		}
	}
	return b, nil
}

func wallID(s side) string { return "w-" + s.start + "-" + s.end }

// observed is the building with these measurements in addition to what the plan says.
func observed(b *building.Building, values []value) *building.Building {
	result := *b
	result.Observations = slices.Clone(b.Observations)
	for i := range values {
		result.Observations = append(result.Observations, &values[i].Observation)
	}
	return &result
}

// take is the survey without any error: every value is the true one.
func (h *House) take(profile Profile) []value {
	t := &taker{House: h}
	for _, r := range h.rooms {
		t.room(r, profile)
	}
	for _, o := range h.openings {
		if o.window() && !profile.Doors {
			continue
		}
		far := [2]string{o.far.start, o.far.end}
		if !o.window() {
			far = o.farEdges
		}
		count := 1
		if profile.Doors {
			count = 2
		}
		for _, p := range o.edges[:count] {
			t.add(value{observation.Observation{
				Kind: observation.Thickness, Wall: wallID(o.near), At: "p-" + p, Reference: "finished", Sigma: foldingRule,
				Value: observation.Value{math.Abs(h.offset(p, far[0], far[1]))},
			}, "thickness"})
		}
		if !o.window() && profile.Doors {
			t.distance(o.edges[0], o.farEdges[1], "crosswise")
			t.distance(o.edges[1], o.farEdges[0], "crosswise")
		}
	}
	if profile.Outside {
		for i, p := range h.outline {
			t.distance(p, h.outline[(i+1)%len(h.outline)], "outside")
		}
	}
	return t.values
}

type taker struct {
	*House
	values []value
}

func (t *taker) add(v value) {
	v.ID, v.Source = "o-"+strconv.Itoa(len(t.values)+1), "survey"
	t.values = append(t.values, v)
}

func (t *taker) distance(p, q, group string) {
	d := t.House.distance(p, q)
	sigma := laser
	if d < foldingRuleReach {
		sigma = foldingRule
	}
	t.add(value{observation.Observation{
		Kind: observation.Distance, From: "p-" + p, To: "p-" + q, Sigma: sigma, Value: observation.Value{d},
	}, group})
}

func (t *taker) room(r *room, profile Profile) {
	for _, s := range r.sides() {
		t.distance(s.start, s.end, "side")
	}
	for _, d := range t.chosenDiagonals(r, profile.Diagonals) {
		t.distance(d[0], d[1], "diagonal")
	}
	for _, s := range r.sides() {
		stops := r.onSide[s.start]
		switch {
		case len(stops) == 0:
			continue
		case profile.Placed == "all":
			here := s.start
			for _, p := range append(slices.Clone(stops), s.end) {
				t.distance(here, p, "chain")
				here = p
			}
			if profile.Checks && len(stops) > 2 {
				t.distance(s.start, stops[1], "subtotal")
			}
		case profile.Placed == "near":
			for i := 0; i+1 < len(stops); i += 2 {
				t.distance(s.start, stops[i], "chain")
				if t.measuredWidth(stops[i], stops[i+1]) {
					t.distance(stops[i], stops[i+1], "chain")
				}
			}
		}
		if profile.Bows {
			for _, p := range stops {
				t.add(value{observation.Observation{
					Kind: observation.Offset, At: "p-" + p, Chord: []string{"p-" + s.start, "p-" + s.end}, Sigma: foldingRule,
					Value: observation.Value{t.offset(p, s.start, s.end)},
				}, "bow"})
			}
		}
	}
	if profile.Checks {
		if p, q, ok := t.brace(r); ok {
			t.distance(p, q, "brace")
		}
	}
}

// measuredWidth is true on the near side of an opening: the width is taken once.
func (t *taker) measuredWidth(p, q string) bool {
	return slices.ContainsFunc(t.openings, func(o *opening) bool { return o.edges == [2]string{p, q} })
}

// chosenDiagonals: both in a quadrilateral. In an L-shape all from the inner corner and the longest others, or all.
func (t *taker) chosenDiagonals(r *room, which string) [][2]string {
	if which == "" {
		return nil
	}
	seen := t.diagonals(r)
	if which == "all" || len(r.ring) == 4 {
		return seen
	}
	var fan, rest [][2]string
	for _, d := range seen {
		if len(d[0]) == 3 && d[0][2] == 'r' || len(d[1]) == 3 && d[1][2] == 'r' {
			fan = append(fan, d)
		} else {
			rest = append(rest, d)
		}
	}
	slices.SortStableFunc(rest, func(a, b [2]string) int {
		return int(math.Copysign(1, t.House.distance(b[0], b[1])-t.House.distance(a[0], a[1])))
	})
	return append(fan, rest[:max(0, min(len(rest), len(r.ring)-2-len(fan)))]...)
}

// brace runs from one edge of an opening to the farthest corner in sight off that wall.
func (t *taker) brace(r *room) (from, to string, found bool) {
	longest := 0.0
	for _, s := range r.sides() {
		stops := r.onSide[s.start]
		for i := 0; i < len(stops); i += 2 {
			ring := slices.Insert(slices.Clone(r.ring), slices.Index(r.ring, s.start)+1, stops[i])
			for _, corner := range r.ring {
				if corner == s.start || corner == s.end || !t.inSight(ring, stops[i], corner) {
					continue
				}
				if d := t.House.distance(stops[i], corner); d > longest {
					longest, from, to, found = d, stops[i], corner, true
				}
			}
		}
	}
	return from, to, found
}

// furnished: cupboards and beds. Half of the diagonals cannot be measured, one side in ten only up to the furniture.
func furnished(values []value, random source) []value {
	var result []value
	for _, v := range values {
		if (v.group == "diagonal" || v.group == "brace") && random.Float64() < 0.5 {
			continue
		}
		if v.group == "side" && random.Float64() < 0.1 {
			v = v.with(v.Value.Number() - random.between(300, 900))
			v.Kind, v.Sigma = observation.Note, 0
		}
		result = append(result, v)
	}
	return result
}

// noisy adds instrument noise and reads off whole millimetres.
func noisy(values []value, random source, scatter float64) []value {
	result := make([]value, len(values))
	for i, v := range values {
		sigma := v.Sigma
		if sigma == 0 {
			sigma = laser
		}
		result[i] = v.with(math.Round(v.Value.Number() + random.NormFloat64()*sigma*scatter))
	}
	return result
}

// Mistakes are the kinds of gross errors.
var Mistakes = []string{"transposed", "wrong_point", "ten_cm", "small", "factor_ten"}

// mistaken is a wrong number for a measurement, at least 30 mm off; false when the kind cannot occur.
func (h *House) mistaken(v value, kind string, random source) (float64, bool) {
	number := v.Value.Number()
	sign := 1.0
	if random.Float64() < 0.5 {
		sign = -1
	}
	var options []float64
	switch kind {
	case "small":
		return number + sign*math.Round(random.between(smallestError, 60)), true
	case "ten_cm":
		return number + sign*100, true
	case "factor_ten":
		return math.Round(number / 10), true
	case "transposed":
		digits := strconv.Itoa(int(number))
		for i := range len(digits) - 1 {
			swapped := []byte(digits)
			swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			if n, err := strconv.Atoi(string(swapped)); err == nil && swapped[0] != '0' {
				options = append(options, float64(n))
			}
		}
	case "wrong_point":
		options = h.wrongPoints(v)
	}
	options = slices.DeleteFunc(options, func(o float64) bool { return math.Abs(o-number) < smallestError })
	if len(options) == 0 {
		return 0, false
	}
	return options[random.IntN(len(options))], true
}

// wrongPoints: one end held at the neighbouring point on the same ring, the noise of the reading kept.
func (h *House) wrongPoints(v value) []float64 {
	if v.Kind != observation.Distance {
		return nil
	}
	ends := [2]string{v.From[2:], v.To[2:]}
	noise := v.Value.Number() - h.distance(ends[0], ends[1])
	var result []float64
	for _, r := range h.rooms {
		names := r.points()
		for i, end := range ends {
			k, other := slices.Index(names, end), ends[1-i]
			if k < 0 {
				continue
			}
			for _, wrong := range []string{names[(k+len(names)-1)%len(names)], names[(k+1)%len(names)]} {
				if wrong != other {
					result = append(result, math.Round(h.distance(wrong, other)+noise))
				}
			}
		}
	}
	return result
}

// ProfileNames in the order of effort.
func ProfileNames() []string {
	return slices.SortedFunc(maps.Keys(Profiles), func(a, b string) int {
		order := []string{"minimal", "minimal+placed", "minimal+doors", "normal", "full", "full+bows"}
		return slices.Index(order, a) - slices.Index(order, b)
	})
}
