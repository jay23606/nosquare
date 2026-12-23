package survey

import (
	"embed"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed locales/*.yaml
var localeFiles embed.FS

// Texts are the words of one language for sheets and findings.
type Texts map[string]string

var allTexts = sync.OnceValue(func() map[string]Texts {
	out := map[string]Texts{}
	for _, lang := range []string{"en", "de"} {
		data, err := localeFiles.ReadFile("locales/" + lang + ".yaml")
		t := Texts{}
		if err == nil {
			err = yaml.Unmarshal(data, &t)
		}
		if err != nil {
			panic("embedded locale " + lang + ": " + err.Error()) // a build defect, caught by every test
		}
		out[lang] = t
	}
	return out
})

// TextsFor returns the texts of a locale such as `de-DE`; unknown languages get English.
func TextsFor(locale string) Texts {
	lang, _, _ := strings.Cut(strings.ToLower(locale), "-")
	if t, ok := allTexts()[lang]; ok {
		return t
	}
	return allTexts()["en"]
}

// Get fills a text: the arguments are pairs of placeholder and value.
func (t Texts) Get(key string, pairs ...string) string {
	replace := make([]string, len(pairs))
	for i, p := range pairs {
		if i%2 == 0 {
			p = "{" + p + "}"
		}
		replace[i] = p
	}
	return strings.NewReplacer(replace...).Replace(t[key])
}
