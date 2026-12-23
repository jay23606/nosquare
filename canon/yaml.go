package canon

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/layer87-labs/nosquare/fault"
)

const (
	yamlWidth = 120
	maxDepth  = 64
	maxKey    = 128 // YAML itself ends at 1024 written characters, and each may take an escape of six
)

var (
	plainKey    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:/-]*$`)
	coreNumber  = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][-+]?[0-9]+)?$`)
	yamlErrLine = regexp.MustCompile(`line (\d+): ?`)
)

// ParseYAML reads the strict subset used by nosquare: the core types of YAML 1.2, so that `on`, `no` and dates stay
// text, one document, no anchors, aliases or tags, and no key twice.
func ParseYAML(data []byte, place string) (node *Node, err error) {
	// the YAML library reports some malformed input by a panic of its own
	defer func() {
		if r := recover(); r != nil {
			node, err = nil, fault.New(fault.Parse, place, "%v", r)
		}
	}()
	if !utf8.Valid(data) {
		return nil, fault.New(fault.Parse, place, "is not UTF-8")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var document yaml.Node
	if err := decoder.Decode(&document); errors.Is(err, io.EOF) {
		return &Node{}, nil
	} else if err != nil {
		return nil, yamlError(err, place)
	}
	if err := decoder.Decode(new(yaml.Node)); err == nil {
		return nil, fault.New(fault.Parse, place, "more than one document in the file")
	} else if !errors.Is(err, io.EOF) {
		return nil, yamlError(err, place)
	}
	root, err := convert(document.Content[0], place, 0)
	if err != nil {
		return nil, err
	}
	root.addComment(document.HeadComment, "", document.FootComment)
	return root, nil
}

func yamlError(err error, place string) error {
	message := strings.TrimPrefix(err.Error(), "yaml: ")
	if m := yamlErrLine.FindStringSubmatch(message); m != nil {
		place += ":" + m[1]
		message = strings.Replace(message, m[0], "", 1)
	}
	return fault.New(fault.Parse, place, "%s", message)
}

func convert(n *yaml.Node, place string, depth int) (*Node, error) {
	here := place + ":" + strconv.Itoa(n.Line)
	switch {
	case depth > maxDepth:
		return nil, fault.New(fault.Limit, here, "nested deeper than %d levels", maxDepth)
	case n.Kind == yaml.AliasNode || n.Anchor != "":
		return nil, fault.New(fault.Parse, here, "anchors and aliases are not allowed")
	case n.Style&yaml.TaggedStyle != 0:
		return nil, fault.New(fault.Parse, here, "tags are not allowed")
	}
	result := &Node{}
	result.addComment(n.HeadComment, n.LineComment, n.FootComment)
	switch n.Kind {
	case yaml.ScalarNode:
		if err := result.setScalar(n); err != nil {
			return nil, fault.New(fault.Parse, here, "%s", err.Error())
		}
	case yaml.SequenceNode:
		result.Kind = List
		for _, child := range n.Content {
			item, err := convert(child, place, depth+1)
			if err != nil {
				return nil, err
			}
			result.Items = append(result.Items, item)
		}
	case yaml.MappingNode:
		result.Kind = Map
		seen := make(map[string]bool, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, value := n.Content[i], n.Content[i+1]
			keyPlace := place + ":" + strconv.Itoa(key.Line)
			if key.Kind != yaml.ScalarNode || key.Anchor != "" || key.Style&yaml.TaggedStyle != 0 {
				return nil, fault.New(fault.Parse, keyPlace, "a key has to be plain text")
			}
			if utf8.RuneCountInString(key.Value) > maxKey {
				return nil, fault.New(fault.Limit, keyPlace, "key is longer than %d characters", maxKey)
			}
			if seen[key.Value] {
				return nil, fault.New(fault.Parse, keyPlace, "duplicate key %q", key.Value)
			}
			seen[key.Value] = true
			item, err := convert(value, place, depth+1)
			if err != nil {
				return nil, err
			}
			item.addComment(key.HeadComment, key.LineComment, key.FootComment)
			result.Keys = append(result.Keys, key.Value)
			result.Items = append(result.Items, item)
		}
	default:
		return nil, fault.New(fault.Parse, here, "unexpected content")
	}
	return result, nil
}

func (n *Node) setScalar(source *yaml.Node) error {
	text := source.Value
	if source.Style != 0 {
		n.Kind, n.Text = String, text
		return nil
	}
	switch text {
	case "", "~", "null":
		n.Kind = Null
	case "true", "false":
		n.Kind, n.Text = Bool, text
	default:
		if !coreNumber.MatchString(text) {
			n.Kind, n.Text = String, text
			return nil
		}
		number, err := canonicalNumber(text)
		if err != nil {
			return err
		}
		n.Kind, n.Text = Number, number
	}
	return nil
}

func (n *Node) addComment(head, line, foot string) {
	if head == "" && line == "" && foot == "" {
		return
	}
	if n.Comment == nil {
		n.Comment = &Comment{}
	}
	join := func(a, b string) string {
		if a == "" || b == "" {
			return a + b
		}
		return a + "\n" + b
	}
	n.Comment.Head = join(head, n.Comment.Head)
	n.Comment.Line = join(line, n.Comment.Line)
	n.Comment.Foot = join(n.Comment.Foot, foot)
}

// YAML writes a mapping in block style, except that a value that fits on its line is written in flow style.
func (n *Node) YAML() []byte { return n.yaml(true) }

// YAMLWithoutComments is the form that goes into the hash of a building: a comment does not move geometry.
func (n *Node) YAMLWithoutComments() []byte { return n.yaml(false) }

func (n *Node) yaml(comments bool) []byte {
	w := yamlWriter{comments: comments}
	if n.Kind != Map || len(n.Items) == 0 {
		w.emit("", n, 0, false)
		return w.out
	}
	if comments && n.Comment != nil && n.Comment.Head != "" {
		w.comment(n.Comment.Head, "")
		w.out = append(w.out, '\n')
	}
	for i, item := range n.Items {
		w.emit(string(appendKey(nil, n.Keys[i]))+": ", item, 2, item.Kind == List)
	}
	if comments && n.Comment != nil && n.Comment.Foot != "" {
		w.out = append(w.out, '\n')
		w.comment(n.Comment.Foot, "")
	}
	return w.out
}

type yamlWriter struct {
	out      []byte
	comments bool
}

func (w *yamlWriter) emit(prefix string, value *Node, indent int, top bool) {
	own := &Comment{}
	if w.comments && value.Comment != nil {
		own = value.Comment
	}
	margin := prefix[:len(prefix)-len(strings.TrimLeft(prefix, " "))]
	w.comment(own.Head, margin)
	w.value(prefix, value, own.Line, indent, top)
	w.comment(own.Foot, margin)
}

func (w *yamlWriter) value(prefix string, value *Node, comment string, indent int, top bool) {
	scalar := len(value.Items) == 0
	if scalar || !top && !(w.comments && value.commentInside()) {
		limit := yamlWidth - utf8.RuneCountInString(prefix)
		if flow, fits := value.flow(limit, yamlStyle); fits || scalar {
			w.line(prefix+string(flow), comment)
			return
		}
	}
	pad := strings.Repeat(" ", indent)
	if value.Kind == List {
		w.line(strings.TrimRight(prefix, " "), comment)
		for _, item := range value.Items {
			w.emit(pad+"- ", item, indent+2, false)
		}
		return
	}
	lead := prefix
	if !strings.HasSuffix(prefix, "- ") || comment != "" {
		w.line(strings.TrimRight(prefix, " "), comment)
		lead = pad
	}
	for i, item := range value.Items {
		key := lead + string(appendKey(nil, value.Keys[i])) + ": "
		if i == 0 && lead != pad && w.comments && item.Comment != nil && item.Comment.Head != "" {
			// a comment cannot stand between the dash and the first key
			w.comment(item.Comment.Head, pad[:max(len(pad)-2, 0)])
			first := *item
			first.Comment = &Comment{Line: item.Comment.Line, Foot: item.Comment.Foot}
			item = &first
		}
		w.emit(key, item, indent+2, false)
		lead = pad
	}
}

func (w *yamlWriter) line(text, comment string) {
	w.out = append(w.out, text...)
	if comment != "" {
		w.out = append(w.out, ' ')
		w.out = append(w.out, strings.ReplaceAll(comment, "\n", " ")...)
	}
	w.out = append(w.out, '\n')
}

func (w *yamlWriter) comment(text, margin string) {
	if text == "" {
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		if line != "" {
			w.out = append(w.out, margin...)
			w.out = append(w.out, line...)
		}
		w.out = append(w.out, '\n')
	}
}

func (n *Node) commentInside() bool {
	for _, item := range n.Items {
		if item.Comment != nil || item.commentInside() {
			return true
		}
	}
	return false
}

type style uint8

const (
	jsonStyle style = iota
	yamlStyle
)

// flow writes the value on one line; it gives up when that takes more than limit characters.
func (n *Node) flow(limit int, s style) ([]byte, bool) {
	if len(n.Items) > 0 && 3*len(n.Items) > limit { // every item takes three characters or more
		return nil, false
	}
	out := n.appendFlow(nil, s)
	return out, utf8.RuneCount(out) <= limit
}

func (n *Node) appendFlow(dst []byte, s style) []byte {
	switch n.Kind {
	case Null:
		return append(dst, "null"...)
	case Bool, Number:
		return append(dst, n.Text...)
	case String:
		return appendString(dst, n.Text, s)
	}
	brackets := "[]"
	if n.Kind == Map {
		brackets = "{}"
	}
	dst = append(dst, brackets[0])
	for i, item := range n.Items {
		if i > 0 {
			dst = append(dst, ", "...)
		}
		if n.Kind == Map {
			if s == yamlStyle {
				dst = appendKey(dst, n.Keys[i])
			} else {
				dst = appendString(dst, n.Keys[i], s)
			}
			dst = append(dst, ": "...)
		}
		dst = item.appendFlow(dst, s)
	}
	return append(dst, brackets[1])
}

func appendKey(dst []byte, key string) []byte {
	if plainKey.MatchString(key) {
		return append(dst, key...)
	}
	return appendString(dst, key, yamlStyle)
}

func appendString(dst []byte, s string, style style) []byte {
	dst = append(dst, '"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			dst = append(dst, '\\', byte(r))
		case r == '\n':
			dst = append(dst, `\n`...)
		case r == '\r':
			dst = append(dst, `\r`...)
		case r == '\t':
			dst = append(dst, `\t`...)
		case r == '\f':
			dst = append(dst, `\f`...)
		case r == '\b':
			dst = append(dst, `\b`...)
		case r < 0x20 || style == yamlStyle && notReadableInYAML(r):
			dst = fmt.Appendf(dst, `\u%04x`, r)
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return append(dst, '"')
}

// notReadableInYAML names the characters that a YAML reader refuses or takes for a line break.
func notReadableInYAML(r rune) bool {
	return r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == 0xfffe || r == 0xffff
}
