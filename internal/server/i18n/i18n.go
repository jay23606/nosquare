// Package i18n holds every text the server shows or sends, in German and English.
package i18n

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed de.json en.json
var files embed.FS

// Languages the server speaks. The first one is the fallback.
var Languages = []string{"en", "de"}

var catalogue = load()

func load() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, language := range Languages {
		data, err := files.ReadFile(language + ".json")
		if err != nil {
			panic(err)
		}
		texts := map[string]string{}
		if err := json.Unmarshal(data, &texts); err != nil {
			panic(language + ".json: " + err.Error())
		}
		all[language] = texts
	}
	return all
}

// T returns a text. Pairs replace placeholders: T("en", "greeting", "name", "Ada") fills in {name}.
func T(language, key string, pairs ...string) string {
	text, ok := Lookup(language, key)
	if !ok {
		return key
	}
	if len(pairs) == 0 {
		return text
	}
	replacements := make([]string, 0, len(pairs))
	for i := 0; i+1 < len(pairs); i += 2 {
		replacements = append(replacements, "{"+pairs[i]+"}", pairs[i+1])
	}
	return strings.NewReplacer(replacements...).Replace(text)
}

// Lookup tells whether there is a text at all.
func Lookup(language, key string) (string, bool) {
	text, ok := catalogue[Known(language)][key]
	return text, ok
}

// Known returns the language itself if there are texts for it, else the fallback.
func Known(language string) string {
	if _, ok := catalogue[language]; ok {
		return language
	}
	return Languages[0]
}

// Match picks a language from an Accept-Language header. The header lists the preferred one first in every browser,
// so the weights are not needed.
func Match(header string) string {
	for part := range strings.SplitSeq(header, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		base, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if _, ok := catalogue[base]; ok {
			return base
		}
	}
	return Languages[0]
}
