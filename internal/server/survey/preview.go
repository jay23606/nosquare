package survey

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/layer87-labs/nosquare/geometry"
)

// Overview returns summary and preview of a geometry that was computed before. Observations are not counted.
func Overview(raw []byte) (Summary, string, error) {
	g := &geometry.Geometry{}
	if err := json.Unmarshal(raw, g); err != nil {
		return Summary{}, "", err
	}
	return summarize(g), preview(g), nil
}

func summarize(g *geometry.Geometry) Summary {
	s := Summary{Names: map[string]string{}, Storeys: len(g.Storeys), Rooms: len(g.Rooms)}
	if g.Building.Name != nil {
		s.Name = short(*g.Building.Name)
	}
	// lists show hundreds of summaries at once, so they stay small whatever is in the files
	for _, language := range slices.Sorted(maps.Keys(g.Building.Names)) {
		if len(s.Names) < 20 && len(language) <= 35 {
			s.Names[language] = short(g.Building.Names[language])
		}
	}
	for _, storey := range g.Storeys {
		s.NetArea += storey.NetArea
	}
	s.NetArea = math.Round(s.NetArea*100) / 100
	return s
}

func short(name string) string {
	if runes := []rune(name[:min(len(name), 2000)]); len(runes) > 200 {
		return string(runes[:200])
	}
	return name[:min(len(name), 2000)]
}

// preview draws the floor plan of the storey with the largest area as a small SVG. It consists of numbers and fixed
// text only, so nothing a user has written can get into a page with it. Colours come from the style sheet.
func preview(g *geometry.Geometry) string {
	var shown *geometry.Storey
	for _, s := range g.Storeys {
		if shown == nil || s.NetArea > shown.NetArea*1.02 {
			shown = s
		}
	}
	if shown == nil || shown.NetArea == 0 {
		return ""
	}
	var rooms, walls, openings strings.Builder
	low, high := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	draw := func(out *strings.Builder, ring [][2]float64) {
		for i, p := range ring {
			x, y := math.Round(p[0]/10), math.Round(-p[1]/10) // centimetres are fine enough
			low[0], low[1] = min(low[0], x), min(low[1], y)
			high[0], high[1] = max(high[0], x), max(high[1], y)
			fmt.Fprintf(out, "%c%g %g", "ML"[min(i, 1)], x, y)
		}
		if len(ring) > 0 {
			out.WriteByte('Z')
		}
	}
	for _, r := range g.Rooms {
		if r.Storey == shown.ID {
			draw(&rooms, pairs(r.Polygon))
		}
	}
	for _, w := range g.Walls {
		if w.Storey == shown.ID {
			for _, ring := range w.Footprint {
				draw(&walls, pairs(ring))
			}
		}
	}
	for _, o := range g.Openings {
		if o.Storey == shown.ID {
			a, b, c, d := o.QuadInside[0], o.QuadInside[1], o.QuadOutside[1], o.QuadOutside[0]
			draw(&openings, [][2]float64{{a[0], a[1]}, {b[0], b[1]}, {c[0], c[1]}, {d[0], d[1]}})
		}
	}
	if math.IsInf(low[0], 0) || rooms.Len()+walls.Len()+openings.Len() > 200_000 {
		return ""
	}
	return fmt.Sprintf(`<svg class="plan" viewBox="%g %g %g %g" aria-hidden="true"><path class="r" d="%s"/><path class="w" d="%s"/><path class="o" d="%s"/></svg>`,
		low[0], low[1], high[0]-low[0], high[1]-low[1], rooms.String(), walls.String(), openings.String())
}

func pairs[R ~[]P, P ~[2]float64](ring R) [][2]float64 {
	result := make([][2]float64, len(ring))
	for i, p := range ring {
		result[i] = p
	}
	return result
}
