package core

import "math"

// The interface size of the app's windows: one level for every window, kept
// in settings.json (AppSettings.Zoom) and changed with Ctrl/Cmd +, - and 0,
// the View menu, or Settings > Desktop app. A level is one of zoomSteps,
// Chromium's own; the page sends only those, and Go refuses any other.

// zoomSteps are the levels, smallest first.
var zoomSteps = []float64{0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

// ValidZoom reports whether f is one of the levels.
func ValidZoom(f float64) bool {
	for _, s := range zoomSteps {
		if f == s {
			return true
		}
	}
	return false
}

// NormalizeZoom brings f to the nearest level: a level edited into the
// file by hand, or none (0), is read as a level the keys step from.
func NormalizeZoom(f float64) float64 {
	if f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) {
		return 1
	}
	best := zoomSteps[0]
	for _, s := range zoomSteps[1:] {
		if math.Abs(s-f) < math.Abs(best-f) {
			best = s
		}
	}
	return best
}

// NextZoom is the level after cur in direction dir: the next one up when
// dir > 0, down when dir < 0, 100% when dir is 0. It stays at the ends.
func NextZoom(cur float64, dir int) float64 {
	if dir == 0 {
		return 1
	}
	cur = NormalizeZoom(cur)
	i := 0
	for i < len(zoomSteps) && zoomSteps[i] != cur {
		i++
	}
	switch {
	case dir > 0 && i < len(zoomSteps)-1:
		i++
	case dir < 0 && i > 0:
		i--
	}
	return zoomSteps[i]
}
