//go:build !darwin && !linux && !windows

package core

import "context"

// No opener on this OS: the route answers 501 unavailable.
func systemOpen(context.Context, openItem, bool, bool) error { return errOpenUnsupported }
