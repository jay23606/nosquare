package survey

import (
	"context"

	"github.com/layer87-labs/nosquare/building"
	"github.com/layer87-labs/nosquare/geometry"
)

// Open loads a building, derives its geometry and lists what can be measured. Nothing is written.
func Open(ctx context.Context, source building.Reader) (*Catalogue, error) {
	b, err := building.Load(ctx, source, building.Limits{})
	if err != nil {
		return nil, err
	}
	return FromBuilding(ctx, b)
}

// FromBuilding is Open for a building that is already loaded.
func FromBuilding(ctx context.Context, b *building.Building) (*Catalogue, error) {
	result, err := geometry.Derive(ctx, b, geometry.Options{})
	if err != nil {
		return nil, err
	}
	c, err := NewCatalogue(ctx, b, FactsFrom(b, result))
	if err != nil {
		return nil, err
	}
	c.Derived = result
	return c, nil
}
