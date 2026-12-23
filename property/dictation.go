package property

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/internal/i18n"
	"github.com/layer87-labs/nosquare/registry"
)

const maxDictation = 20_000

// Proposal is what a sentence says about properties. It is to be read back, then set.
type Proposal struct {
	Values   []Setting `json:"values"` // without a target
	Targets  []string  `json:"targets"`
	Question string    `json:"question,omitempty"`

	ask i18n.Text
}

// Ask returns the question in a language.
func (p *Proposal) Ask(lang string) string {
	if p.ask.Format == "" {
		return ""
	}
	return p.ask.In(lang)
}

var (
	kindWords = []struct{ kind, words string }{
		{"core:roof_window", `dachfenstern?|roof windows?|skylights?`},
		{"core:window", `(?:holz|kunststoff|alu|küchen|bad|wohnzimmer|keller)?fenstern?|windows?`},
		{"core:door", `(?:haus|innen|zimmer|glas|stahl|holz|schiebe|keller|terrassen|balkon)?tür(?:en)?|doors?`},
		{"core:stair", `treppen?|stairs?|staircase`},
		{"wall", `wand|wände|walls?`},
	}
	manyWords = regexp.MustCompile(`(?:^|[^\p{L}])(?:alle[nrs]?|jede[snrm]?|beiden?|sämtliche[nr]?|all|every|each|both)(?:[^\p{L}]|$)`)
	between   = `\s*(?::|=|ist|is|sind|are|aus|of)?\s*`
)

// phrase finds words that stand on their own.
func phrase(text, words string) int {
	for from := 0; ; {
		i := strings.Index(text[from:], words)
		if i < 0 {
			return -1
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(words):])
		if !unicode.IsLetter(before) && !unicode.IsLetter(after) && !unicode.IsDigit(after) {
			return i
		}
		from = i + len(words)
	}
}

// Parse recognises known properties in a sentence such as "all windows in the kitchen are triple glazed". It returns
// nil when there are none, or when figures are left over: then the text is about measures.
func Parse(text string, r *registry.Registry, b *building.Building) *Proposal {
	said := strings.ToLower(norm.NFC.String(text[:min(len(text), maxDictation)]))
	rest := said
	type hit struct {
		words   string
		setting Setting
	}
	var hits []hit
	for _, p := range r.Properties() {
		names := []string{p.Names["de"], p.Names["en"]}
		for _, c := range p.Choices {
			for _, w := range c.Words {
				hits = append(hits, hit{strings.ToLower(w), Setting{Key: p.Key, Value: c.Value}})
			}
			for _, n := range names {
				for _, v := range c.Names {
					for _, link := range []string{" ", ": ", " ist ", " is ", " aus "} {
						hits = append(hits, hit{strings.ToLower(n + link + v), Setting{Key: p.Key, Value: c.Value}})
					}
				}
			}
		}
		if p.Kind == "yes_no" {
			for _, w := range p.Words {
				hits = append(hits, hit{"no " + w, Setting{Key: p.Key, Value: false}}, hit{"kein " + w, Setting{Key: p.Key, Value: false}},
					hit{"ohne " + w, Setting{Key: p.Key, Value: false}}, hit{w, Setting{Key: p.Key, Value: true}})
			}
		}
	}
	// the longest words first: "without shutters" before "shutters"
	slices.SortStableFunc(hits, func(a, b hit) int { return cmp.Compare(len(b.words), len(a.words)) })
	result := &Proposal{}
	set := map[string]bool{}
	for _, h := range hits {
		i := phrase(rest, h.words)
		if i < 0 || set[h.setting.Key] {
			continue
		}
		set[h.setting.Key] = true
		result.Values = append(result.Values, h.setting)
		rest = rest[:i] + "\n" + rest[i+len(h.words):]
	}
	for _, p := range r.Properties() {
		for _, w := range p.Words {
			if p.Kind != "number" || set[p.Key] {
				continue
			}
			i := phrase(rest, w)
			if i < 0 {
				continue
			}
			m := figure.FindStringSubmatchIndex(rest[i+len(w):])
			if m == nil {
				continue
			}
			value, err := Read(r, p.Key, rest[i+len(w):][m[2]:m[3]])
			if err != nil {
				continue
			}
			set[p.Key] = true
			result.Values = append(result.Values, Setting{Key: p.Key, Value: value})
			rest = rest[:i] + "\n" + rest[i+len(w)+m[1]:]
		}
	}
	if len(result.Values) == 0 || strings.ContainsAny(rest, "0123456789") {
		return nil
	}
	if b != nil {
		result.find(said, r, b)
	}
	result.Question = result.Ask("en")
	return result
}

var figure = regexp.MustCompile(`^` + between + `(\d+(?:[.,]\d+)?)`)

// find looks for the objects a sentence is about.
func (p *Proposal) find(said string, r *registry.Registry, b *building.Building) {
	kind := ""
	for _, k := range kindWords {
		if regexp.MustCompile(`(?:^|[^\p{L}])(?:` + k.words + `)(?:[^\p{L}]|$)`).MatchString(said) {
			kind = k.kind
			break
		}
	}
	objects := Objects(b)
	places := map[string]bool{} // rooms and storeys that are named
	mark := func(id string, n building.Named) {
		names := []string{}
		if n.Name != nil {
			names = append(names, *n.Name)
		}
		for _, name := range n.Names {
			names = append(names, name)
		}
		for _, name := range names {
			if name != "" && phrase(said, strings.ToLower(norm.NFC.String(name))) >= 0 {
				places[id] = true
			}
		}
	}
	for _, s := range b.Storeys {
		mark(s.ID, s.Named)
		for _, room := range s.Rooms {
			mark(room.ID, room.Named)
		}
	}
	roomNamed := slices.ContainsFunc(objects, func(o Object) bool { return o.Category == "room" && places[o.ID] })
	var found []Object
	for _, o := range objects {
		if kind != "" && o.Kind != kind && o.Category != kind {
			continue
		}
		if kind == "" && !slices.ContainsFunc(p.Values, func(s Setting) bool {
			known, _ := r.Property(s.Key)
			return slices.Contains(known.For, o.Kind)
		}) {
			continue
		}
		if o.Name != "" && phrase(said, strings.ToLower(o.Name)) >= 0 {
			found = []Object{o}
			break
		}
		here := len(places) == 0 || slices.ContainsFunc(o.Rooms, func(id string) bool { return places[id] }) ||
			!roomNamed && places[o.Storey]
		if here {
			found = append(found, o)
		}
	}
	for _, o := range found {
		p.Targets = append(p.Targets, o.ID)
	}
	switch {
	case len(found) == 0:
		p.ask = i18n.M("Which object is meant? Please name the room and whether it is a window, door, stair or wall.")
	case len(found) > 1 && !manyWords.MatchString(said):
		p.ask = i18n.M("All %d of them, or only one: %s?", len(found), strings.Join(p.Targets[:min(len(found), 8)], ", "))
	}
}
