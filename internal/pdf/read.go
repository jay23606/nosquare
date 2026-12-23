package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The reader takes files from anybody. It does not follow the cross reference table, which viewers write in many
// ways, but reads every object in the order of the file, so that the last definition wins, as incremental updates
// mean it. Everything is bounded.
const (
	maxFile      = 32 << 20
	maxObjects   = 200_000
	maxInflated  = 64 << 20 // all compressed streams together
	maxDepth     = 40
	maxFields    = 20_000
	maxValueSize = 8 << 10
)

// ErrNotPDF and ErrEncrypted are what a caller can tell the user apart.
var (
	ErrNotPDF    = errors.New("not a PDF file")
	ErrEncrypted = errors.New("the PDF is encrypted")
	ErrTooLarge  = errors.New("the PDF is larger than the limits")
)

// Contents is what a returned file holds.
type Contents struct {
	Fields   map[string]string // every text field, empty ones included
	Keywords string
	Ink      bool // hand-drawn or typed annotations on a page
	Pages    int
}

type (
	name    string
	ref     int
	dict    map[name]any
	array   []any
	str     []byte
	keyword string
	stream  struct {
		dict dict
		data []byte
	}
)

type reader struct {
	data     []byte
	pos      int
	objects  map[int]any
	trailer  dict
	inflated int
}

var objectStart = regexp.MustCompile(`(\d{1,10})[\x00\t\n\f\r ]+\d{1,5}[\x00\t\n\f\r ]+obj\b|\btrailer\b`)

// Read returns the field values of a file.
func Read(data []byte) (result *Contents, err error) {
	if len(data) > maxFile {
		return nil, ErrTooLarge
	}
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
		return nil, ErrNotPDF
	}
	r := &reader{data: data, objects: map[int]any{}, trailer: dict{}}
	if err := r.scan(); err != nil {
		return nil, err
	}
	if r.trailer["Encrypt"] != nil {
		return nil, ErrEncrypted
	}
	return r.contents()
}

func (r *reader) scan() error {
	for r.pos < len(r.data) {
		m := objectStart.FindSubmatchIndex(r.data[r.pos:])
		if m == nil {
			return nil
		}
		start, end := r.pos+m[0], r.pos+m[1]
		r.pos = end
		if m[2] < 0 { // trailer
			if d, ok := r.value(0).(dict); ok {
				r.merge(d)
			}
			continue
		}
		number, err := strconv.Atoi(string(r.data[start : start+m[3]-m[2]]))
		if err != nil {
			continue
		}
		if len(r.objects) >= maxObjects {
			return ErrTooLarge
		}
		value := r.value(0)
		if d, ok := value.(dict); ok {
			if body, ok := r.streamBody(d); ok {
				value = stream{d, body}
				switch d["Type"] {
				case name("ObjStm"):
					if err := r.objectStream(d, body); err != nil {
						return err
					}
				case name("XRef"):
					r.merge(d)
				}
			}
		}
		r.objects[number] = value
	}
	return nil
}

func (r *reader) merge(d dict) {
	for _, key := range []name{"Root", "Info", "Encrypt"} {
		if v, ok := d[key]; ok {
			r.trailer[key] = v
		}
	}
}

// streamBody returns the raw bytes after a stream keyword.
func (r *reader) streamBody(d dict) ([]byte, bool) {
	r.space()
	if !bytes.HasPrefix(r.data[r.pos:], []byte("stream")) {
		return nil, false
	}
	r.pos += len("stream")
	if r.pos < len(r.data) && r.data[r.pos] == '\r' {
		r.pos++
	}
	if r.pos < len(r.data) && r.data[r.pos] == '\n' {
		r.pos++
	}
	start := r.pos
	if n, ok := d["Length"].(float64); ok && n >= 0 && n <= float64(len(r.data)-start) {
		after := r.data[start+int(n):]
		if bytes.HasPrefix(bytes.TrimLeft(after[:min(len(after), 32)], "\r\n \t"), []byte("endstream")) {
			r.pos = start + int(n)
			return r.data[start:r.pos], true
		}
	}
	n := bytes.Index(r.data[start:], []byte("endstream"))
	if n < 0 {
		n = len(r.data) - start
	}
	r.pos = start + n
	return bytes.TrimRight(r.data[start:r.pos], "\r\n"), true
}

