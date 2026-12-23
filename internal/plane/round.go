// Package plane has the geometry in the plan: rounding, rings, polygon operations, planar surfaces.
package plane

import (
	"math"
	"strconv"
)

// noise is far above the rounding error of a computation in millimetres and far below anything that is measured.
// Values are brought to this grid before they are rounded: whether 0.25 comes out as 0.2499999999 on one processor
// and as 0.2500000001 on another must not decide the last digit of the result.
const noise = 1e6

// Round to a number of decimal digits. Ties go to the closer neighbour of the binary value, as strconv does it.
func Round(value float64, digits int) float64 {
	grid := math.Round(value * noise)
	if math.IsNaN(grid) || math.Abs(grid) > 1<<53 {
		return value
	}
	factor := math.Pow10(digits)
	step := noise / factor
	if digits >= 6 {
		return grid/noise + 0
	}
	whole := math.Floor(grid / step)
	switch rest := grid - whole*step; {
	case rest > step/2:
		whole++
	case rest == step/2:
		text := strconv.FormatFloat(grid/noise, 'f', digits, 64)
		rounded, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return value // cannot happen: the text comes from FormatFloat
		}
		return rounded + 0
	}
	return whole/factor + 0 // + 0 turns minus zero into zero
}

// R1 rounds to a tenth of a millimetre, the resolution of every coordinate in geometry.json.
func R1(value float64) float64 { return Round(value, 1) }
