//go:build !linux && !windows

package core

import (
	"errors"
	"runtime"
)

// otherLinkHandler: Termote.app declares the scheme in its Info.plist,
// which LaunchServices reads; elsewhere the app is not released.
type otherLinkHandler struct{}

func newLinkHandlerPlatform() linkHandlerPlatform { return otherLinkHandler{} }

func (otherLinkHandler) installed() bool                 { return runtime.GOOS == "darwin" }
func (otherLinkHandler) location() (string, string)      { return "", AutostartReasonDev }
func (otherLinkHandler) read() (linkHandlerEntry, error) { return linkHandlerEntry{}, nil }
func (otherLinkHandler) write(string) error              { return errors.ErrUnsupported }
func (otherLinkHandler) remove() error                   { return nil }
func (otherLinkHandler) samePath(a, b string) bool       { return a == b }
