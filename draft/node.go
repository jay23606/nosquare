package draft

import (
	"slices"

	"github.com/layer87-labs/nosquare/canon"
)

// object builds a map node from alternating keys and values; a nil value leaves its key out.
func object(pairs ...any) *canon.Node {
	n := &canon.Node{Kind: canon.Map}
	for i := 0; i < len(pairs); i += 2 {
		if pairs[i+1] == nil {
			continue
		}
		n.Set(pairs[i].(string), value(pairs[i+1]))
	}
	return n
}

func value(v any) *canon.Node {
	switch x := v.(type) {
	case *canon.Node:
		return x
	case string:
		return canon.NewString(x)
	case float64:
		return canon.NewNumber(x)
	case bool:
		text := "false"
		if x {
			text = "true"
		}
		return &canon.Node{Kind: canon.Bool, Text: text}
	case []string:
		items := make([]*canon.Node, len(x))
		for i, s := range x {
			items[i] = canon.NewString(s)
		}
		return list(items...)
	case []float64:
		items := make([]*canon.Node, len(x))
		for i, f := range x {
			items[i] = canon.NewNumber(f)
		}
		return list(items...)
	case []*canon.Node:
		return list(x...)
	}
	panic("draft: unsupported value")
}

func list(items ...*canon.Node) *canon.Node {
	return &canon.Node{Kind: canon.List, Items: append([]*canon.Node{}, items...)}
}

func items(n *canon.Node) []*canon.Node {
	if n == nil {
		return nil
	}
	return n.Items
}

func text(n *canon.Node, keys ...string) string {
	for _, k := range keys {
		if n == nil {
			return ""
		}
		n = n.Get(k)
	}
	if n == nil {
		return ""
	}
	return n.Text
}

// merge puts new objects in the place of what an older revision has written; what a person added to them, or beside
// them, stays.
func merge(old, fresh []*canon.Node, drafted func(*canon.Node) bool) *canon.Node {
	byID := map[string]*canon.Node{}
	for _, n := range fresh {
		byID[text(n, "id")] = n
	}
	out := list()
	known := map[string]bool{}
	for _, o := range old {
		id := text(o, "id")
		known[id] = true
		if n := byID[id]; n != nil {
			out.Items = append(out.Items, deep(o, n))
		} else if !drafted(o) {
			out.Items = append(out.Items, o)
		}
	}
	for _, n := range fresh {
		if !known[text(n, "id")] {
			out.Items = append(out.Items, n)
		}
	}
	return out
}

// deep lays fresh over old, key by key.
func deep(old, fresh *canon.Node) *canon.Node {
	out := *old
	out.Keys, out.Items = slices.Clone(old.Keys), slices.Clone(old.Items)
	for i, k := range fresh.Keys {
		v := fresh.Items[i]
		if before := out.Get(k); before != nil && before.Kind == canon.Map && v.Kind == canon.Map {
			v = deep(before, v)
		}
		out.Set(k, v)
	}
	return &out
}
