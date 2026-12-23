// Package furniture puts free objects into the rooms of a building and changes them. It writes the model and the
// observations with the measures; package object builds the shapes.
package furniture

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/fault"
	"github.com/layer87-labs/nosquare/object"
	"github.com/layer87-labs/nosquare/observation"
)

const modelPath = "model/elements/furniture.yaml"

// Measure is a value with the information whether it is only estimated.
type Measure struct {
	Value     float64
	Estimated bool
}

var length = regexp.MustCompile(`^(~?)(-?\d{1,6}(?:[.,]\d{1,4})?)\s*(mm|cm|m|)$`)

// ParseMeasure reads 2400 (mm), 240cm or 2.4m; a ~ in front marks an estimate.
func ParseMeasure(text string) (Measure, error) {
	m := length.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return Measure{}, fault.New(fault.Usage, text, "not a length like 2400, 240cm or ~2.4m")
	}
	value, err := strconv.ParseFloat(strings.Replace(m[2], ",", ".", 1), 64)
	if err != nil {
		return Measure{}, fault.Wrap(fault.Usage, text, err)
	}
	return Measure{math.Round(value*map[string]float64{"mm": 1, "": 1, "cm": 10, "m": 1000}[m[3]]*10) / 10, m[1] != ""}, nil
}

// Origin says where measures come from.
type Origin struct{ Source, Evidence, By, Date string }

// Change is what is wanted of an object; nil and empty fields keep what is there.
type Change struct {
	Name   string
	Room   string
	Edge   []string // corners of the wall, as in the ring of the room
	Anchor string   // the corner from which the distance counts
	Along  *Measure // from the anchor to the near side, or to the middle when Middle is set
	Middle bool
	Out    *Measure // from the wall to the back
	Above  *Measure // from the floor to the bottom
	Turn   *float64
	Mirror *bool
	Colors map[string]string
	Params map[string]Measure
	Note   string
	Origin Origin
}

// Add puts an object made from a template into a room and returns its id.
func Add(ctx context.Context, store building.Store, b *building.Building, template string, c Change) (string, error) {
	t := b.Template(template)
	if t == nil {
		return "", fault.New(fault.Ref, template, "there is no such template; nosquare object list shows them")
	}
	if c.Room == "" || len(c.Edge) != 2 {
		return "", fault.New(fault.Usage, "", "an object needs a room and a wall")
	}
	if c.Mirror == nil && t.Object.Corner != "" && c.Along != nil && c.Along.Value == 0 {
		// seen from the front the ring of the room runs from right to left
		c.Mirror = pointer((t.Object.Corner == "left") == (c.Anchor == c.Edge[0]))
	}
	id := free(b, "e-"+template)
	entry := &canon.Node{Kind: canon.Map}
	entry.Set("id", canon.NewString(id))
	entry.Set("type", canon.NewString(t.Object.Type))
	entry.Set("object", canon.NewString(template))
	if c.Along == nil {
		return "", fault.New(fault.Usage, "", "an object needs its distance from a corner")
	}
	if c.Out == nil {
		c.Out = &Measure{Estimated: c.Along.Estimated}
	}
	if c.Above == nil {
		c.Above = &Measure{Estimated: c.Along.Estimated}
	}
	if err := apply(entry, b, t, c); err != nil {
		return "", err
	}
	root := &canon.Node{Kind: canon.Map}
	for _, f := range b.Files {
		if f.Path == modelPath {
			copied, err := canon.ParseYAML(f.Root.YAML(), f.Path)
			if err != nil {
				return "", err
			}
			root = copied
		}
	}
	if root.Get("elements") == nil {
		root.Set("elements", &canon.Node{Kind: canon.List})
	}
	elements := root.Get("elements")
	elements.Items = append(elements.Items, entry)
	return id, commit(ctx, store, b, modelPath, root, rows(b, id, c), c.Origin.Date)
}

