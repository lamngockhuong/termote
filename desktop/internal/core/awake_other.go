//go:build !linux && !windows && !(darwin && cgo)

package core

// No way to hold on this system (a macOS build without cgo, never
// released): the state tells it is not supported.

func newSleepBlocker() sleepBlocker { return nil }

type unknownPower struct{}

func newPowerSource() powerSource { return unknownPower{} }

func (unknownPower) OnBattery() (bool, bool) { return false, false }
