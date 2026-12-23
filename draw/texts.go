package draw

import (
	"embed"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

//go:embed locales/*.yaml
var localeFiles embed.FS

// texts are the words on the drawings in one language.
type texts struct {
	word        map[string]string
	disciplines map[string]string
	patterns    map[string]string
	facing      []string // of the elevations, clockwise from north
}

// Languages the drawings can be written in.
func Languages() []string { return []string{"de", "en"} }

var allTexts = sync.OnceValue(func() map[string]*texts {
	result := map[string]*texts{}
	for _, language := range Languages() {
		var file struct {
			Disciplines map[string]string `yaml:"disciplines"`
			Patterns    map[string]string `yaml:"patterns"`
			Facing      []string          `yaml:"facing"`
			Words       map[string]string `yaml:",inline"`
		}
		data, err := localeFiles.ReadFile("locales/" + language + ".yaml")
		if err == nil {
			err = yaml.Unmarshal(data, &file)
		}
		if err != nil {
			panic("embedded locale " + language + ": " + err.Error()) // a build defect, caught by every test
		}
		result[language] = &texts{file.Words, file.Disciplines, file.Patterns, file.Facing}
	}
	return result
})

// language is the wanted one, or English when there are no texts for it.
func language(wanted string) string {
	if slices.Contains(Languages(), wanted) {
		return wanted
	}
	return "en"
}

// fill puts values into a text: pairs of placeholder and value.
func (t *texts) fill(key string, pairs ...string) string {
	for i := 0; i < len(pairs); i += 2 {
		pairs[i] = "{" + pairs[i] + "}"
	}
	return strings.NewReplacer(pairs...).Replace(t.word[key])
}
