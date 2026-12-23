package survey

import (
	"strconv"
	"strings"
)

// Number words, German and English. Only what people say when they read a tape measure.
var (
	germanUnits = map[string]int{
		"null": 0, "ein": 1, "eins": 1, "eine": 1, "einen": 1, "zwei": 2, "zwo": 2, "drei": 3, "vier": 4, "fünf": 5,
		"fuenf": 5, "sechs": 6, "sieben": 7, "acht": 8, "neun": 9, "zehn": 10, "elf": 11, "zwölf": 12, "zwoelf": 12,
		"dreizehn": 13, "vierzehn": 14, "fünfzehn": 15, "sechzehn": 16, "siebzehn": 17, "achtzehn": 18, "neunzehn": 19,
	}
	germanTens = map[string]int{
		"zwanzig": 20, "dreißig": 30, "dreissig": 30, "vierzig": 40, "fünfzig": 50, "sechzig": 60, "siebzig": 70,
		"achtzig": 80, "neunzig": 90,
	}
	englishUnits = map[string]int{
		"zero": 0, "oh": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
		"nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16,
		"seventeen": 17, "eighteen": 18, "nineteen": 19,
	}
	englishTens = map[string]int{
		"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
	}
)

// maxWord keeps the recursion over compound words short.
const maxWord = 80

// german reads a compound number word: `dreihundertzweiundvierzig` is 342.
func german(word string) (int, bool) {
	if v, ok := germanUnits[word]; ok {
		return v, true
	}
	if v, ok := germanTens[word]; ok {
		return v, true
	}
	if len(word) > maxWord {
		return 0, false
	}
	for _, scale := range []struct {
		name   string
		factor int
	}{{"tausend", 1000}, {"hundert", 100}} {
		head, tail, found := strings.Cut(word, scale.name)
		if !found {
			continue
		}
		high, low, ok := 1, 0, true
		if head != "" {
			high, ok = german(head)
		}
		if ok && tail != "" {
			low, ok = german(strings.TrimPrefix(tail, "und"))
		}
		if !ok {
			return 0, false
		}
		return high*scale.factor + low, true
	}
	unit, ten, found := strings.Cut(word, "und")
	u, isUnit := germanUnits[unit]
	t, isTen := germanTens[ten]
	if found && isUnit && u < 10 && isTen {
		return t + u, true
	}
	return 0, false
}

// wordsToNumbers replaces number words by digits, joining English multi-word numbers.
func wordsToNumbers(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); i++ {
		if v, ok := german(strings.ReplaceAll(tokens[i], "-", "")); ok {
			out = append(out, strconv.Itoa(v))
		} else if v, used := english(tokens[i:]); used > 0 {
			out = append(out, strconv.Itoa(v))
			i += used - 1
		} else {
			out = append(out, tokens[i])
		}
	}
	return out
}

// small reads a number below 100 and says how many tokens it used.
func small(tokens []string) (int, int) {
	if len(tokens) == 0 {
		return 0, 0
	}
	first := tokens[0]
	if ten, unit, found := strings.Cut(first, "-"); found {
		t, isTen := englishTens[ten]
		u, isUnit := englishUnits[unit]
		if isTen && isUnit {
			return t + u, 1
		}
	}
	if t, ok := englishTens[first]; ok {
		if len(tokens) > 1 {
			if u := englishUnits[tokens[1]]; u > 0 && u < 10 {
				return t + u, 2
			}
		}
		return t, 1
	}
	if u, ok := englishUnits[first]; ok {
		return u, 1
	}
	return 0, 0
}

func english(tokens []string) (int, int) {
	at := func(i int) string {
		if i < len(tokens) {
			return tokens[i]
		}
		return ""
	}
	value, used := small(tokens)
	if used == 0 && at(0) == "a" && at(1) == "hundred" {
		value, used = 1, 1
	}
	if used > 0 && at(used) == "hundred" {
		value, used = value*100, used+1
		skip := 0
		if at(used) == "and" {
			skip = 1
		}
		if used+skip < len(tokens) {
			if rest, more := small(tokens[used+skip:]); more > 0 {
				value, used = value+rest, used+skip+more
			}
		}
	}
	return value, used
}
