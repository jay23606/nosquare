package survey

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// spoken text -> the values it means in mm, as JSON; a list inside a list is an ambiguity to ask about
var spoken = []struct{ text, want string }{
	{"370", "[3700]"},
	{"370 cm", "[3700]"},
	{"370,5", "[3705]"},
	{"3,70 m", "[3700]"},
	{"3.70m", "[3700]"},
	{"3705 mm", "[3705]"},
	{"196 Zentimeter", "[1960]"},
	{"12 Millimeter", "[12]"},
	{"drei Meter", "[3000]"},
	{"drei Meter zweiundvierzig", "[3420]"},
	{"drei Meter zweiundvierzig Komma fünf", "[3425]"},
	{"3 Meter 42,5", "[3425]"},
	{"3 Meter 42 Zentimeter 5 Millimeter", "[3425]"},
	{"zwei Meter fünf", "[2050]"},
	{"zwei Meter null fünf", "[2050]"},
	{"zwei Meter fünfzig", "[2500]"},
	{"ein Meter achtzig", "[1800]"},
	{"zweieinhalb Meter", "[2500]"},
	{"anderthalb Meter", "[1500]"},
	{"drei Komma vier zwei Meter", "[3420]"},
	{"drei Komma zweiundvierzig Meter", "[3420]"},
	{"dreihundertzweiundvierzig", "[3420]"},
	{"hundertsechsundneunzig Zentimeter", "[1960]"},
	{"zweiundvierzig Komma fünf Zentimeter", "[425]"},
	{"null Komma fünf", "[5]"},
	{"minus null Komma fünf", "[-5]"},
	{"drei zweiundvierzig Zentimeter", "[[3420,[30,420]]]"},
	{"370, 196, 370, 197", "[3700,1960,3700,1970]"},
	{"370 196 370", "[3700,1960,3700]"},
	{"370; 196 dann 420", "[3700,1960,4200]"},
	{"two meters forty five", "[2450]"},
	{"three hundred and forty two", "[3420]"},
	{"three point four two meters", "[3420]"},
	{"one hundred ninety six centimetres", "[1960]"},
	{"ninety six cm", "[960]"},
	{"five millimetres", "[5]"},
	{"drei zweiundvierzig fünf", "[[3425,[30,420,50]]]"},
	{"drei zweiundvierzig", "[[3420,[30,420]]]"},
	{"drei vier zwei", "[[3420,[30,40,20]]]"},
	{"one ninety six", "[[1960,[10,960]]]"},
	{"370 5", "[[3705,[3700,50]]]"},
	{"fünf", "[[50,5000]]"},
	{"3,70", "[[37,3700]]"},
	{"vier Komma neun neun", "[[49.9,4990]]"},
	// added with the port
	{"vierhundertzwölf Komma fünf", "[4125]"},
	{"zwei Meter acht Zentimeter", "[2080]"},
	{"eins zweiundneunzig", "[[1920,[10,920]]]"},
	{"two meters and ninety centimetres", "[2900]"},
	{"quer 86", "[860]"},
	{"370cm, 1,96m", "[3700,1960]"},
}

func heard(text string) any {
	result := []any{}
	for _, v := range Parse(text).Values {
		options := []any{}
		for _, c := range v.Candidates {
			if c.MM != nil {
				options = append(options, *c.MM)
				continue
			}
			list := []any{}
			for _, mm := range c.Values {
				list = append(list, mm)
			}
			options = append(options, list)
		}
		if len(options) == 1 {
			result = append(result, options[0])
		} else {
			result = append(result, options)
		}
	}
	return result
}

func TestSpokenValues(t *testing.T) {
	for _, c := range spoken {
		var want any
		if err := json.Unmarshal([]byte(c.want), &want); err != nil {
			t.Fatal(err)
		}
		if got := heard(c.text); !reflect.DeepEqual(got, want) {
			text, _ := json.Marshal(got)
			t.Errorf("%q: got %s, want %s", c.text, text, c.want)
		}
	}
}

func TestKeywordsReferencesAndRoomWords(t *testing.T) {
	result := Parse("Bad: Höhe 245, Fenster 3 Breite 120, Feld 17 370, 1-3 Diagonale 419, Balken 221")
	type row struct {
		keyword, ref string
		opening      int
		mm           float64
	}
	var got []row
	for _, v := range result.Values {
		got = append(got, row{v.Keyword, v.Ref, v.Opening, *v.Candidates[0].MM})
	}
	want := []row{{"height", "", 0, 2450}, {"width", "", 3, 1200}, {"", "17", 3, 3700}, {"diagonal", "1-3", 3, 4190},
		{"underside", "", 3, 2210}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if !slices.Equal(result.Words, []string{"bad"}) {
		t.Errorf("words %v", result.Words)
	}
}

func TestSpokenQualifiers(t *testing.T) {
	var got []string
	for _, v := range Parse("ungefähr 370, 196 bis zum Schrank, blockiert, entfällt").Values {
		got = append(got, v.Qualifier)
	}
	if want := []string{"approx", "bound", "blocked", "skip"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCells(t *testing.T) {
	for text, want := range map[string]string{
		"370": "370//", "370,5 cm": "370.5/cm/", "3,70m": "3.7/m/", "~ 196": "196//approx", "ca. 196": "196//approx",
		"370 b": "370//bound", "> 370": "370//bound", "370 möbel": "370//bound", "370 mm": "370/mm/", "−5": "-5//",
		"b": "//blocked", "x": "//skip", "blockiert": "//blocked", "abc": "?", "~": "?", "": "?", "3 4": "?",
	} {
		cell, ok := ParseCell(text)
		got := "?"
		if ok {
			number := ""
			if cell.Number != nil {
				b, _ := json.Marshal(*cell.Number)
				number = string(b)
			}
			got = number + "/" + cell.Unit + "/" + cell.Qualifier
		}
		if got != want {
			t.Errorf("%q: got %s, want %s", text, got, want)
		}
	}
}

func FuzzParse(f *testing.F) {
	for _, c := range spoken {
		f.Add(c.text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		Parse(text)
		ParseCell(text)
	})
}
