package advice

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/layer87-labs/nosquare/geometry"
	"github.com/layer87-labs/nosquare/internal/plane"
	"github.com/layer87-labs/nosquare/observation"
	"github.com/layer87-labs/nosquare/solve"
	"github.com/layer87-labs/nosquare/survey"
)

// Needed are the values still to measure so that the rooms become good enough for a drawing, and the rating of each of
// those rooms once they are measured. No rooms means all. The catalogue comes from survey.Open.
//
// What positions depend on is chosen in the order it helps, until every room has reached the limit. Of the rest a
// drawing needs one height per room without one, and whatever else is asked first (openings, stairs, beams).
func Needed(ctx context.Context, c *survey.Catalogue, rooms map[string]bool) (map[string]bool, map[string]geometry.Grade, error) {
	a := &advisor{b: c.Building, r: c.Derived, c: c}
	wanted := func(id string) bool { return len(rooms) == 0 || rooms[id] }
	concerns := func(i *survey.Item) bool {
		if i.Room != "" {
			return wanted(i.Room)
		}
		for _, s := range c.Storeys {
			for _, o := range s.Openings {
				if o.ID == i.Opening {
					return slices.ContainsFunc(o.Rooms, wanted)
				}
			}
		}
		return true // what belongs to a whole storey
	}
	needed := map[string]bool{}
	var candidates [2][]*observation.Observation // the second are values outside the usual ones, taken only if needed
	var given []string                           // asked in any case, and counted before choosing
	walls := map[string]bool{}                   // whose thickness is asked, or was measured
	for _, o := range c.Building.Observations {
		if o.Kind == observation.Thickness && o.Provenance() == observation.Survey {
			walls[o.Wall] = true
		}
	}
	var thickness []*survey.Item
	for _, i := range c.Order {
		item := c.Items[i.Key]
		if !open(item) || !concerns(item) {
			continue
		}
		t := item.Template
		t.ID = item.Key
		positional := (t.Kind == observation.Distance || t.Kind == observation.Offset || t.Kind == observation.Thickness) &&
			item.Group != "niche" && item.Group != "beam_size" && item.Group != "spacing"
		if !positional {
			if item.Priority == 1 && item.Group != "height" {
				needed[item.Key] = true
			}
			continue
		}
		if a.said(item) {
			continue
		}
		if t.Kind == observation.Thickness {
			thickness = append(thickness, item)
		}
		k := 0
		if item.Priority > 2 {
			k = 1
		}
		candidates[k] = append(candidates[k], &t)
		if item.Group == "width" && item.Priority == 1 {
			needed[item.Key] = true
			given = append(given, item.Key)
		}
	}
	// one height per room that nobody has measured there, even where a plan gives one
	for _, room := range c.Rooms() {
		if !wanted(room.ID) || slices.ContainsFunc(room.Items, func(i *survey.Item) bool { return i.Group == "height" && i.IsMeasured() }) {
			continue
		}
		if k := slices.IndexFunc(room.Items, func(i *survey.Item) bool { return i.Group == "height" && open(i) }); k >= 0 {
			needed[room.Items[k].Key] = true
		}
	}

	// A room is good enough when every point of its outline is, the edges of openings among them: where a door or a
	// window sits on its wall must follow from what is measured. The rooms of one storey must also fit together.
	type target struct {
		points []string
		limit  float64
	}
	var targets []target
	var ids []string
	var corners [][]string
	for _, s := range c.Storeys {
		var together []string
		rooms := 0
		for _, room := range s.Rooms {
			if !wanted(room.ID) {
				continue
			}
			if c.Derived.Report.Quality.Rooms[room.ID].Sigma == nil { // nothing to calculate with yet: all its sides
				for _, i := range room.Items {
					if i.Group == "side" && open(i) {
						needed[i.Key] = true
					}
				}
				continue
			}
			ids, corners = append(ids, room.ID), append(corners, room.Corners)
			targets = append(targets, target{room.Boundary, solve.DrawingRoom})
			together = append(together, room.Corners...)
			rooms++
		}
		if rooms > 1 {
			slices.Sort(together)
			targets = append(targets, target{slices.Compact(together), solve.DrawingStorey})
		}
	}
	spread := func(s *solve.Solution, points []string) float64 {
		var placed []string // a point without a place cannot be reached by measuring a distance
		for _, p := range points {
			if _, ok := s.XY[p]; ok {
				placed = append(placed, p)
			}
		}
		sigma, ok := s.Spread(placed)
		if !ok {
			return math.Inf(1)
		}
		return sigma
	}
	edges := geometry.OpeningOf(c.Building)
	plan := c.Derived.Plan
	then, all := plan, candidates[0]
	for _, extra := range [][]*observation.Observation{nil, candidates[1]} {
		all = append(all, extra...)
		equations := geometry.Planned(c.Building, all)
		every := make([]string, len(equations))
		for i, e := range equations {
			every[i] = e.ID
		}
		// what cannot be reached even with everything measured must not make everything be asked
		best := plan.With(equations, every)
		limits := make([]float64, len(targets))
		reachable := true
		for k, t := range targets {
			limits[k] = spread(best, t.points)
			reachable = reachable && limits[k] <= t.limit
			limits[k] = max(t.limit, limits[k]*1.05)
		}
		within := func(s *solve.Solution) bool {
			for k, t := range targets {
				if spread(s, t.points) > limits[k] {
					return false
				}
			}
			return true
		}
		chosen, reached := plan.Until(equations, given, edges, within)
		if !reachable && len(extra) == 0 && len(candidates[1]) > 0 {
			continue
		}
		var outline []string
		for _, id := range ids {
			outline = append(outline, c.Room(id).Boundary...)
		}
		var err error
		chosen, then, err = a.determine(ctx, choosing{candidates: all, equations: equations, given: given,
			chosen: chosen, outline: outline, within: within, then: reached})
		if err != nil {
			return nil, nil, err
		}
		for _, key := range chosen {
			needed[key] = true
		}
		break
	}
	for _, item := range thickness { // a drawing shows how thick a wall is: one value per wall
		if wall := item.Template.Wall; needed[item.Key] {
			walls[wall] = true
		}
	}
	for _, item := range thickness {
		wall := item.Template.Wall
		if _, known := c.Facts.Thickness[wall]; !known && !walls[wall] {
			walls[wall], needed[item.Key] = true, true
		}
	}
	after := map[string]geometry.Grade{}
	for k, id := range ids {
		sigma := spread(then, corners[k])
		rating := geometry.Grade{Grade: solve.Grade(sigma, !math.IsInf(sigma, 1), solve.DrawingRoom)}
		if !math.IsInf(sigma, 1) {
			rounded := plane.R1(sigma)
			rating.Sigma = &rounded
		}
		after[id] = rating
	}
	return needed, after, nil
}

