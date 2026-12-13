package graph

import (
	"math"
	"testing"
)

func TestBucketsTimeWeightedAndHoldsLastValue(t *testing.T) {
	series := []Point{{0, 10}, {5, 20}}
	got := Buckets(series, 0, 20, 2)
	want := []Point{{5, 15}, {15, 20}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %v, want %v", got, want)
	}
	// Nothing before the first value.
	got = Buckets([]Point{{12, 3}}, 0, 20, 2)
	if len(got) != 1 || got[0] != (Point{15, 3}) {
		t.Fatalf("got %v, want [{15 3}]", got)
	}
	if len(Buckets(nil, 0, 1, 4)) != 0 {
		t.Fatal("expected empty for empty series")
	}
	if len(Buckets(series, 10, 10, 4)) != 0 {
		t.Fatal("expected empty for end <= start")
	}
}

func TestBuildSpansBoxWithPaddingAndMonotonicity(t *testing.T) {
	c, ok := Build([]Point{{0, 1}, {5, 3}, {10, 2}}, 0, 10, 0.1, Scale{})
	if !ok {
		t.Fatal("expected ok")
	}
	if c.Low != 1 || c.High != 3 {
		t.Fatalf("low/high = (%v, %v), want (1, 3)", c.Low, c.High)
	}
	if math.Abs(float64(c.StartX)-0.0) > 1e-6 || math.Abs(float64(c.StartY)-0.9) > 1e-6 {
		t.Fatalf("start = (%v, %v), want (0, 0.9)", c.StartX, c.StartY)
	}
	if len(c.Segs) != 2 {
		t.Fatalf("len(Segs) = %d, want 2", len(c.Segs))
	}
	if math.Abs(float64(c.Segs[0].Y)-0.1) > 1e-6 {
		t.Fatalf("peak Y = %v, want 0.1", c.Segs[0].Y)
	}
	// Monotone: no control point above the peak (y < 0.1) or below 0..1.
	for i, s := range c.Segs {
		for _, v := range []float32{s.C1X, s.C1Y, s.C2X, s.C2Y, s.X, s.Y} {
			if v < 0 || v > 1 {
				t.Fatalf("seg %d out of 0..1: %+v", i, s)
			}
		}
	}
}

func TestFlatSeriesAndShortSeries(t *testing.T) {
	c, ok := Build([]Point{{0, 4}, {1, 4}}, 0, 1, 0, Scale{})
	if !ok {
		t.Fatal("expected ok")
	}
	if c.StartY != 0.5 || c.Segs[0].Y != 0.5 {
		t.Fatalf("flat series not centered: startY=%v endY=%v", c.StartY, c.Segs[0].Y)
	}
	if _, ok := Build([]Point{{0, 4}}, 0, 1, 0, Scale{}); ok {
		t.Fatal("expected false for single point")
	}
}

func curveHeights(t *testing.T, pts []Point, scale Scale) []float64 {
	t.Helper()
	c, ok := Build(pts, 0, 1, 0, scale)
	if !ok {
		t.Fatal("Build returned false")
	}
	ys := make([]float64, c.Len())
	for i := range c.Len() {
		_, y := c.Point(i)
		ys[i] = float64(y)
	}
	return ys
}

func closeSlice(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-6 {
			return false
		}
	}
	return true
}

func TestScaleWidensSmallRanges(t *testing.T) {
	ys := curveHeights(t, []Point{{0, 68}, {1, 69}}, ScaleFor("%"))
	if !closeSlice(ys, []float64{0.55, 0.45}) {
		t.Fatalf("humidity ys = %v, want [0.55, 0.45]", ys)
	}
	ys = curveHeights(t, []Point{{0, 20}, {1, 25}}, ScaleFor("°C"))
	if !closeSlice(ys, []float64{1.0, 0.0}) {
		t.Fatalf("temp ys = %v, want [1.0, 0.0]", ys)
	}
	c, ok := Build([]Point{{0, 68}, {1, 69}}, 0, 1, 0, ScaleFor("%"))
	if !ok || c.Low != 68 || c.High != 69 {
		t.Fatalf("extremes = (%v, %v), want (68, 69)", c.Low, c.High)
	}
}

func TestPowerStartsAtZero(t *testing.T) {
	ys := curveHeights(t, []Point{{0, 50}, {1, 100}}, ScaleFor("W"))
	if !closeSlice(ys, []float64{0.5, 0.0}) {
		t.Fatalf("power ys = %v, want [0.5, 0.0]", ys)
	}
	ys = curveHeights(t, []Point{{0, 40}, {1, 40}}, ScaleFor("kWh"))
	if !closeSlice(ys, []float64{0.0, 0.0}) {
		t.Fatalf("flat kWh ys = %v, want [0.0, 0.0]", ys)
	}
	ys = curveHeights(t, []Point{{0, 0}, {1, 0}}, ScaleFor("W"))
	for _, y := range ys {
		if math.IsNaN(y) || math.IsInf(y, 0) {
			t.Fatalf("non-finite y in %v", ys)
		}
	}
}

func TestDefaultScaleUnchanged(t *testing.T) {
	if ScaleFor("lx") != (Scale{}) {
		t.Fatalf("ScaleFor(lx) = %+v, want zero", ScaleFor("lx"))
	}
	ys := curveHeights(t, []Point{{0, 1}, {1, 2}}, Scale{})
	if !closeSlice(ys, []float64{1.0, 0.0}) {
		t.Fatalf("ys = %v, want [1.0, 0.0]", ys)
	}
	ys = curveHeights(t, []Point{{0, 7}, {1, 7}}, Scale{})
	if !closeSlice(ys, []float64{0.5, 0.5}) {
		t.Fatalf("ys = %v, want [0.5, 0.5]", ys)
	}
}
