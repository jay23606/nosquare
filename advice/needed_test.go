package advice_test

import (
	"context"
	"io"
	"testing"

	"github.com/layer87-labs/nosquare/advice"
	"github.com/layer87-labs/nosquare/storage"
	"github.com/layer87-labs/nosquare/survey"
)

func TestNoTextOnAnyExampleSheetCoversAnother(t *testing.T) {
	for _, name := range []string{"detached-house", "terraced-house", "office"} {
		store, err := storage.OpenDir("../examples/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		c, err := survey.Open(context.Background(), store)
		if err != nil {
			t.Fatal(err)
		}
		// a few rooms of the large office are enough to lay out a sheet, and planning all 118 takes long
		var rooms map[string]bool
		if name == "office" {
			rooms = map[string]bool{}
			for _, r := range c.Rooms()[:8] {
				rooms[r.ID] = true
			}
		}
		needed, after, err := advice.Needed(context.Background(), c, rooms)
		if err != nil {
			t.Fatal(err)
		}
		for kind, options := range map[string]survey.Options{
			"full":    {Priority: 3},
			"missing": {MissingOnly: true, Needed: needed, After: after},
		} {
			for _, locale := range []string{"de", "en"} {
				selection, err := c.Select(options)
				if err != nil {
					t.Fatal(err)
				}
				sheet, err := c.WriteSheet(io.Discard, selection, locale, "2026-01-02")
				if err != nil {
					t.Fatal(err)
				}
				for _, clash := range sheet.Clashes {
					t.Errorf("%s %s %s: %s", name, kind, locale, clash)
				}
			}
		}
	}
}
