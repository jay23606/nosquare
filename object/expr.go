package object

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/layer87-labs/nosquare/fault"
)

const (
	maxExpression = 200 // characters
	maxDepth      = 20  // brackets in brackets
)

// Expr is a number or arithmetic with parameters: + - * / and brackets. The empty one is 0.
type Expr string

// UnmarshalJSON accepts a number or text.
func (e *Expr) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) == nil {
		*e = Expr(text)
		return nil
	}
	*e = Expr(data)
	return nil
}

// values are the parameters of one object by name.
type values map[string]float64

type reader struct {
	text   string
	at     int
	depth  int
	values values
}

func (r *reader) fail(format string, args ...any) error {
	return fault.New(fault.Schema, r.text, format, args...)
}

func (e Expr) eval(v values) (float64, error) {
	if e == "" {
		return 0, nil
	}
	if len(e) > maxExpression {
		return 0, fault.New(fault.Limit, string(e[:20]), "an expression may have %d characters", maxExpression)
	}
	r := &reader{text: string(e), values: v}
	result, err := r.sum()
	if err == nil && r.peek() != 0 {
		err = r.fail("cannot read this from character %d on", r.at+1)
	}
	if err == nil && (math.IsNaN(result) || math.Abs(result) > MaxExtent) {
		err = r.fail("gives %g, only up to %g is possible", result, float64(MaxExtent))
	}
	return result, err
}

// peek returns the next character that is not a space, 0 at the end.
func (r *reader) peek() byte {
	for r.at < len(r.text) && r.text[r.at] == ' ' {
		r.at++
	}
	if r.at == len(r.text) {
		return 0
	}
	return r.text[r.at]
}

func (r *reader) sum() (float64, error) {
	left, err := r.product()
	for err == nil {
		op := r.peek()
		if op != '+' && op != '-' {
			break
		}
		r.at++
		var right float64
		if right, err = r.product(); op == '-' {
			right = -right
		}
		left += right
	}
	return left, err
}

func (r *reader) product() (float64, error) {
	left, err := r.factor()
	for err == nil {
		op := r.peek()
		if op != '*' && op != '/' {
			break
		}
		r.at++
		var right float64
		if right, err = r.factor(); err != nil {
			break
		}
		switch {
		case op == '*':
			left *= right
		case right == 0:
			err = r.fail("divides by zero")
		default:
			left /= right
		}
	}
	return left, err
}

func (r *reader) factor() (float64, error) {
	if r.depth++; r.depth > maxDepth {
		return 0, r.fail("too many brackets")
	}
	defer func() { r.depth-- }()
	switch c := r.peek(); {
	case c == '-':
		r.at++
		value, err := r.factor()
		return -value, err
	case c == '(':
		r.at++
		value, err := r.sum()
		if err == nil && r.peek() != ')' {
			err = r.fail("a bracket is not closed")
		}
		r.at++
		return value, err
	default:
		start := r.at
		for r.at < len(r.text) && (wordByte(r.text[r.at]) || r.text[r.at] == '.') {
			r.at++
		}
		word := r.text[start:r.at]
		if value, ok := r.values[word]; ok {
			return value, nil
		}
		if word != "" && strings.Trim(word, "0123456789.") == "" {
			if value, err := strconv.ParseFloat(word, 64); err == nil {
				return value, nil
			}
		}
		if word == "" {
			return 0, r.fail("cannot read this from character %d on", start+1)
		}
		return 0, r.fail("%q is neither a number nor a parameter", word)
	}
}

func wordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z'
}
