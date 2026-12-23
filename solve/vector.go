package solve

import "math"

type vector = [2]float64

func minus(a, b vector) vector         { return vector{a[0] - b[0], a[1] - b[1]} }
func plus(a, b vector) vector          { return vector{a[0] + b[0], a[1] + b[1]} }
func scale(f float64, a vector) vector { return vector{f * a[0], f * a[1]} }
func turnLeft(a vector) vector         { return vector{-a[1], a[0]} }
func dot(a, b vector) float64          { return a[0]*b[0] + a[1]*b[1] }
func size(a vector) float64            { return math.Hypot(a[0], a[1]) }
func apart(a, b vector) float64        { return size(minus(a, b)) }

// side is positive when b lies to the left of o -> a.
func side(o, a, b vector) float64 {
	return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
}

// orOne keeps a length of zero from being divided by.
func orOne(length float64) float64 {
	if length == 0 {
		return 1
	}
	return length
}

// crossing reports whether two sides of the ring cross.
func crossing(ring []vector) bool {
	n := len(ring)
	for i := range n {
		for j := i + 2; j < n; j++ {
			if j-i == n-1 {
				continue
			}
			p, q, a, b := ring[i], ring[(i+1)%n], ring[j], ring[(j+1)%n]
			if side(p, q, a)*side(p, q, b) < 0 && side(a, b, p)*side(a, b, q) < 0 {
				return true
			}
		}
	}
	return false
}

// turnedOver reports whether a ring runs clockwise or crosses itself.
func turnedOver(ring []vector) bool {
	area := 0.0
	for i, p := range ring {
		q := ring[(i+1)%len(ring)]
		area += p[0]*q[1] - p[1]*q[0]
	}
	return area <= 0 || crossing(ring)
}
