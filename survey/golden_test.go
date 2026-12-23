package survey

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/layer87-labs/nosquare/storage"
)

// The fields of the three examples (key and kind). Those of the terraced house and the office are as the
// first implementation listed them; the detached house has since gained members that implementation could not
// read, its list is the old one plus the added checks (bow, second thickness, extra diagonals). Priorities are not
// compared: of two diagonals of equal length either may be the one that determines the shape.
func TestFieldsOfTheExamples(t *testing.T) {
	for _, name := range []string{"detached-house", "terraced-house", "office"} {
		t.Run(name, func(t *testing.T) {
			if name == "office" && testing.Short() {
				t.Skip("large")
			}
			store, err := storage.OpenDir("../examples/" + name)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = store.Close() }()
			c, err := Open(context.Background(), store)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for key, i := range c.Items {
				got = append(got, key+" "+i.Group)
			}
			slices.Sort(got)
			data, err := os.ReadFile("testdata/" + name + ".items")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Split(strings.TrimSpace(string(data)), "\n")
			slices.Sort(want)
			for _, line := range want {
				if _, found := slices.BinarySearch(got, line); !found {
					t.Error("missing:", line)
				}
			}
			for _, line := range got {
				if _, found := slices.BinarySearch(want, line); !found {
					t.Error("new:", line)
				}
			}
		})
	}
}
