package geometry

import (
	"fmt"
	"math"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/canon"
	"github.com/layer87-labs/nosquare/internal/plane"
	"github.com/layer87-labs/nosquare/observation"
)

// object is a free object from a template. What looks the same is in the file once.
func (w *work) object(e *building.Element) *Element {
	at := w.place(e.ID, e.Placement)
	if at == nil {
		return nil
	}
	t := w.b.Template(e.Object)
	given := map[string]float64{}
	found := make([]Provenance, 0, 3)
	for _, p := range t.Params {
		q := w.dims.get(e.ID, p.Name)
		if q != nil {
			given[p.Name] = q.number()
		}
		if p.Name == "width" || p.Name == "depth" || p.Name == "height" {
			if q != nil {
				found = append(found, q.Provenance)
			} else {
				found = append(found, observation.Assumed)
			}
		}
	}
	shape, err := t.Build(given, e.Colors, e.Mirror)
	if err != nil {
		w.skip(e.ID, "object_impossible", e.ID)
		return nil
	}
	if w.solids+shape.Count() > w.options.MaxSolids {
		w.tooManySolids(e.ID)
		return nil
	}
	result := &ObjectShape{}
	for _, c := range shape.Parts {
		part := ObjectPart{Color: c.Color}
		for _, s := range c.Solids {
			part.Solids = append(part.Solids, w.prism("body", s.Bottom, s.Top))
		}
		result.Parts = append(result.Parts, part)
	}
	return &Element{
		Room: &at.room, Position: at.position, Direction: vector4(at.u), Size: shape.Size,
		SizeProvenance: observation.Weakest(found...), Object: w.shapeKey(e.Object, result), Sigma: &at.sigma,
		Provenance: at.provenance, Determined: at.determined,
	}
}

// shapeKey files a shape under the name of its template, with a number when there are several.
func (w *work) shapeKey(name string, shape *ObjectShape) string {
	look, err := canon.JSON(shape)
	if err != nil {
		w.Fail(err)
		return ""
	}
	id := name + "\n" + string(look)
	if key, ok := w.objects[id]; ok {
		return key
	}
	key := name
	for w.out.Objects[key] != nil {
		w.variants[name]++ // counted, because a building may have very many
		key = fmt.Sprintf("%s-%d", name, w.variants[name]+1)
	}
	if w.out.Objects == nil {
		w.out.Objects = map[string]*ObjectShape{}
	}
	w.out.Objects[key], w.objects[id] = shape, key
	return key
}

// ObjectSolids returns the solids of a free object in the coordinates of the building; none for other elements.
func (g *Geometry) ObjectSolids(e *Element) []Solid {
	shape := g.Objects[e.Object]
	if shape == nil {
		return nil
	}
	length := math.Hypot(e.Direction[0], e.Direction[1])
	u := Point2{e.Direction[0] / length, e.Direction[1] / length}
	v := plane.Left(u)
	ring := func(points []Point3) []Point3 {
		result := make([]Point3, len(points))
		for i, p := range points {
			result[i] = e.Position.Plan().Add(p[0], u).Add(p[1], v).At(e.Position[2] + p[2]).Round()
		}
		return result
	}
	var result []Solid
	for _, part := range shape.Parts {
		for _, s := range part.Solids {
			result = append(result, Solid{s.Role, ring(s.Bottom), ring(s.Top)})
		}
	}
	return result
}
