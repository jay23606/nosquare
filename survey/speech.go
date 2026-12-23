package survey

// Dictation to a proposal for read-back. Nothing is written and nothing ambiguous is decided here. A value is a
// list of candidates in mm: exactly one means understood, several mean ask.

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// MaxDictation is the longest text one call reads, in bytes.
const MaxDictation = 64 << 10

var spokenUnits = map[string]string{
	"m": "m", "meter": "m", "metern": "m", "meters": "m", "metre": "m", "metres": "m",
	"cm": "cm", "zentimeter": "cm", "zentimetern": "cm", "centimeter": "cm", "centimeters": "cm",
	"centimetre": "cm", "centimetres": "cm",
	"mm": "mm", "millimeter": "mm", "millimetern": "mm", "millimeters": "mm", "millimetre": "mm",
	"millimetres": "mm", "milli": "mm",
}

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

var (
	decimalWords = wordSet("komma point comma")
	approxWords  = wordSet("ungefähr etwa circa ca about approximately approx roughly knapp gut")
	fillWords    = wordSet("ist sind is are bei at of the der die das dann then und and wert value mit hat nochmal " +
		"also okay ok so äh ähm")
)

// keywords in the order in which they are looked up.
var keywords = []struct {
	name  string
	words map[string]bool
}{
	{"height", wordSet("höhe hoehe height raumhöhe deckenhöhe")},
	{"underside", wordSet("balken beam unterzug uk")},
	{"diagonal", wordSet("diagonale diagonalen diagonal diagonals")},
	{"cross", wordSet("quer crosswise")},
	{"width", wordSet("breite breit width wide")},
	{"sill", wordSet("brüstung bruestung sill brüstungshöhe")},
	{"thickness", wordSet("wanddicke wandstärke laibung thickness wand wall")},
	{"depth", wordSet("tief tiefe deep depth")},
	{"window", wordSet("fenster window")},
	{"door", wordSet("tür tuer door")},
	{"opening", wordSet("öffnung opening durchgang passage")},
	{"field", wordSet("feld field nummer number no nr")},
	{"skip", wordSet("übersprungen skip skipped entfällt fehlt weglassen fällt")},
	{"blocked", wordSet("blockiert blocked verstellt zugestellt")},
	{"bound", wordSet("möbel schrank furniture cupboard regal sofa schränke")},
}

func keywordOf(token string) string {
	for _, k := range keywords {
		if k.words[token] {
			return k.name
		}
	}
	return ""
}

// Candidate is one reading of what was said. MM is nil when the numbers may be separate values.
type Candidate struct {
	MM      *float64  `json:"mm"`
	Values  []float64 `json:"values_mm,omitempty"`
	Reading string    `json:"reading"`
}

// Value is one value heard, with what was said around it.
type Value struct {
	Heard       string      `json:"heard"`
	Candidates  []Candidate `json:"candidates"`
	Keyword     string      `json:"keyword,omitempty"` // height, width, ... said in front of it
	Ref         string      `json:"ref,omitempty"`     // `17` for field 17, `1-3` for corners
	Opening     int         `json:"opening,omitempty"`
	OpeningKind string      `json:"opening_kind,omitempty"`
	Qualifier   string      `json:"qualifier,omitempty"` // approx, bound, blocked, skip
	UnitSaid    bool        `json:"unit_said,omitempty"`
}

// Dictation is what was understood.
type Dictation struct {
	Values []Value
	Words  []string // words that are not numbers or keywords: room names
}

func round1(v float64) float64 {
	r := math.Round(v*10) / 10
	if r == 0 {
		return 0
	}
	return r
}

func one(mm float64, reading string) Candidate {
	v := round1(mm)
	return Candidate{MM: &v, Reading: reading}
}

func many(values []float64) Candidate {
	out := make([]float64, len(values))
	for i, v := range values {
		out[i] = round1(v)
	}
	return Candidate{Values: out, Reading: strconv.Itoa(len(out)) + " separate values"}
}