// mostPruned values; dropping the needless ones costs the square of their number.
const mostPruned = 120

type choosing struct {
	candidates    []*observation.Observation
	equations     []solve.Equation
	given, chosen []string
	outline       []string // the points that must be determined
	within        func(*solve.Solution) bool
	then          *solve.Solution
}

// determine adds values until every point of the outline follows from measurements, the rule a drawing goes by, and
// then drops every value that neither this nor the accuracy needs. Small spreads alone do not do: what only hangs on
// a square corner assumed from the plan is as good as the assumption.
func (a *advisor) determine(ctx context.Context, in choosing) ([]string, *solve.Solution, error) {
	a.placed = map[string][2]float64{} // as drawn: in order along each wall
	for _, p := range a.r.Geometry.Points {
		if p.X != nil && p.Y != nil {
			a.placed[p.ID] = [2]float64{*p.X, *p.Y}
		}
	}
	templates := map[string]*observation.Observation{}
	for _, t := range in.candidates {
		templates[t.ID] = t
	}
	missing := func(keys []string) (map[string]bool, error) {
		var values []*observation.Observation
		for _, key := range slices.Concat(in.given, keys) {
			if t := a.expected(templates[key]); t != nil {
				values = append(values, t)
			}
		}
		found, err := geometry.Undetermined(ctx, a.b, values)
		if err != nil {
			return nil, err
		}
		result := map[string]bool{}
		for _, p := range in.outline {
			if found[p] {
				result[p] = true
			}
		}
		return result, nil
	}
	chosen := in.chosen
	// for every point still open: a diagonal of its room first, then a distance along its wall, then anything to it
	for _, group := range []string{"diagonal", "section", "side", "cross_a", "cross_b", "thickness", "thickness_b"} {
		open, err := missing(chosen)
		if err != nil {
			return nil, nil, err
		}
		if len(open) == 0 {
			break
		}
		served := map[string]bool{} // one value per point or room and round
		for _, t := range in.candidates {
			item := a.c.Items[t.ID]
			if item == nil || item.Group != group || slices.Contains(chosen, t.ID) || slices.Contains(in.given, t.ID) {
				continue
			}
			var helps []string
			if group == "diagonal" {
				if room := a.c.Room(item.Room); room != nil && slices.ContainsFunc(room.Boundary, func(p string) bool { return open[p] }) {
					helps = []string{item.Room}
				}
			} else {
				for _, p := range []string{t.From, t.To, t.At} {
					if open[p] {
						helps = append(helps, p)
					}
				}
			}
			if len(helps) > 0 && !slices.ContainsFunc(helps, func(h string) bool { return served[h] }) {
				for _, h := range helps {
					served[h] = true
				}
				chosen = append(chosen, t.ID)
			}
		}
	}
	plan := a.r.Plan
	then := plan.With(in.equations, slices.Concat(in.given, chosen))
	if len(chosen) > mostPruned {
		return chosen, then, nil
	}
	open, err := missing(chosen)
	if err != nil {
		return nil, nil, err
	}
	accurate := in.within(then)
	for k := len(chosen) - 1; k >= 0; k-- { // the last chosen help least
		without := slices.Delete(slices.Clone(chosen), k, k+1)
		trial := plan.With(in.equations, slices.Concat(in.given, without))
		if accurate && !in.within(trial) {
			continue
		}
		still, err := missing(without)
		if err != nil {
			return nil, nil, err
		}
		if len(still) <= len(open) {
			chosen, then = without, trial
		}
	}
	return chosen, then, nil
}

// expected is a planned measurement with the value the present solution predicts.
func (a *advisor) expected(t *observation.Observation) *observation.Observation {
	if t == nil {
		return nil
	}
	value := *t
	value.Source, value.Sigma = "survey", 3
	switch t.Kind {
	case observation.Distance:
		p, okP := a.placed[t.From]
		q, okQ := a.placed[t.To]
		if !okP || !okQ {
			return nil
		}
		value.Value = observation.Value{math.Hypot(p[0]-q[0], p[1]-q[1])}
	case observation.Thickness:
		item := a.c.Items[t.ID]
		mm := 200.0
		if v := cmp.Or(item.Expected, item.Guess); v != nil {
			mm = *v
		}
		value.Value = observation.Value{mm}
	default:
		return nil
	}
	return &value
}