// Set changes an object that is there.
func Set(ctx context.Context, store building.Store, b *building.Building, id string, c Change) error {
	e, path, root, entry, err := find(b, id)
	if err == nil && e.Object == "" {
		err = fault.New(fault.Ref, id, "there is no object with this id")
	}
	if err != nil {
		return err
	}
	if err := apply(entry, b, b.Template(e.Object), c); err != nil {
		return err
	}
	return commit(ctx, store, b, path, root, rows(b, id, c), c.Origin.Date)
}

// Remove marks an object or any other element as gone. Its measures stay in the observations.
func Remove(ctx context.Context, store building.Store, b *building.Building, id string) error {
	_, path, root, entry, err := find(b, id)
	if err != nil {
		return err
	}
	entry.Set("state", canon.NewString(string(building.Removed)))
	return commit(ctx, store, b, path, root, nil, "")
}

func pointer[T any](value T) *T { return &value }

func free(b *building.Building, stem string) string {
	for n := 1; ; n++ {
		id := stem + "-" + strconv.Itoa(n)
		if _, category := b.Kind(id); category == "" {
			return id
		}
	}
}

func find(b *building.Building, id string) (*building.Element, string, *canon.Node, *canon.Node, error) {
	e := b.Element(id)
	if e == nil {
		return nil, "", nil, nil, fault.New(fault.Ref, id, "there is no object with this id")
	}
	for _, f := range b.Files {
		list := f.Root.Get("elements")
		if !strings.HasPrefix(f.Path, "model/elements/") || list == nil {
			continue
		}
		for i, item := range list.Items {
			if item.Get("id").Text == id {
				root, err := canon.ParseYAML(f.Root.YAML(), f.Path)
				if err != nil {
					return nil, "", nil, nil, err
				}
				return e, f.Path, root, root.Get("elements").Items[i], nil
			}
		}
	}
	return nil, "", nil, nil, fault.New(fault.Ref, id, "there is no object with this id")
}

