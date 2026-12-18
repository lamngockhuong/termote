//go:build !darwin && !linux && !windows

package core

import "context"

// No opener on this OS: the route answers 501 unavailable.
func systemOpen(context.Context, openItem, bool, bool) error { return errOpenUnsupported }

// openFolder: no file manager to open the logs folder with.
func openFolder(string) error { return errOpenUnsupported }
