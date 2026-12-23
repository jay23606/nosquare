package advice_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/layer87-labs/nosquare/advice"
	"github.com/layer87-labs/nosquare/internal/houses"
)

func next(t *testing.T, h *houses.House, count int) []advice.Measure {
	t.Helper()
	b, r := h.Derive()
	found, err := advice.Next(t.Context(), b, r, count)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func keys(measures []advice.Measure) []string {
	var result []string
	for _, m := range measures {
		result = append(result, m.Key)
	}
	return result
}

func TestABuildingKnownFromPlansOnlyAlwaysGetsANextMeasurement(t *testing.T) {
	h := houses.Example(t, "office")
	_, r := h.Derive()
	for id, s := range r.Report.Quality.Storeys {
		if s.Grade != "view" {
			t.Errorf("%s is %s", id, s.Grade)
		}
	}
	found := next(t, h, 3)
	if len(found) != 3 {
		t.Fatalf("%v", found)
	}
	for _, m := range found {
		if !strings.HasPrefix(m.Key, "distance|") || m.Gain == nil {
			t.Errorf("%+v", m)
		}
	}
}

func TestBlockedValuesAreNotAskedForAgain(t *testing.T) {
	h := houses.Example(t, "terraced-house")
	first := next(t, h, 1)[0]
	ends := strings.Split(first.Key, "|")
	h.Add(houses.Row{"kind": "skip", "label": first.Key, "note": "blocked", "from": ends[1], "to": ends[2]})
	if again := keys(next(t, h, 5)); slices.Contains(again, first.Key) {
		t.Errorf("%s again: %v", first.Key, again)
	}
}

func TestOneHeightThenTheDiagonalOfARoom(t *testing.T) {
	found := next(t, houses.Open(t, "../geometry/testdata/room-without-diagonal"), 2)
	if len(found) != 2 || found[0].What != "height at p-a4 (A)" || found[1].What != "distance p-a3 to p-a1 (A)" ||
		*found[1].Gain < 10 {
		t.Errorf("%+v", found)
	}
}

func TestTheNextMeasurementIsDescribedInTheLanguageOfTheBuilding(t *testing.T) {
	h := houses.Open(t, "../geometry/testdata/room-without-diagonal")
	h.Edit("nosquare.yaml", `locale: "en"`, `locale: "de"`)
	found := next(t, h, 2)
	if len(found) != 2 || found[0].What != "Höhe bei p-a4 (A)" || found[1].What != "Abstand p-a3 bis p-a1 (A)" {
		t.Errorf("%+v", found)
	}
}