// apply writes everything that is not a measure into the entry of the model.
func apply(entry *canon.Node, b *building.Building, t *object.Template, c Change) error {
	given := map[string]float64{}
	for name, m := range c.Params {
		if t.Param(name) == nil {
			var known []string
			for _, p := range t.Params {
				known = append(known, p.Name)
			}
			return fault.New(fault.Usage, name, "%s has no such parameter, only %s", t.Name, strings.Join(known, ", "))
		}
		given[name] = m.Value
	}
	if _, err := t.Build(given, nil, false); err != nil {
		return err
	}
	if c.Name != "" {
		entry.Set("name", canon.NewString(c.Name))
	}
	if c.Note != "" {
		entry.Set("note", canon.NewString(c.Note))
	}
	if len(c.Colors) > 0 {
		colors := entry.Get("colors")
		if colors == nil {
			colors = &canon.Node{Kind: canon.Map}
		}
		for _, name := range sorted(c.Colors) {
			if _, ok := t.Colors[name]; !ok {
				return fault.New(fault.Usage, name, "%s has no such colour, only %s", t.Name, strings.Join(sorted(t.Colors), ", "))
			}
			if !object.Palette[c.Colors[name]] {
				return fault.New(fault.Usage, c.Colors[name], "not a colour, only %s", strings.Join(sorted(object.Palette), ", "))
			}
			colors.Set(name, canon.NewString(c.Colors[name]))
		}
		entry.Set("colors", colors)
	}
	if c.Mirror != nil {
		entry.Delete("mirror")
		if *c.Mirror {
			entry.Set("mirror", &canon.Node{Kind: canon.Bool, Text: "true"})
		}
	}
	placement := entry.Get("placement")
	if placement == nil {
		placement = &canon.Node{Kind: canon.Map}
	}
	if len(c.Edge) == 2 {
		host := &canon.Node{Kind: canon.Map}
		host.Set("room", canon.NewString(c.Room))
		host.Set("edge", &canon.Node{Kind: canon.List, Items: []*canon.Node{canon.NewString(c.Edge[0]), canon.NewString(c.Edge[1])}})
		placement.Set("host", host)
	}
	if c.Anchor != "" {
		placement.Set("anchor", canon.NewString(c.Anchor))
	}
	if c.Along != nil {
		placement.Delete("align")
		if !c.Middle {
			placement.Set("align", canon.NewString("side"))
		}
	}
	if c.Turn != nil {
		placement.Delete("turn")
		if *c.Turn != 0 {
			placement.Set("turn", canon.NewNumber(*c.Turn))
		}
	}
	entry.Set("placement", placement)
	return nil
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// rows are the observations with the measures; they replace those that are there.
func rows(b *building.Building, id string, c Change) []*canon.Node {
	var result []*canon.Node
	last := func(match func(*observation.Observation) bool) *observation.Observation {
		for _, o := range slices.Backward(b.Observations) {
			if o.Target.ID == id && match(o) {
				return o
			}
		}
		return nil
	}
	add := func(row *canon.Node, estimated bool, before *observation.Observation) {
		source, sigma := c.Origin.Source, 10.0
		if estimated {
			source = "assumption"
		}
		if source == "assumption" {
			sigma = 100
		}
		row.Set("sigma", canon.NewNumber(sigma))
		row.Set("source", canon.NewString(source))
		for _, field := range []struct{ key, text string }{{"evidence", c.Origin.Evidence}, {"by", c.Origin.By}, {"time", c.Origin.Date}} {
			if field.text != "" {
				row.Set(field.key, canon.NewString(field.text))
			}
		}
		if before != nil {
			row.Set("supersedes", canon.NewString(before.ID))
		}
		result = append(result, row)
	}
	start := func(kind observation.Kind) *canon.Node {
		row := &canon.Node{Kind: canon.Map}
		row.Set("kind", canon.NewString(string(kind)))
		row.Set("target", canon.NewString(id))
		return row
	}
	if c.Along != nil || c.Out != nil || c.Above != nil {
		before := last(func(o *observation.Observation) bool { return o.Kind == observation.Position })
		row, estimated := start(observation.Position), false
		for _, m := range []struct {
			key string
			new *Measure
			old func(*observation.Observation) float64
		}{
			{"along", c.Along, func(o *observation.Observation) float64 { return o.Along }},
			{"height", c.Above, func(o *observation.Observation) float64 { return o.Height }},
			{"depth", c.Out, func(o *observation.Observation) float64 { return o.Depth }},
		} {
			value := 0.0
			if m.new != nil {
				value, estimated = m.new.Value, estimated || m.new.Estimated
			} else if before != nil {
				value, estimated = m.old(before), estimated || before.Source == "assumption"
			}
			row.Set(m.key, canon.NewNumber(value))
		}
		add(row, estimated, before)
	}
	for _, name := range sorted(c.Params) {
		m := c.Params[name]
		row := start(observation.Dimension)
		row.Set("param", canon.NewString(name))
		row.Set("value", canon.NewNumber(m.Value))
		add(row, m.Estimated, last(func(o *observation.Observation) bool {
			return o.Kind == observation.Dimension && o.Param == name
		}))
	}
	return result
}

// commit writes a model file and adds the observations. When the building no longer loads or refuses them, the file
// is put back.
func commit(ctx context.Context, store building.Store, b *building.Building, path string, root *canon.Node,
	added []*canon.Node, date string) error {
	before := []byte("elements: []\n")
	if slices.ContainsFunc(b.Files, func(f building.File) bool { return f.Path == path }) {
		data, err := building.ReadFile(ctx, store, path, building.DefaultLimits.FileBytes)
		if err != nil {
			return err
		}
		before = data
	}
	if err := store.Write(ctx, path, root.YAML()); err != nil {
		return fault.Wrap(fault.IO, path, err)
	}
	after, err := building.Load(ctx, store, building.Limits{})
	if err == nil && len(added) > 0 {
		_, err = after.Add(ctx, store, date+"-objects", added, building.AddOptions{Confirmed: true})
	}
	if err != nil {
		if restore := store.Write(ctx, path, before); restore != nil {
			return fault.Wrap(fault.IO, path, restore)
		}
	}
	return err
}
