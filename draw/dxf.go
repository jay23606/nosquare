package draw

import (
	"bytes"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/layer87-labs/nosquare/internal/plane"
)

// A DXF file is a list of pairs: a number that says what follows, and a value. This is the version of AutoCAD 2010,
// which every CAD program reads. The building lies in model space at 1:1 in mm; the sheet with title block and a
// viewport to scale in a layout.

type dxfWriter struct {
	bytes.Buffer
	last    int // handle
	names   map[string]string
	used    []string // layers, in the order of their first use
	drawing float64  // scale of the building
	blocks  []dimensionBlock
}

type dimensionBlock struct {
	name, record string
	d            Dimension
}

// lineWeights a CAD file may have, 1/100 mm.
var lineWeights = []int{0, 5, 9, 13, 15, 18, 20, 25, 30, 35, 40, 50, 53, 60, 70, 80, 90, 100}

func (w *dxfWriter) handle() string {
	w.last++
	return strings.ToUpper(strconv.FormatInt(int64(w.last), 16))
}

// named is the handle of an object others refer to.
func (w *dxfWriter) named(name string) string {
	if w.names[name] == "" {
		w.names[name] = w.handle()
	}
	return w.names[name]
}

func (w *dxfWriter) text(code int, value string) {
	w.WriteString(strconv.Itoa(code) + "\n" + strings.NewReplacer("\n", " ", "\r", " ").Replace(value) + "\n")
}

func (w *dxfWriter) int(code, value int) { w.text(code, strconv.Itoa(value)) }

