package survey

import (
	"maps"
	"regexp"
	"slices"
	"testing"
)

func TestEveryTextExistsInAllLanguagesWithTheSamePlaceholders(t *testing.T) {
	placeholder := regexp.MustCompile(`\{\w+\}`)
	places := func(text string) []string {
		return slices.Sorted(slices.Values(placeholder.FindAllString(text, -1)))
	}
	english := allTexts()["en"]
	for lang, texts := range allTexts() {
		if got, want := slices.Sorted(maps.Keys(texts)), slices.Sorted(maps.Keys(english)); !slices.Equal(got, want) {
			t.Errorf("%s has other keys", lang)
		}
		for key, text := range texts {
			if !slices.Equal(places(text), places(english[key])) {
				t.Errorf("%s: %s has other placeholders", lang, key)
			}
		}
	}
}