type part struct{ text, unit string }

// joinDecimals joins `42 komma 5` into one number.
func joinDecimals(parts []part) []part {
	var out []part
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if p.text == "," && len(out) > 0 && i+1 < len(parts) {
			digits, unit := parts[i+1].text, parts[i+1].unit
			for i+2 < len(parts) && unit == "" && len(parts[i+2].text) == 1 {
				digits += parts[i+2].text // "drei Komma vier zwei Meter"
				unit = parts[i+2].unit
				i++
			}
			head := out[len(out)-1]
			if unit == "" {
				unit = head.unit
			}
			out[len(out)-1] = part{head.text + "." + digits, unit}
			i++
			continue
		}
		out = append(out, p)
	}
	return out
}

// interpret turns numbers with their units, as spoken in one breath, into values: the candidates of each.
func interpret(parts []part) [][]Candidate {
	if len(parts) == 0 {
		return nil
	}
	numbers := make([]float64, len(parts))
	said := false
	for i, p := range parts {
		numbers[i], _ = strconv.ParseFloat(strings.ReplaceAll(p.text, ",", "."), 64)
		said = said || p.unit != ""
	}
	if said {
		return withUnits(parts, numbers)
	}
	texts := func(i int) string { return parts[i].text }
	hasDot := func(i int) bool { return strings.Contains(parts[i].text, ".") }
	if len(parts) == 1 {
		n, text := numbers[0], texts(0)
		_, decimals, isDecimal := strings.Cut(text, ".")
		if n < 10 && (!isDecimal || len(decimals) > 1) {
			return [][]Candidate{{one(n*10, text+" cm"), one(n*1000, text+" m")}}
		}
		return [][]Candidate{{one(n*10, text+" cm")}}
	}
	large := true
	for _, n := range numbers {
		large = large && n >= 100
	}
	if large {
		var out [][]Candidate
		for _, p := range parts {
			out = append(out, interpret([]part{p})...)
		}
		return out
	}
	scaled := make([]float64, len(numbers))
	for i, n := range numbers {
		scaled[i] = n * 10
	}
	separate := many(scaled)
	whole := numbers[0] > 0 && numbers[0] < 10 && !hasDot(0) && numbers[1] < 100
	switch {
	case whole && len(parts) == 2:
		mm := numbers[0]*1000 + numbers[1]*10
		return [][]Candidate{{one(mm, texts(0)+" m "+texts(1)+" cm"), separate}}
	case whole && len(parts) == 3 && numbers[2] < 10 && !hasDot(1) && !hasDot(2):
		if numbers[1] < 10 { // digit by digit: "drei vier zwei"
			mm := (numbers[0]*100 + numbers[1]*10 + numbers[2]) * 10
			return [][]Candidate{{one(mm, texts(0)+texts(1)+texts(2)+" cm"), separate}}
		}
		mm := numbers[0]*1000 + numbers[1]*10 + numbers[2]
		return [][]Candidate{{one(mm, texts(0)+" m "+texts(1)+","+texts(2)+" cm"), separate}}
	case len(parts) == 2 && numbers[0] == 1 && numbers[1] < 100: // "one ninety six"
		return [][]Candidate{{one(1000+numbers[1]*10, "1"+texts(1)+" cm"), separate}}
	case numbers[0] >= 30 && len(parts) == 2 && numbers[1] < 10: // "370 5"
		return [][]Candidate{{one(numbers[0]*10+numbers[1], texts(0)+","+texts(1)+" cm"), separate}}
	}
	return [][]Candidate{{separate}}
}