// decode undoes the filter of a stream; only Flate is understood.
func (r *reader) decode(d dict, data []byte) ([]byte, error) {
	filter := d["Filter"]
	if list, ok := filter.(array); ok && len(list) == 1 {
		filter = list[0]
	}
	switch filter {
	case nil:
		return data, nil
	case name("FlateDecode"):
	default:
		return nil, fmt.Errorf("unsupported filter %v", filter)
	}
	z, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(z, int64(maxInflated-r.inflated)+1))
	r.inflated += len(out)
	if r.inflated > maxInflated {
		return nil, ErrTooLarge
	}
	// a damaged end is common and the objects before it are still good
	if err != nil && len(out) == 0 {
		return nil, err
	}
	return out, nil
}

func (r *reader) objectStream(d dict, raw []byte) error {
	data, err := r.decode(d, raw)
	if errors.Is(err, ErrTooLarge) {
		return err
	} else if err != nil {
		return nil
	}
	count, _ := d["N"].(float64)
	first, _ := d["First"].(float64)
	if count <= 0 || count > maxObjects || first < 0 || first > float64(len(data)) {
		return nil
	}
	head := &reader{data: data[:int(first)]}
	for range int(count) {
		number, ok1 := head.value(0).(float64)
		offset, ok2 := head.value(0).(float64)
		if !ok1 || !ok2 || offset < 0 || offset >= float64(len(data))-first || number < 0 {
			return nil
		}
		if len(r.objects) >= maxObjects {
			return ErrTooLarge
		}
		body := &reader{data: data, pos: int(first) + int(offset)}
		r.objects[int(number)] = body.value(0)
	}
	return nil
}

func isSpace(c byte) bool {
	return c == 0 || c == '\t' || c == '\n' || c == '\f' || c == '\r' || c == ' '
}

func isDelimiter(c byte) bool { return strings.IndexByte("()<>[]{}/%", c) >= 0 }

func (r *reader) space() {
	for r.pos < len(r.data) {
		switch {
		case isSpace(r.data[r.pos]):
			r.pos++
		case r.data[r.pos] == '%':
			for r.pos < len(r.data) && r.data[r.pos] != '\n' && r.data[r.pos] != '\r' {
				r.pos++
			}
		default:
			return
		}
	}
}

func (r *reader) word() string {
	start := r.pos
	for r.pos < len(r.data) && !isSpace(r.data[r.pos]) && !isDelimiter(r.data[r.pos]) {
		r.pos++
	}
	return string(r.data[start:r.pos])
}

// value reads one object; what it cannot read becomes nil, and it always moves forward.
func (r *reader) value(depth int) any {
	r.space()
	if r.pos >= len(r.data) || depth > maxDepth {
		r.pos = len(r.data)
		return nil
	}
	switch c := r.data[r.pos]; {
	case c == '/':
		r.pos++
		return name(unescapeName(r.word()))
	case c == '(':
		return r.literalString()
	case c == '<' && r.pos+1 < len(r.data) && r.data[r.pos+1] == '<':
		r.pos += 2
		d := dict{}
		for {
			r.space()
			if r.pos >= len(r.data) || r.data[r.pos] == '>' {
				r.pos = min(r.pos+2, len(r.data))
				return d
			}
			key, ok := r.value(depth + 1).(name)
			if !ok {
				continue
			}
			d[key] = r.value(depth + 1)
		}
	case c == '<':
		return r.hexString()
	case c == '[':
		r.pos++
		list := array{}
		for {
			r.space()
			if r.pos >= len(r.data) || r.data[r.pos] == ']' {
				r.pos = min(r.pos+1, len(r.data))
				return list
			}
			list = append(list, r.value(depth+1))
		}
	case isDelimiter(c):
		r.pos++
		return nil
	}
	word := r.word()
	if word == "" {
		r.pos++
		return nil
	}
	number, err := strconv.ParseFloat(word, 64)
	if err != nil {
		switch word {
		case "true":
			return true
		case "false":
			return false
		case "null":
			return nil
		}
		return keyword(word)
	}
	// "12 0 R" is a reference
	save := r.pos
	r.space()
	if _, err := strconv.Atoi(r.word()); err == nil {
		r.space()
		if r.word() == "R" && number >= 0 && number < 1<<31 {
			return ref(number)
		}
	}
	r.pos = save
	return number
}

