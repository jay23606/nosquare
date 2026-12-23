package draw

import (
	"math"
	"slices"
	"strings"

	"github.com/layer87-labs/nosquare/geometry"
	"github.com/layer87-labs/nosquare/internal/plane"
	"github.com/layer87-labs/nosquare/observation"
)

// stampRow is one line of a room stamp; level puts the mark of a finished floor in front.
type stampRow struct {
	text   string
	height float64 // paper mm
	bold   bool
	level  bool
}

func (p *plan) stamps() {
	for _, r := range p.m.roomsOn(p.id) {
		p.m.kit.At(r.ID)
		p.stamp(r)
	}
}

// inHeight returns rows with a height for the first one and for the others.
func inHeight(rows []stampRow, first, others float64, levels bool) []stampRow {
	result := make([]stampRow, len(rows))
	for i, r := range rows {
		if r.height = others; i == 0 {
			r.height = first
		}
		r.level = r.level && levels
		result[i] = r
	}
	return result
}

// stampVariants are the texts of a room stamp from complete to short.
func (p *plan) stampVariants(r *geometry.Room) [][]stampRow {
	m, h, word := p.m, p.textHeight(), p.m.t.word
	const small = 1.8
	row := func(text string) []stampRow { return []stampRow{{text: text, height: h}} }
	name := []stampRow{{text: m.name(r.Named), height: h * 1.25, bold: true}}
	if p.base {
		return [][]stampRow{inHeight(name, h, h, false)}
	}
	knows := m.knows(r)
	if knows == unmeasured {
		return [][]stampRow{append(name, row(word["undetermined"])...)}
	}
	if r.Floor.Kind == "none" {
		full := append(name, row(word["open_below"])...)
		return [][]stampRow{full, inHeight(full, small, small, false)}
	}
	about := ""
	if knows == partial {
		about = "~"
	}
	size := row(about + squareMetres(value(r.Area), m))
	var finish, clear, mark, source []stampRow
	if text := m.finish(r); text != "" {
		finish = row(text)
	}
	if heights := r.ClearHeight; r.Ceiling.Kind != "none" && (knows == certain || heights.Determined) {
		by, sign := step(ofClear(heights)), ""
		span := m.numbers.metres(heights.Max, by)
		if heights.Max-heights.Min >= 10 {
			span = m.numbers.metres(heights.Min, by) + "–" + span
		}
		if heights.Provenance == observation.Assumed {
			sign = "~"
		}
		clear = row(word["clear_height"] + " " + sign + span)
	}
	if floor, ok := m.floorLevel(r); ok {
		mark = row(m.numbers.level(floor, step(ofRoom(r))))
		mark[0].level = true
	}
	if r.Provenance != observation.Survey && m.anySurveyed() {
		text := word["assumed"]
		if r.Provenance == observation.Plan {
			text = word["from_plan"]
		}
		source = []stampRow{{text: text, height: small}}
	}
	if knows == partial {
		return partlyMeasured(name, size, clear, mark, m.missing(r), word["partly_measured"])
	}
	join := func(parts ...[]stampRow) []stampRow {
		var result []stampRow
		for _, x := range parts {
			result = append(result, x...)
		}
		return result
	}
	short := inHeight(join(name, size, clear, mark), h, small, true)
	return [][]stampRow{
		join(name, size, finish, clear, mark, source), join(name, size, clear, mark), short,
		short[:min(3, len(short))], short[:min(2, len(short))], inHeight(join(name, size), small, small, false),
	}
}

// partlyMeasured are the variants of the stamp of a room that lacks measurements; every one says so.
func partlyMeasured(name, size, clear, mark []stampRow, missing, partly string) [][]stampRow {
	const small = 1.8
	note := []stampRow{{text: missing, height: small}}
	first := name[0]
	first.height = size[0].height
	short := []stampRow{first}
	for _, x := range slices.Concat(size, clear, note) {
		x.height = small
		short = append(short, x)
	}
	return [][]stampRow{
		slices.Concat(name, size, clear, mark, note), slices.Concat(name, size, clear, note),
		slices.Concat(name, size, []stampRow{{text: partly, height: small}}),
		slices.Concat(name, []stampRow{{text: size[0].text + ", " + partly, height: small}}), short,
		{short[0], short[1], short[len(short)-1]},
		{{text: name[0].text, height: small, bold: true}, short[1], short[len(short)-1]},
		{{text: name[0].text, height: small, bold: true}, short[1], {text: partly, height: small}},
	}
}

