package building

import (
	"maps"
	"slices"

	"github.com/layer87-labs/nosquare/object"
	"github.com/layer87-labs/nosquare/observation"
)

// Template returns a template of the building, else the one of the library, or nil.
func (b *Building) Template(name string) *object.Template {
	if t := b.templates[name]; t != nil {
		return t
	}
	return object.Library()[name]
}

// Templates returns the names of the templates that belong to the building.
func (b *Building) Templates() []string { return slices.Sorted(maps.Keys(b.templates)) }

// props returns where an object keeps its properties; nil when it cannot have any.
func (b *Building) props(id string) *map[string]any {
	switch x := b.index[id].object.(type) {
	case *Room:
		return &x.Props
	case *Wall:
		return &x.Props
	case *Opening:
		return &x.Props
	case *Element:
		return &x.Props
	case *Node:
		return &x.Props
	case *Segment:
		return &x.Props
	}
	return nil
}

// Props returns the properties of an object, those of the model and the recorded ones. A nil value was recorded as
// unknown. It returns false when there is no such object or it cannot have properties.
func (b *Building) Props(id string) (map[string]any, bool) {
	if p := b.props(id); p != nil {
		return *p, true
	}
	return nil, false
}

// Kind returns the type of an object and its category, e.g. core:window and opening.
func (b *Building) Kind(id string) (kind, category string) {
	e := b.index[id]
	switch x := e.object.(type) {
	case *Room:
		kind = x.Type
	case *Wall:
		kind = x.Type
	case *Opening:
		kind = x.Type
	case *Element:
		kind = x.Type
	case *Node:
		kind = x.Type
	case *Segment:
		kind = x.Type
	}
	return kind, e.category
}

// recordProperties puts observed properties over those of the model; the last one counts.
func (b *Building) recordProperties() {
	b.PropertySources = map[string]map[string]string{}
	for _, o := range b.Observations {
		if o.Kind != observation.Property {
			continue
		}
		id := o.Target.ID
		props := b.props(id)
		if *props == nil {
			*props = map[string]any{}
		}
		(*props)[o.Param] = o.Content
		if b.PropertySources[id] == nil {
			b.PropertySources[id] = map[string]string{}
		}
		b.PropertySources[id][o.Param] = o.Source
	}
}
