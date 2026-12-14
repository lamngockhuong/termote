package core

import (
	"math"
	"testing"
)

func TestValidZoom(t *testing.T) {
	for _, f := range zoomSteps {
		if !ValidZoom(f) {
			t.Errorf("%v is a level", f)
		}
	}
	for _, f := range []float64{0, -1, 0.3, 0.95, 1.05, 2.5, 3, math.NaN(), math.Inf(1)} {
		if ValidZoom(f) {
			t.Errorf("%v is not a level", f)
		}
	}
}

func TestNormalizeZoom(t *testing.T) {
	for in, want := range map[float64]float64{
		1: 1, 0.5: 0.5, 2: 2, 1.04: 1, 1.06: 1.1, 0.1: 0.5, 9: 2, 0.7: 0.67, 1.3: 1.25,
		0: 1, -2: 1, math.Inf(1): 1, math.Inf(-1): 1,
	} {
		if got := NormalizeZoom(in); got != want {
			t.Errorf("NormalizeZoom(%v) = %v, want %v", in, got, want)
		}
	}
	if got := NormalizeZoom(math.NaN()); got != 1 {
		t.Errorf("NaN: %v", got)
	}
}

func TestNextZoom(t *testing.T) {
	for _, tc := range []struct {
		cur  float64
		dir  int
		want float64
	}{
		{1, 1, 1.1}, {1.1, 1, 1.25}, {1, -1, 0.9}, {0.67, -1, 0.5},
		{2, 1, 2}, {0.5, -1, 0.5}, // the ends stay
		{1.5, 0, 1}, {0.5, 0, 1},
		{1.3, 1, 1.5}, {1.3, -1, 1.1}, // an odd level steps from the nearest
		{0, 1, 1.1},
	} {
		if got := NextZoom(tc.cur, tc.dir); got != tc.want {
			t.Errorf("NextZoom(%v, %d) = %v, want %v", tc.cur, tc.dir, got, tc.want)
		}
	}
}
