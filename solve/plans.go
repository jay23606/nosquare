package solve

import (
	"context"
	"math"

	"gonum.org/v1/gonum/floats"
	"gonum.org/v1/gonum/mat"
)

// alike is the distance in mm over which the errors of a drawing are much the same.
const alike = 1000.0

// drawnTogether adds what the correlation between plan values means for the uncertainty.
//
// A wall that is drawn in the wrong place moves all corners that touch it, up to four where walls meet. Taken as
// independent they would confirm each other, and the result would look twice as certain as it is. The estimate stays
// the same; the covariance becomes C + C M C, where M has the weights and the correlation exp(-(d/alike)²) of all
// pairs of drawn points. That function keeps the matrix positive for any set of points.
func (c *component) drawnTogether(ctx context.Context, f *fit) (*mat.SymDense, error) {
	type drawing struct {
		row    int // of the x of the point
		weight float64
	}
	var points []drawing
	for i, e := range f.equations {
		if e.Kind == Coordinate && e.Source == Plan {
			points = append(points, drawing{2 * e.alone[0], 1 / f.sigma[f.first[i]]})
		}
	}
	if len(points) < 2 {
		return f.covariance, nil
	}
	type neighbour struct {
		point int
		share float64
	}
	near := make([][]neighbour, len(points))
	for i, p := range points {
		for j, q := range points {
			d := math.Hypot(f.x[p.row]-f.x[q.row], f.x[p.row+1]-f.x[q.row+1]) / alike
			if i != j && d < 5 {
				near[i] = append(near[i], neighbour{j, math.Exp(-d * d)})
			}
		}
	}
	n := f.covariance.SymmetricDim()
	result := mat.NewSymDense(n, nil)
	result.CopySym(f.covariance)
	// rows: how every coordinate moves with every drawn point, and with its neighbours
	moves, together := mat.NewDense(n, len(points), nil), mat.NewDense(n, len(points), nil)
	for axis := range 2 {
		for i := range n {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			row, sums := moves.RawRowView(i), together.RawRowView(i)
			for j, p := range points {
				row[j] = f.covariance.At(i, p.row+axis) * p.weight
			}
			for j := range sums {
				sums[j] = 0
				for _, k := range near[j] {
					sums[j] += k.share * row[k.point]
				}
			}
			for k := range i + 1 {
				result.SetSym(k, i, result.At(k, i)+floats.Dot(sums, moves.RawRowView(k)))
			}
		}
	}
	return result, nil
}
