package solve_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/layer87-labs/nosquare/solve"
)

// equation is written as a list: id, kind, points, value, sigma, source.
type equation solve.Equation

func (e *equation) UnmarshalJSON(data []byte) error {
	var value json.RawMessage
	fields := []any{&e.ID, &e.Kind, &e.Points, &value, &e.Sigma, &e.Source}
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if value[0] == '[' {
		return json.Unmarshal(value, &e.Value)
	}
	return json.Unmarshal(value, &e.Value[0])
}

func equations(list []equation) []solve.Equation {
	result := make([]solve.Equation, len(list))
	for i, e := range list {
		result[i] = solve.Equation(e)
	}
	return result
}

type named struct {
	ID    string
	Value float64
}

func (n *named) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&n.ID, &n.Value})
}

type golden struct {
	Points    []string
	Equations []equation
	Origin    string
	XAxis     string `json:"x_axis"`
	Rings     [][]string
	Sides     [][]string
	Doors     [][4]string
	Solution  struct {
		XY         map[string][2]float64
		Sigma      map[string]float64
		Determined []string
		Conflicts  []struct {
			Strength         string
			Test             float64
			Suspects, Others []named
		}
		Scatter      float64
		Straightness *float64
		Folded       []int
	}
	Candidates []equation
	Openings   map[string]string
	Next       []named
}

func (g *golden) problem() *solve.Problem {
	return &solve.Problem{
		Points: g.Points, Equations: equations(g.Equations), Origin: g.Origin, XAxis: g.XAxis,
		Rings: g.Rings, Sides: g.Sides, Doors: g.Doors,
	}
}

func ids(suspects []solve.Suspect) string {
	var names []string
	for _, s := range suspects {
		names = append(names, s.ID)
	}
	return strings.Join(names, " ")
}

// wrongInReference are surveys with half-measured doors where the reference puts a door, and the rooms behind it, in a
// wrong place. TestHalfMeasuredDoorsFindTheirPlace has what is true there.
var wrongInReference = map[string]bool{"half-10004-70": true, "half-10006-60": true}

func TestSameSolutionAsTheReference(t *testing.T) {
	files, err := filepath.Glob("testdata/golden/*.json")
	if err != nil || len(files) != 20 {
		t.Fatalf("%d golden files, %v", len(files), err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		if wrongInReference[name] {
			continue
		}
		t.Run(name, func(t *testing.T) {
			g := readGolden(t, name)
			got, err := solve.LikeReference.Solve(t.Context(), g.problem())
			if err != nil {
				t.Fatal(err)
			}
			compare(t, g, got)
		})
	}
}

func readGolden(t *testing.T, name string) *golden {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "golden", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return &g
}

func TestHalfMeasuredDoorsFindTheirPlace(t *testing.T) {
	for _, c := range []struct {
		name, from, to   string
		truth, reference float64
	}{
		{"half-10004-70", "p-C2", "p-F3", 7683, 7296},
		{"half-10006-60", "p-E3", "p-F4", 128, 1092}, // two rooms back to back
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := solve.Robust{}.Solve(t.Context(), readGolden(t, c.name).problem())
			if err != nil {
				t.Fatal(err)
			}
			a, b := s.XY[c.from], s.XY[c.to]
			if d := math.Hypot(a[0]-b[0], a[1]-b[1]); math.Abs(d-c.truth) > 100 {
				t.Errorf("%s to %s is %.0f mm, in truth %.0f (reference: %.0f)", c.from, c.to, d, c.truth, c.reference)
			}
		})
	}
}

func compare(t *testing.T, g *golden, got *solve.Solution) {
	t.Helper()
	want := g.Solution
	if len(got.XY) != len(want.XY) {
		t.Errorf("%d points placed, want %d", len(got.XY), len(want.XY))
	}
	determined := map[string]bool{}
	for _, p := range want.Determined {
		determined[p] = true
	}
	worst, worstSigma, at, atSigma := 0.0, 0.0, "", ""
	for p, xy := range want.XY {
		if got.Determined[p] != determined[p] {
			t.Errorf("%s determined: %v, want %v", p, got.Determined[p], determined[p])
		}
		if d := math.Hypot(got.XY[p][0]-xy[0], got.XY[p][1]-xy[1]); want.Sigma[p] < 100 && d > worst {
			worst, at = d, p
		}
		if d := math.Abs(got.Sigma(p)/max(want.Sigma[p], 0.1) - want.Sigma[p]/max(want.Sigma[p], 0.1)); d > worstSigma {
			worstSigma, atSigma = d, p
		}
	}
	if worst > 0.01 {
		t.Errorf("%s is %.3f mm off", at, worst)
	}
	if worstSigma > 0.01 {
		t.Errorf("sigma of %s is %.3f, want %.3f", atSigma, got.Sigma(atSigma), want.Sigma[atSigma])
	}
	if len(got.Conflicts) != len(want.Conflicts) {
		t.Errorf("%d conflicts, want %d", len(got.Conflicts), len(want.Conflicts))
	}
	for i, c := range got.Conflicts[:min(len(got.Conflicts), len(want.Conflicts))] {
		w := want.Conflicts[i]
		var suspects, others []string
		for _, s := range w.Suspects {
			suspects = append(suspects, s.ID)
		}
		for _, s := range w.Others {
			others = append(others, s.ID)
		}
		if c.Strength != w.Strength || math.Abs(c.Test-w.Test) > 0.01 {
			t.Errorf("conflict %d: %s %.3f, want %s %.3f", i, c.Strength, c.Test, w.Strength, w.Test)
		}
		if ids(c.Suspects) != strings.Join(suspects, " ") || ids(c.Others) != strings.Join(others, " ") {
			t.Errorf("conflict %d:\n got %s | %s\nwant %s | %s", i, ids(c.Suspects), ids(c.Others), suspects, others)
		}
	}
	if math.Abs(got.Scatter-want.Scatter) > 1e-3 {
		t.Errorf("scatter %.4f, want %.4f", got.Scatter, want.Scatter)
	}
	if (got.Straightness == nil) != (want.Straightness == nil) ||
		got.Straightness != nil && math.Abs(*got.Straightness-*want.Straightness) > 1e-2 {
		t.Errorf("straightness %v, want %v", got.Straightness, want.Straightness)
	}
	if len(got.Folded) != len(want.Folded) {
		t.Errorf("folded %v, want %v", got.Folded, want.Folded)
	}
	var next, expected []string
	advice := got.RankNext(equations(g.Candidates), 12, g.Openings)
	for i, a := range advice {
		next = append(next, a.ID)
		if i < len(g.Next) && math.Abs(a.Gain-g.Next[i].Value) > 0.01*math.Abs(g.Next[i].Value)+0.001 {
			t.Errorf("gain of %s: %.4f, want %.4f", a.ID, a.Gain, g.Next[i].Value)
		}
	}
	for _, n := range g.Next {
		expected = append(expected, n.ID)
	}
	if strings.Join(next, " ") != strings.Join(expected, " ") {
		t.Errorf("next measurements\n got %v\nwant %v", next, expected)
	}
}
