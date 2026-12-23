package draw

import (
	"bytes"
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write testdata/sheets.txt")

// testdata/sheets.txt holds a checksum of every sheet of the examples. The first ones were compared with those of
// the first implementation. After an intended change: go test ./draw -run Golden -update, and look at
// the sheets that `nosquare draw` writes before and after. PDF is left out: its compression may change with Go.
func TestGoldenSheets(t *testing.T) {
	path := "testdata/sheets.txt"
	stored, err := os.ReadFile(path)
	if err != nil && !*update {
		t.Fatal(err)
	}
	want := map[string]string{}
	for line := range strings.Lines(string(stored)) {
		sum, name, _ := strings.Cut(strings.TrimSpace(line), "  ")
		want[name] = sum
	}
	var list strings.Builder
	for _, example := range []struct {
		name, language string
		types, formats []string
	}{
		{"detached-house", "de", Types(), []string{"svg", "dxf"}},
		{"detached-house", "en", Types(), []string{"svg"}},
		{"terraced-house", "de", Types(), []string{"svg", "dxf"}},
		{"office", "de", []string{"plan", "section"}, []string{"svg"}},
	} {
		if testing.Short() && !*update && example.name == "office" {
			continue
		}
		m := modelOf(t, load(t, example.name), example.language, 0)
		for _, sheet := range sheets(t, m, Request{Types: example.types}) {
			for _, format := range example.formats {
				var file bytes.Buffer
				if err := sheet.Write(&file, format); err != nil {
					t.Fatal(err)
				}
				name := fmt.Sprintf("%s/%s/%s.%s", example.name, example.language, sheet.Name, format)
				sum := fmt.Sprintf("%x", sha256.Sum256(file.Bytes()))
				fmt.Fprintf(&list, "%s  %s\n", sum, name)
				if !*update && want[name] != sum {
					t.Errorf("%s has changed", name)
				}
				delete(want, name)
			}
		}
	}
	if *update {
		if err := os.WriteFile(path, []byte(list.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	for name := range want {
		if !testing.Short() || !strings.HasPrefix(name, "office/") {
			t.Errorf("%s is not drawn any more", name)
		}
	}
}