func unescapeName(s string) string {
	if !strings.Contains(s, "#") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '#' && i+2 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (r *reader) literalString() str {
	r.pos++
	out := str{}
	for open := 1; r.pos < len(r.data); r.pos++ {
		c := r.data[r.pos]
		switch c {
		case '(':
			open++
		case ')':
			if open--; open == 0 {
				r.pos++
				return out
			}
		case '\r': // an end of line is always a line feed
			if r.pos+1 < len(r.data) && r.data[r.pos+1] == '\n' {
				r.pos++
			}
			c = '\n'
		case '\\':
			r.pos++
			if r.pos >= len(r.data) {
				return out
			}
			switch c = r.data[r.pos]; c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r', '\n': // continued line
				if c == '\r' && r.pos+1 < len(r.data) && r.data[r.pos+1] == '\n' {
					r.pos++
				}
				continue
			default:
				if c >= '0' && c <= '7' {
					v := int(c - '0')
					for range 2 {
						if r.pos+1 < len(r.data) && r.data[r.pos+1] >= '0' && r.data[r.pos+1] <= '7' {
							r.pos++
							v = v*8 + int(r.data[r.pos]-'0')
						}
					}
					c = byte(v)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

func (r *reader) hexString() str {
	r.pos++
	var digits []byte
	for ; r.pos < len(r.data) && r.data[r.pos] != '>'; r.pos++ {
		if c := r.data[r.pos]; !isSpace(c) {
			digits = append(digits, c)
		}
	}
	r.pos = min(r.pos+1, len(r.data))
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	out := make(str, 0, len(digits)/2)
	for i := 0; i < len(digits); i += 2 {
		v, err := strconv.ParseUint(string(digits[i:i+2]), 16, 8)
		if err != nil {
			return out
		}
		out = append(out, byte(v))
	}
	return out
}

func (r *reader) resolve(v any) any {
	for range maxDepth {
		n, ok := v.(ref)
		if !ok {
			return v
		}
		v = r.objects[int(n)]
	}
	return nil
}

func (r *reader) dict(v any) dict {
	switch d := r.resolve(v).(type) {
	case dict:
		return d
	case stream:
		return d.dict
	}
	return nil
}

func (r *reader) array(v any) array {
	a, _ := r.resolve(v).(array)
	return a
}

// text decodes a text string or a text stream.
func (r *reader) text(v any) (string, bool) {
	var raw []byte
	switch t := r.resolve(v).(type) {
	case str:
		raw = t
	case stream:
		data, err := r.decode(t.dict, t.data)
		if err != nil {
			return "", false
		}
		raw = data
	default:
		return "", false
	}
	raw = raw[:min(len(raw), maxValueSize)]
	switch {
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}), bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		units := make([]uint16, 0, len(raw)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			hi, lo := raw[i], raw[i+1]
			if raw[0] == 0xff {
				hi, lo = lo, hi
			}
			units = append(units, uint16(hi)<<8|uint16(lo))
		}
		return string(utf16.Decode(units)), true
	case bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}):
		return strings.ToValidUTF8(string(raw[3:]), "?"), true
	}
	out := make([]rune, 0, len(raw))
	for _, c := range raw {
		out = append(out, pdfDoc(c))
	}
	return string(out), true
}

// pdfDocHigh is PDFDocEncoding from 0x80 to 0xA0, where it differs from Latin-1.
var pdfDocHigh = []rune("•†‡…—–ƒ⁄‹›−‰„“”‘’‚™ﬁﬂŁŒŠŸŽıłœšž?€")

func pdfDoc(c byte) rune {
	if c >= 0x80 && int(c-0x80) < len(pdfDocHigh) {
		return pdfDocHigh[c-0x80]
	}
	return rune(c)
}

var markup = regexp.MustCompile(`<[^>]*>`)

func (r *reader) contents() (*Contents, error) {
	root := r.dict(r.trailer["Root"])
	if root == nil {
		return nil, fmt.Errorf("%w: no document catalog", ErrNotPDF)
	}
	out := &Contents{Fields: map[string]string{}}
	if info := r.dict(r.trailer["Info"]); info != nil {
		out.Keywords, _ = r.text(info["Keywords"])
	}
	seen := map[ref]bool{}
	var walk func(list array, prefix string, inherited dict, depth int) error
	walk = func(list array, prefix string, inherited dict, depth int) error {
		for _, item := range list {
			if n, ok := item.(ref); ok {
				if seen[n] {
					continue
				}
				seen[n] = true
			}
			field := r.dict(item)
			if field == nil || depth > maxDepth {
				continue
			}
			partial, named := r.text(field["T"])
			full := prefix
			if named {
				if full != "" {
					full += "."
				}
				full += partial
			}
			merged := dict{}
			for _, key := range []name{"FT", "V", "RV"} {
				merged[key] = inherited[key]
				if v, ok := field[key]; ok {
					merged[key] = v
				}
			}
			kids := r.array(field["Kids"])
			if err := walk(kids, full, merged, depth+1); err != nil {
				return err
			}
			// a kid without a name is a widget of this field, not a field of its own
			if !named || merged["FT"] != name("Tx") || r.hasNamedKid(kids) {
				continue
			}
			if len(out.Fields) >= maxFields {
				return ErrTooLarge
			}
			value, ok := r.text(merged["V"])
			if !ok || value == "" {
				if rich, found := r.text(merged["RV"]); found {
					value = markup.ReplaceAllString(rich, "")
				}
			}
			out.Fields[full] = strings.TrimSpace(strings.ReplaceAll(value, "\r", "\n"))
		}
		return nil
	}
	if form := r.dict(root["AcroForm"]); form != nil {
		if err := walk(r.array(form["Fields"]), "", dict{}, 0); err != nil {
			return nil, err
		}
	}
	r.pages(r.dict(root["Pages"]), out, seen, 0)
	return out, nil
}

func (r *reader) hasNamedKid(kids array) bool {
	for _, k := range kids {
		if d := r.dict(k); d != nil && d["T"] != nil {
			return true
		}
	}
	return false
}

var inkKinds = map[name]bool{
	"Ink": true, "FreeText": true, "Stamp": true, "Line": true, "Square": true, "Circle": true, "PolyLine": true,
	"Polygon": true, "Highlight": true,
}

func (r *reader) pages(node dict, out *Contents, seen map[ref]bool, depth int) {
	if node == nil || depth > maxDepth || out.Pages > maxFields {
		return
	}
	if kids := r.array(node["Kids"]); kids != nil {
		for _, k := range kids {
			if n, ok := k.(ref); ok {
				if seen[n] {
					continue
				}
				seen[n] = true
			}
			r.pages(r.dict(k), out, seen, depth+1)
		}
		return
	}
	out.Pages++
	for _, a := range r.array(node["Annots"]) {
		if d := r.dict(a); d != nil {
			if kind, ok := d["Subtype"].(name); ok && inkKinds[kind] {
				out.Ink = true
			}
		}
	}
}
