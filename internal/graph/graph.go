// Package graph builds time-weighted step buckets and Fritsch-Carlson monotone
// cubic Hermite splines in normalized 0..1 coordinates.
package graph

import "math"

// f64Epsilon is IEEE 754 float64 machine epsilon (2^-52).
const f64Epsilon = 2.220446049250313e-16

// Point is a timestamped numeric sample.
type Point struct {
	Time  float64
	Value float64
}

// Scale controls how a unit's values map onto the vertical axis.
type Scale struct {
	// MinSpan is the smallest value range drawn, so tiny changes stay subtle.
	MinSpan float64
	// FromZero forces the range to include zero (e.g. power and energy).
	FromZero bool
}

// CubicSeg is one cubic Bezier segment in normalized 0..1 coordinates.
type CubicSeg struct {
	C1X, C1Y float32
	C2X, C2Y float32
	X, Y     float32
}

// Curve is a smooth monotone cubic spline in normalized 0..1 coordinates.
type Curve struct {
	StartX float32
	StartY float32
	Segs   []CubicSeg
	Low    float64
	High   float64
}

// Len returns the number of data points along the curve.
func (c Curve) Len() int {
	if len(c.Segs) == 0 {
		return 0
	}
	return len(c.Segs) + 1
}

// Point returns the normalized (x, y) coordinates of the i-th curve point.
func (c Curve) Point(i int) (float32, float32) {
	if i == 0 {
		return c.StartX, c.StartY
	}
	seg := c.Segs[i-1]
	return seg.X, seg.Y
}

// Buckets computes time-weighted averages of a step series over count equal
// slices of [start, end]; each value holds until the next. Slices before the
// first value are skipped.
func Buckets(series []Point, start, end float64, count int) []Point {
	if len(series) == 0 || end <= start || count <= 0 {
		return nil
	}
	width := (end - start) / float64(count)
	out := make([]Point, 0, count)
	next := 0
	var held float64
	hasHeld := false
	for b := range count {
		from := start + width*float64(b)
		to := from + width
		weighted := 0.0
		covered := 0.0
		at := from
		for next < len(series) && series[next].Time < to {
			pt := series[next]
			if hasHeld {
				span := max(max(pt.Time, from)-at, 0.0)
				weighted += held * span
				covered += span
			}
			at = max(pt.Time, from)
			held = pt.Value
			hasHeld = true
			next++
		}
		if hasHeld {
			weighted += held * (to - at)
			covered += to - at
		}
		if covered > 0.0 {
			out = append(out, Point{Time: from + width/2.0, Value: weighted / covered})
		}
	}
	return out
}

// ScaleFor returns the vertical axis scale rule for a Home Assistant unit.
func ScaleFor(unit string) Scale {
	switch unit {
	case "%", "µg/m³", "V":
		return Scale{MinSpan: 10.0}
	case "°C":
		return Scale{MinSpan: 2.0}
	case "°F":
		return Scale{MinSpan: 4.0}
	case "W", "kW", "Wh", "kWh", "A":
		return Scale{FromZero: true}
	default:
		return Scale{}
	}
}

// Build constructs a Fritsch-Carlson monotone cubic spline through points
// (Time in [start, end], Value scaled according to scale) with vertical padding
// left free above and below. Returns false if fewer than two points or end <= start.
func Build(points []Point, start, end, padding float64, scale Scale) (Curve, bool) {
	if len(points) < 2 || end <= start {
		return Curve{}, false
	}
	low := math.Inf(1)
	high := math.Inf(-1)
	for _, p := range points {
		if p.Value < low {
			low = p.Value
		}
		if p.Value > high {
			high = p.Value
		}
	}
	bottom := low
	if scale.FromZero && 0.0 < bottom {
		bottom = 0.0
	}
	span := high - bottom
	if span < scale.MinSpan {
		if !scale.FromZero {
			bottom = (low + high - scale.MinSpan) / 2.0
		}
		span = scale.MinSpan
	}
	// A flat series sits in the middle instead of on an edge.
	if span <= f64Epsilon {
		bottom -= 1.0
		span = 2.0
	}
	usable := 1.0 - 2.0*padding
	n := len(points)
	xs := make([]float64, n)
	ys := make([]float64, n)
	for i, p := range points {
		x := (p.Time - start) / (end - start)
		x = min(max(x, 0.0), 1.0)
		xs[i] = x
		ys[i] = 1.0 - padding - (p.Value-bottom)/span*usable
	}
	segs := monotoneSegs(xs, ys)
	return Curve{
		StartX: float32(xs[0]),
		StartY: float32(ys[0]),
		Segs:   segs,
		Low:    low,
		High:   high,
	}, true
}

// monotoneSegs computes Fritsch-Carlson monotone cubic Bezier segments so the
// curve is smooth and never overshoots data between points.
func monotoneSegs(xs, ys []float64) []CubicSeg {
	n := len(xs)
	slopes := make([]float64, n-1)
	for i := range n - 1 {
		dx := xs[i+1] - xs[i]
		if math.Abs(dx) < f64Epsilon {
			slopes[i] = 0.0
		} else {
			slopes[i] = (ys[i+1] - ys[i]) / dx
		}
	}
	tangents := make([]float64, n)
	tangents[0] = slopes[0]
	tangents[n-1] = slopes[n-2]
	for i := 1; i < n-1; i++ {
		if slopes[i-1]*slopes[i] <= 0.0 {
			tangents[i] = 0.0
		} else {
			tangents[i] = (slopes[i-1] + slopes[i]) / 2.0
		}
	}
	for i := range n - 1 {
		if slopes[i] == 0.0 {
			tangents[i] = 0.0
			tangents[i+1] = 0.0
			continue
		}
		a := tangents[i] / slopes[i]
		b := tangents[i+1] / slopes[i]
		h := math.Hypot(a, b)
		if h > 3.0 {
			tangents[i] = 3.0 / h * a * slopes[i]
			tangents[i+1] = 3.0 / h * b * slopes[i]
		}
	}
	segs := make([]CubicSeg, n-1)
	for i := range n - 1 {
		xa, ya := xs[i], ys[i]
		xb, yb := xs[i+1], ys[i+1]
		third := (xb - xa) / 3.0
		segs[i] = CubicSeg{
			C1X: float32(xa + third),
			C1Y: float32(ya + tangents[i]*third),
			C2X: float32(xb - third),
			C2Y: float32(yb - tangents[i+1]*third),
			X:   float32(xb),
			Y:   float32(yb),
		}
	}
	return segs
}