func withUnits(parts []part, numbers []float64) [][]Candidate {
	var groups [][]Candidate
	factor := map[string]float64{"mm": 1, "cm": 10, "m": 1000}
	for i := 0; i < len(parts); i++ {
		n, p := numbers[i], parts[i]
		switch p.unit {
		case "m":
			mm, reading, whole := n*1000, p.text+" m", !strings.Contains(p.text, ".")
			if i+2 < len(parts) && parts[i+1] == (part{"0", ""}) && numbers[i+2] < 10 {
				i++ // "zwei Meter null fünf": the zero only marks five centimetres
			}
			if whole && i+1 < len(parts) && (parts[i+1].unit == "" || parts[i+1].unit == "cm") && numbers[i+1] < 100 {
				mm, reading = mm+numbers[i+1]*10, reading+" "+parts[i+1].text+" cm"
				i++
				if i+1 < len(parts) && parts[i+1].unit == "mm" {
					mm, reading = mm+numbers[i+1], reading+" "+parts[i+1].text+" mm"
					i++
				}
			}
			groups = append(groups, []Candidate{one(mm, reading)})
		case "cm":
			mm, reading := n*10, p.text+" cm"
			if i+1 < len(parts) && parts[i+1].unit == "mm" {
				mm, reading = mm+numbers[i+1], reading+" "+parts[i+1].text+" mm"
				i++
			}
			groups = append(groups, []Candidate{one(mm, reading)})
		case "mm":
			groups = append(groups, []Candidate{one(n, p.text+" mm")})
		default: // bare numbers before the first unit
			j := i
			for j < len(parts) && parts[j].unit == "" {
				j++
			}
			if j < len(parts) && (parts[j].unit == "cm" || parts[j].unit == "mm") && j-i == 1 && n < 10 && numbers[j] < 100 {
				second := numbers[j] * factor[parts[j].unit] // "drei zweiundvierzig Zentimeter"
				groups = append(groups, []Candidate{
					one(n*1000+second, p.text+" m "+parts[j].text+" "+parts[j].unit), many([]float64{n * 10, second}),
				})
				i = j
			} else {
				groups = append(groups, interpret(parts[i:j])...)
				i = j - 1
			}
		}
	}
	return groups
}

var (
	numberWord  = regexp.MustCompile(`^\d+(?:[.,]\d+)?$`)
	tokenWord   = regexp.MustCompile(`\d+(?:[.,]\d+)?|\p{L}+(?:-\p{L}+)*|[-–:/]`)
	gluedUnit   = regexp.MustCompile(`(\d)\s*(m|cm|mm)([^\p{L}\p{N}]|$)`)
	digitsOnly  = regexp.MustCompile(`^\d+$`)
	tokensLimit = 8000
)

func tokenize(text string) []string {
	var out []string
	for _, t := range wordsToNumbers(tokenWord.FindAllString(strings.ToLower(text), tokensLimit)) {
		if stem, ok := strings.CutSuffix(t, "einhalb"); ok {
			if stem == "" {
				stem = "ein"
			}
			if n := wordsToNumbers([]string{stem})[0]; digitsOnly.MatchString(n) {
				out = append(out, n+".5")
				continue
			}
		}
		if t == "anderthalb" {
			t = "1.5"
		}
		out = append(out, t)
	}
	return out
}

// pieces cuts a dictation where the speaker paused: punctuation followed by a space, and "dann"/"then".
func pieces(text string) []string {
	var out []string
	start := 0
	cut := func(end, next int) {
		out = append(out, text[start:end])
		start = next
	}
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		next := i + size
		switch {
		case r == ';' || r == '\n' || r == '!' || r == '?':
			cut(i, next)
		case r == ',' || r == '.':
			if after, _ := utf8.DecodeRuneInString(text[next:]); next == len(text) || unicode.IsSpace(after) {
				cut(i, next)
			}
		case unicode.IsLetter(r):
			j := i
			for j < len(text) {
				l, n := utf8.DecodeRuneInString(text[j:])
				if !unicode.IsLetter(l) {
					break
				}
				j += n
			}
			if w := strings.ToLower(text[i:j]); w == "dann" || w == "then" {
				cut(i, j)
			}
			next = j
		}
		i = next
	}
	cut(len(text), len(text))
	return out
}

type speechState struct {
	keyword, ref, openingKind, qualifier string
	opening                              int
}

