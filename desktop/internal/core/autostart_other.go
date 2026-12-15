//go:build !linux && !windows && !darwin

package core

import "errors"

// No registration elsewhere: the app is not released there.
type otherAutostart struct{}

func newAutostartPlatform(string) autostartPlatform { return otherAutostart{} }

func (otherAutostart) location() (string, string)    { return "", AutostartReasonDev }
func (otherAutostart) read() (autostartEntry, error) { return autostartEntry{}, nil }
func (otherAutostart) write(string) error            { return errors.ErrUnsupported }
func (otherAutostart) remove() error                 { return nil }
func (otherAutostart) unverified() bool              { return false }
func (otherAutostart) oldPath(p string) string       { return p + ".old" }
func (otherAutostart) samePath(a, b string) bool     { return a == b }

// OpenStartupSettings: Windows only.
func OpenStartupSettings() error { return errors.ErrUnsupported }