func (w *dxfWriter) number(code int, value float64) {
	text := strconv.FormatFloat(plane.Round(value, 6), 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	w.text(code, text)
}

// point writes x and y, and z when there is a third value.
func (w *dxfWriter) point(code int, values ...float64) {
	for i, v := range values {
		w.number(code+10*i, v)
	}
}

// pairs writes several texts: code, value, code, value.
func (w *dxfWriter) pairs(pairs ...any) {
	for i := 0; i < len(pairs); i += 2 {
		switch v := pairs[i+1].(type) {
		case string:
			w.text(pairs[i].(int), v)
		case int:
			w.int(pairs[i].(int), v)
		case float64:
			w.number(pairs[i].(int), v)
		}
	}
}

func (w *dxfWriter) section(name string, content func()) {
	w.pairs(0, "SECTION", 2, name)
	content()
	w.text(0, "ENDSEC")
}

func (s *Sheet) dxf(out io.Writer) error {
	// entities first: they tell which layers and blocks there are
	body := &dxfWriter{names: map[string]string{}, drawing: s.Scale(), last: 15}
	for _, x := range s.Drawing.Items {
		body.entity(x, s.Scale(), "*Model_Space")
	}
	body.viewports(s)
	for _, x := range s.Paper.Items {
		body.entity(x, 1, "*Paper_Space")
	}
	rest := &dxfWriter{names: body.names, used: body.used, drawing: body.drawing, last: body.last, blocks: body.blocks}
	rest.section("TABLES", func() { rest.tables(s) })
	rest.section("BLOCKS", rest.blockSection)
	rest.section("ENTITIES", func() { rest.Write(body.Bytes()) })
	rest.section("OBJECTS", func() { rest.objects(s) })
	rest.text(0, "EOF")

	head := &dxfWriter{}
	head.section("HEADER", func() {
		low, high := s.Drawing.bounds()
		head.pairs(9, "$ACADVER", 1, "AC1024", 9, "$DWGCODEPAGE", 3, "ANSI_1252", 9, "$INSUNITS", 70, 4, 9, "$MEASUREMENT", 70, 1,
			9, "$LUNITS", 70, 2, 9, "$LTSCALE", 40, 1.0, 9, "$PSLTSCALE", 70, 0)
		head.text(9, "$EXTMIN")
		head.point(10, low[0], low[1], 0)
		head.text(9, "$EXTMAX")
		head.point(10, high[0], high[1], 0)
		head.pairs(9, "$HANDSEED", 5, strings.ToUpper(strconv.FormatInt(int64(rest.last+1), 16)))
	})
	head.section("CLASSES", func() {})
	if _, err := out.Write(head.Bytes()); err != nil {
		return err
	}
	_, err := out.Write(rest.Bytes())
	return err
}

func (w *dxfWriter) layer(name string) string {
	if !slices.Contains(w.used, name) {
		w.used = append(w.used, name)
	}
	return name
}

func (w *dxfWriter) start(kind, owner, layer string) {
	w.pairs(0, kind, 5, w.handle(), 330, w.named(owner), 100, "AcDbEntity")
	if owner == "*Paper_Space" {
		w.int(67, 1)
	}
	w.text(8, w.layer(layer))
}

func (w *dxfWriter) look(style Style, scale float64) {
	if style.Dash != "" {
		// patterns are stored for the building; on paper the scale of the entity undoes it
		w.pairs(6, lineType(style.Dash), 48, scale/w.drawing)
	}
	width, best := penWidth(style, scale)*100, lineWeights[0]
	for _, v := range lineWeights {
		if math.Abs(float64(v)-width) < math.Abs(float64(best)-width) {
			best = v
		}
	}
	w.int(370, best)
	if style.Color != black {
		w.int(420, int(rgb(style.Color)))
	}
}

func lineType(dash string) string { return "NOSQUARE_" + strings.ToUpper(dash) }

func (w *dxfWriter) entity(item Item, scale float64, owner string) {
	style := item.Look()
	switch x := item.(type) {
	case Path:
		w.area([]area{{x.Points}}, x.Fill, style, owner)
		if x.Stroke {
			w.start("LWPOLYLINE", owner, style.Layer)
			w.look(style, scale)
			closed := 0
			if x.Closed {
				closed = 1
			}
			w.pairs(100, "AcDbPolyline", 90, len(x.Points), 70, closed)
			for _, p := range x.Points {
				w.point(10, p[0], p[1])
			}
		}
	case Arc:
		w.area([]area{{x.points()}}, x.Fill, style, owner)
		kind := "ARC"
		if x.Full() {
			kind = "CIRCLE"
		}
		w.start(kind, owner, style.Layer)
		w.look(style, scale)
		w.text(100, "AcDbCircle")
		w.point(10, x.Center[0], x.Center[1], 0)
		w.number(40, x.Radius)
		if !x.Full() {
			w.pairs(100, "AcDbArc", 50, x.Start, 51, x.End)
		}
	case Text:
		w.start("TEXT", owner, style.Layer)
		w.look(style, scale)
		at, face := x.Origin(), "NOSQUARE"
		if x.Bold {
			face = "NOSQUARE_BOLD"
		}
		w.text(100, "AcDbText")
		w.point(10, at[0], at[1], 0)
		w.pairs(40, x.Height, 1, x.Value, 50, x.Angle, 7, face, 100, "AcDbText")
	case Hatch:
		if len(patterns[x.Pattern].families) == 0 {
			w.area(x.Areas, x.Fill, style, owner)
			return
		}
		w.start("HATCH", owner, style.Layer)
		w.look(style, scale)
		w.hatch(x.Areas, strings.ToUpper(x.Pattern), patterns[x.Pattern].families, scale)
	case Dimension:
		w.dimension(x, owner)
	}
}

// area fills polygons with a colour. White only covers lines on paper; a CAD file has no use for it.
func (w *dxfWriter) area(areas []area, color string, style Style, owner string) {
	if color == "" || color == white {
		return
	}
	w.start("HATCH", owner, style.Layer)
	w.int(420, int(rgb(color)))
	w.hatch(areas, "SOLID", nil, 1)
}

func (w *dxfWriter) hatch(areas []area, name string, families []family, scale float64) {
	solid, rings := 0, 0
	if families == nil {
		solid = 1
	}
	for _, a := range areas {
		rings += len(a)
	}
	w.text(100, "AcDbHatch")
	w.point(10, 0, 0, 0)
	w.point(210, 0, 0, 1)
	w.pairs(2, name, 70, solid, 71, 0, 91, rings)
	for _, a := range areas {
		for i, r := range a {
			flags := 2 | 1 // a polyline, the outer one
			if i > 0 {
				flags = 2 | 16
			}
			w.pairs(92, flags, 72, 0, 73, 1, 93, len(r))
			for _, p := range r {
				w.point(10, p[0], p[1])
			}
			w.int(97, 0)
		}
	}
	w.pairs(75, 0, 76, 1)
	if families != nil {
		w.pairs(52, 0.0, 41, 1.0, 77, 0, 78, len(families))
	}
	for _, f := range families {
		sin, cos := sincos(f.angle)
		n, d := p2{-sin, cos}, f.spacing*scale
		w.number(53, f.angle)
		w.pairs(43, n[0]*d*f.phase, 44, n[1]*d*f.phase, 45, n[0]*d, 46, n[1]*d)
		if f.dash[0] == 0 {
			w.int(79, 0)
		} else {
			w.pairs(79, 2, 49, f.dash[0]*scale, 49, -f.dash[1]*scale)
		}
	}
	w.int(98, 0)
}

// dimension writes a dimension a CAD program can edit. What it looks like stands in a block of its own.
func (w *dxfWriter) dimension(d Dimension, owner string) {
	name := "*D" + strconv.Itoa(len(w.blocks)+1)
	w.blocks = append(w.blocks, dimensionBlock{name, w.named(name), d})
	angle, p, q := upright(d.Angle), d.P, d.Q
	if turn := remainder(angle-d.Angle, 360); turn > 1 && turn < 359 {
		p, q = q, p // measured from left to right, otherwise the text lands below the line
	}
	sin, cos := sincos(angle)
	u := p2{cos, sin}
	end := d.Base.Add(q.Sub(d.Base).Dot(u), u)
	w.start("DIMENSION", owner, d.Style.Layer)
	w.pairs(100, "AcDbDimension", 2, name)
	w.point(10, end[0], end[1], 0)
	w.point(11, d.Label.At[0], d.Label.At[1], 0)
	w.pairs(70, 32, 71, 5, 42, math.Abs(q.Sub(p).Dot(u)), 1, "", 3, "NOSQUARE", 100, "AcDbAlignedDimension")
	w.point(13, p[0], p[1], 0)
	w.point(14, q[0], q[1], 0)
	w.pairs(50, angle, 100, "AcDbRotatedDimension")
	w.pairs(1001, "ACAD", 1000, "DSTYLE", 1002, "{", 1070, 45, 1040, d.Step/1000, 1002, "}") // its own rounding
}

func (w *dxfWriter) viewports(s *Sheet) {
	low, high := s.Drawing.bounds()
	k, middle := s.Scale(), plane.Mid(low, high)
	view := func(id int, centre p2, width, height float64, target p2, seen float64) {
		w.start("VIEWPORT", "*Paper_Space", "A-VIEWPORT")
		w.text(100, "AcDbViewport")
		w.point(10, centre[0], centre[1], 0)
		w.pairs(40, width, 41, height, 68, id, 69, id)
		w.point(12, target[0], target[1])
		w.point(13, 0, 0)
		w.point(14, 10, 10)
		w.point(15, 10, 10)
		w.point(16, 0, 0, 1)
		w.point(17, 0, 0, 0)
		w.pairs(42, 50.0, 43, 0.0, 44, 0.0, 45, seen, 50, 0.0, 51, 0.0, 72, 100, 90, 819232, 1, "", 281, 0, 71, 1, 74, 0)
		w.point(110, 0, 0, 0)
		w.point(111, 1, 0, 0)
		w.point(112, 0, 1, 0)
		w.pairs(79, 0, 146, 0.0)
	}
	paper := p2{s.Width / 2, s.Height / 2}
	view(1, paper, s.Width, s.Height, paper, s.Height) // the sheet itself
	w0, h0 := (high[0]-low[0])/k+2, (high[1]-low[1])/k+2
	view(2, s.Origin.Add(1/k, middle), w0, h0, middle, h0*k)
}

func (w *dxfWriter) table(name string, count int, rows func()) {
	w.pairs(0, "TABLE", 2, name, 5, w.named("table "+name), 330, "0", 100, "AcDbSymbolTable", 70, count)
	if name == "DIMSTYLE" {
		w.pairs(100, "AcDbDimStyleTable", 71, 0)
	}
	rows()
	w.text(0, "ENDTAB")
}

func (w *dxfWriter) record(table, class, name string) {
	code, id := 5, ""
	switch table {
	case "DIMSTYLE":
		code, id = 105, w.handle()
	case "BLOCK_RECORD":
		id = w.named(name)
	default:
		id = w.named(table + " " + name)
	}
	w.pairs(0, table, code, id, 330, w.named("table "+table), 100, "AcDbSymbolTableRecord", 100, class, 2, name)
}

func (w *dxfWriter) tables(s *Sheet) {
	low, high := s.Drawing.bounds()
	w.table("VPORT", 1, func() {
		w.record("VPORT", "AcDbViewportTableRecord", "*Active")
		w.int(70, 0)
		w.point(10, 0, 0)
		w.point(11, 1, 1)
		w.point(12, (low[0]+high[0])/2, (low[1]+high[1])/2)
		w.point(13, 0, 0)
		w.point(14, 10, 10)
		w.point(15, 10, 10)
		w.point(16, 0, 0, 1)
		w.point(17, 0, 0, 0)
		w.pairs(40, max((high[1]-low[1])*1.1, 1), 41, 1.6, 42, 50.0, 43, 0.0, 44, 0.0, 50, 0.0, 51, 0.0, 71, 0, 72, 100, 73, 1,
			74, 3, 75, 0, 76, 0, 77, 0, 78, 0)
	})
	w.table("LTYPE", 3+len(dashNames), func() {
		for _, name := range []string{"ByBlock", "ByLayer", "Continuous"} {
			w.record("LTYPE", "AcDbLinetypeTableRecord", name)
			w.pairs(70, 0, 3, "", 72, 65, 73, 0, 40, 0.0)
		}
		for _, name := range dashNames {
			w.record("LTYPE", "AcDbLinetypeTableRecord", lineType(name))
			length := 0.0
			for _, d := range dashes[name] {
				length += d * w.drawing
			}
			w.pairs(70, 0, 3, name, 72, 65, 73, len(dashes[name]), 40, length)
			for i, d := range dashes[name] {
				if i%2 == 1 {
					d = -d
				}
				w.pairs(49, d*w.drawing, 74, 0)
			}
		}
	})
	layers := append([]string{"0"}, w.used...)
	w.table("LAYER", len(layers), func() {
		for _, name := range layers {
			color := 7
			if name == "A-VIEWPORT" { // off, its frame is no part of the drawing
				color = -7
			}
			w.record("LAYER", "AcDbLayerTableRecord", name)
			w.pairs(70, 0, 62, color, 6, "Continuous", 370, -3, 390, w.named("plot style"))
		}
	})
	w.table("STYLE", 3, func() {
		for _, x := range [][2]string{{"Standard", "txt"}, {"NOSQUARE", "arialn.ttf"}, {"NOSQUARE_BOLD", "arialnb.ttf"}} {
			w.record("STYLE", "AcDbTextStyleTableRecord", x[0])
			w.pairs(70, 0, 40, 0.0, 41, 1.0, 50, 0.0, 71, 0, 42, 2.5, 3, x[1], 4, "")
		}
	})
	w.table("VIEW", 0, func() {})
	w.table("UCS", 0, func() {})
	w.table("APPID", 1, func() {
		w.record("APPID", "AcDbRegAppTableRecord", "ACAD")
		w.int(70, 0)
	})
	w.table("DIMSTYLE", 2, func() {
		w.record("DIMSTYLE", "AcDbDimStyleTableRecord", "Standard")
		w.int(70, 0)
		w.record("DIMSTYLE", "AcDbDimStyleTableRecord", "NOSQUARE")
		// measured in mm and shown in metres with three decimals, text above the line, slanted ticks
		w.pairs(70, 0, 40, w.drawing, 42, 1.5, 44, 1.2, 73, 0, 74, 0, 77, 1, 78, 0, 140, s.Drawing.textHeight(), 142, 1.0,
			144, 0.001, 147, 0.7, 174, 1, 271, 3, 278, int(s.Drawing.Numbers.Separator[0]), 340, w.named("STYLE NOSQUARE"))
	})
	w.table("BLOCK_RECORD", 2+len(w.blocks), func() {
		layouts := map[string]string{"*Model_Space": "layout Model", "*Paper_Space": "layout Layout1"}
		for _, name := range w.blockNames() {
			w.record("BLOCK_RECORD", "AcDbBlockTableRecord", name)
			layout := "0"
			if layouts[name] != "" {
				layout = w.named(layouts[name])
			}
			w.pairs(340, layout, 70, 0, 280, 1, 281, 0)
		}
	})
}

func (w *dxfWriter) blockNames() []string {
	names := []string{"*Model_Space", "*Paper_Space"}
	for _, b := range w.blocks {
		names = append(names, b.name)
	}
	return names
}

func (w *dxfWriter) blockSection() {
	for i, name := range w.blockNames() {
		flags := 0
		if i > 1 {
			flags = 1 // without a name for the reader
		}
		w.pairs(0, "BLOCK", 5, w.handle(), 330, w.named(name), 100, "AcDbEntity")
		if i == 1 {
			w.int(67, 1)
		}
		w.pairs(8, "0", 100, "AcDbBlockBegin", 2, name, 70, flags)
		w.point(10, 0, 0, 0)
		w.pairs(3, name, 1, "")
		if i > 1 {
			d := w.blocks[i-2].d
			for _, m := range d.Marks {
				w.entity(m, w.drawing, name)
			}
			w.entity(d.Label, w.drawing, name)
		}
		w.pairs(0, "ENDBLK", 5, w.handle(), 330, w.named(name), 100, "AcDbEntity", 8, "0", 100, "AcDbBlockEnd")
	}
}

func (w *dxfWriter) dictionary(id, owner string, entries ...string) {
	w.pairs(0, "DICTIONARY", 5, id, 330, owner, 100, "AcDbDictionary", 281, 1)
	for i := 0; i < len(entries); i += 2 {
		w.pairs(3, entries[i], 350, entries[i+1])
	}
}

func (w *dxfWriter) objects(s *Sheet) {
	root, groups, layouts, styles := w.named("root"), w.handle(), w.named("layouts"), w.named("plot styles")
	model, paper, normal := w.named("layout Model"), w.named("layout Layout1"), w.named("plot style")
	w.dictionary(root, "0", "ACAD_GROUP", groups, "ACAD_LAYOUT", layouts, "ACAD_PLOTSTYLENAME", styles)
	w.dictionary(groups, root)
	w.dictionary(layouts, root, "Model", model, "Layout1", paper)
	w.pairs(0, "ACDBDICTIONARYWDFLT", 5, styles, 330, root, 100, "AcDbDictionary", 281, 1, 3, "Normal", 350, normal,
		100, "AcDbDictionaryWithDefault", 340, normal)
	w.pairs(0, "ACDBPLACEHOLDER", 5, normal, 330, styles)
	low, high := s.Drawing.bounds()
	w.layout(model, "Model", "*Model_Space", 0, low, high)
	w.layout(paper, "Layout1", "*Paper_Space", 1, p2{}, p2{s.Width, s.Height})
}

func (w *dxfWriter) layout(id, name, block string, order int, low, high p2) {
	w.pairs(0, "LAYOUT", 5, id, 330, w.named("layouts"), 100, "AcDbPlotSettings", 1, "", 2, "none_device",
		4, "", 6, "", 40, 0.0, 41, 0.0, 42, 0.0, 43, 0.0)
	size, flags := p2{}, 1024 // model space
	if order > 0 {
		size, flags = high, 0
	}
	// mm, the whole layout, 1:1
	w.pairs(44, size[0], 45, size[1], 46, 0.0, 47, 0.0, 48, 0.0, 49, 0.0, 140, 0.0, 141, 0.0, 142, 1.0, 143, 1.0, 70, flags,
		72, 1, 73, 0, 74, 5, 7, "", 75, 16, 147, 1.0, 148, 0.0, 149, 0.0, 100, "AcDbLayout", 1, name, 70, 1, 71, order)
	w.point(10, low[0], low[1])
	w.point(11, high[0], high[1])
	w.point(12, 0, 0, 0)
	w.point(14, low[0], low[1], 0)
	w.point(15, high[0], high[1], 0)
	w.number(146, 0)
	w.point(13, 0, 0, 0)
	w.point(16, 1, 0, 0)
	w.point(17, 0, 1, 0)
	w.pairs(76, 0, 330, w.named(block))
}