// Parse reads a dictation. Text beyond MaxDictation is ignored.
func Parse(text string) Dictation {
	text = norm.NFC.String(strings.ToValidUTF8(text[:min(len(text), MaxDictation)], " "))
	text = gluedUnit.ReplaceAllString(text, "$1 $2$3")
	result := Dictation{}
	state := speechState{}
	for _, piece := range pieces(text) {
		if strings.TrimSpace(piece) != "" {
			parsePiece(tokenize(piece), &state, &result)
		}
	}
	return result
}

func parsePiece(tokens []string, state *speechState, result *Dictation) {
	var parts []part
	var heard []string
	sign := 1.0

	value := func(said string, candidates []Candidate, unit bool) {
		result.Values = append(result.Values, Value{
			Heard: said, Candidates: candidates, Keyword: state.keyword, Ref: state.ref, Opening: state.opening,
			OpeningKind: state.openingKind, Qualifier: state.qualifier, UnitSaid: unit,
		})
		state.keyword, state.ref, state.qualifier = "", "", ""
	}
	flush := func() {
		said := false
		for _, p := range parts {
			said = said || p.unit != ""
		}
		for _, candidates := range interpret(joinDecimals(parts)) {
			for i := range candidates {
				if c := &candidates[i]; sign < 0 && c.MM != nil {
					*c.MM, c.Reading = -*c.MM, "-"+c.Reading
				}
			}
			value(strings.Join(heard, " "), candidates, said)
		}
		parts, heard, sign = nil, nil, 1
	}

	at := func(i int) string {
		if i < len(tokens) {
			return tokens[i]
		}
		return ""
	}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		number := numberWord.MatchString(t)
		keyword := keywordOf(t)
		following := at(i + 1)
		switch {
		case number && (following == "-" || following == "–") && digitsOnly.MatchString(at(i+2)) && len(t) < 3:
			flush()
			state.ref = t + "-" + at(i+2)
			i += 2
		case number && following == ":":
			flush()
			state.ref = t
			i++
		case t == "m" && digitsOnly.MatchString(following) && len(parts) == 0: // "M17"
			flush()
			state.ref = following
			i++
		case number:
			parts = append(parts, part{text: strings.ReplaceAll(t, ",", ".")})
			heard = append(heard, t)
		case spokenUnits[t] != "" && len(parts) > 0:
			parts[len(parts)-1].unit = spokenUnits[t]
			heard = append(heard, t)
		case decimalWords[t] && len(parts) > 0:
			parts = append(parts, part{text: ","})
			heard = append(heard, "komma")
		case t == "minus":
			flush()
			sign = -1
		case approxWords[t]:
			flush()
			state.qualifier = "approx"
		case keyword == "skip" || keyword == "blocked":
			flush()
			state.qualifier = keyword
			value(t, []Candidate{}, false)
			flush()
			return
		case keyword == "bound":
			if len(parts) > 0 {
				state.qualifier = "bound"
			} else if len(result.Values) > 0 {
				result.Values[len(result.Values)-1].Qualifier = "bound"
			}
		case keyword == "field" && digitsOnly.MatchString(following):
			flush()
			state.ref = following
			i++
		case keyword == "window" || keyword == "door" || keyword == "opening":
			flush()
			state.openingKind, state.opening = keyword, 0
			if digitsOnly.MatchString(following) {
				if n, err := strconv.Atoi(following); err == nil && n < 10000 {
					state.opening = n
					i++
				}
			}
		case keyword != "":
			flush()
			state.keyword = keyword
			if (keyword == "height" || keyword == "underside") && digitsOnly.MatchString(following) &&
				len(following) == 1 && i+2 < len(tokens) {
				state.ref = following // "Höhe 2 245": height at corner 2
				i++
			}
		case !fillWords[t] && isWord(t):
			flush()
			result.Words = append(result.Words, t)
		}
	}
	flush()
}

func isWord(t string) bool {
	for _, r := range t {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return t != ""
}