// missing says what a room lacks to be determined.
func (m *Model) missing(r *geometry.Room) string {
	word := m.t.word
	var parts []string
	for _, x := range r.Measured.Missing {
		if text := word["missing_"+x]; text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return word["partly_measured"]
	}
	return m.t.fill("missing", "what", strings.Join(parts, ", "))
}

func (m *Model) anySurveyed() bool {
	for _, r := range m.rooms {
		if r.Provenance == observation.Survey {
			return true
		}
	}
	return false
}

func squareMetres(value float64, m *Model) string { return m.numbers.decimal(value, 2) + " m²" }

func (p *plan) stamp(r *geometry.Room) {
	room := p.m.kit.Difference(p.m.kit.Inner(r.Polygon), p.solid)
	if room.Empty() {
		return
	}
	least := math.Inf(1)
	var at p2
	var rows []stampRow
	angle := 0.0
	for n, variant := range p.stampVariants(r) {
		for _, turn := range []float64{0, 90} {
			extra := 0.12*float64(n) + turn/300
			if cost, spot, ok := p.spaceIn(room, variant, turn); ok && cost+extra < least-1e-9 {
				least, at, rows, angle = cost+extra, spot, variant, turn
			}
		}
		if least < 0.12*float64(n)+0.15 {
			break
		}
	}
	if rows != nil {
		p.writeStamp(at, rows, angle, r.ID)
	}
}

func (p *plan) stampSize(rows []stampRow) (width, height float64) {
	height = p.mm(1.3) * float64(len(rows)-1)
	for _, r := range rows {
		w := textWidth(r.text, p.mm(r.height), r.bold)
		if r.level {
			w += p.mm(r.height * 1.6)
		}
		width, height = max(width, w), height+p.mm(r.height)
	}
	return width, height
}

// spaceIn looks for the best place of a stamp in a room.
func (p *plan) spaceIn(room shape, rows []stampRow, angle float64) (least float64, best p2, ok bool) {
	w, h := p.stampSize(rows)
	if angle != 0 {
		w, h = h, w
	}
	areas := room.Areas()
	low, high := room.Bounds()
	centre, _ := room.Centroid()
	inside := false
	for _, a := range areas {
		inside = inside || a.Contains(centre)
	}
	if !inside {
		centre = room.Inside()
	}
	pad, size := p.mm(0.8), max(high[0]-low[0], high[1]-low[1])
	const steps = 12
	least = math.Inf(1)
	try := func(at p2) {
		box := rectangle(at[0]-w/2-pad, at[1]-h/2-pad, at[0]+w/2+pad, at[1]+h/2+pad)
		covered := 0.0
		for _, a := range areas {
			covered += a.Shared(box)
		}
		cost := 5*(1-covered/area{box}.Size()) + 0.15*math.Hypot(at[0]-centre[0], at[1]-centre[1])/size
		if cost = plane.Round(cost, 6); cost >= least {
			return
		}
		if cost = plane.Round(cost+p.cost(box), 6); cost < least {
			least, best, ok = cost, at, true
		}
	}
	try(centre)
	for i := range steps {
		for j := range steps {
			try(p2{
				low[0] + (high[0]-low[0])*(float64(i)+0.5)/steps, low[1] + (high[1]-low[1])*(float64(j)+0.5)/steps,
			})
		}
	}
	return least, best, ok
}

func (p *plan) writeStamp(at p2, rows []stampRow, angle float64, id string) {
	_, y := p.stampSize(rows)
	y /= 2
	sin, cos := sincos(angle)
	turned := func(u, v float64) p2 { return p2{at[0] + u*cos - v*sin, at[1] + u*sin + v*cos} }
	style := p.style("A-ROOM-TEXT", "thin", "", id)
	for _, r := range rows {
		h := p.mm(r.height)
		y -= h / 2
		shift := 0.0
		if r.level {
			shift = h * 0.8
		}
		text := p.letter(turned(shift, y), r.text, r.height, style)
		text.Angle, text.Bold = angle, r.bold
		p.add(text.halo())
		p.text(text)
		if r.level { // finished floor: open triangle standing on its tip
			left, size := shift-text.width()/2-h*0.95, h*0.55
			p.ring(style, "", turned(left-size, y+size*0.9), turned(left+size, y+size*0.9), turned(left, y-size*0.9))
		}
		y -= h/2 + p.mm(1.3)
	}
}
