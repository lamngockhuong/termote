//go:build !linux && !darwin && !windows

package main

import (
	"context"
	"time"
)

// platformLAN: no other system's networks can be read.
func platformLAN() lanSystem {
	return lanSystem{
		supported: func() (bool, error) { return false, nil },
		links:     func() ([]lanLink, error) { return nil, nil },
		confirm: func(context.Context, lanLink, time.Time) (string, time.Time, bool) {
			return "", time.Time{}, false
		},
	}
}
