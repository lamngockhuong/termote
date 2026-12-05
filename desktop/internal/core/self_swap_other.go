//go:build !linux && !windows && !darwin

package core

import (
	"context"
	"errors"
	"os"
)

type noSwap struct{}

func newSwapPlatform() swapPlatform { return noSwap{} }

func (noSwap) locate(string) (string, error) {
	return "", errors.New("the app cannot update itself on this system; download the new version from " + releasesURL)
}

func (noSwap) checkCurrent(context.Context, string, string, func(context.Context, string) ([]byte, error)) error {
	return nil
}

func (noSwap) prepare(string, string, string, string) (string, error) {
	return "", errors.ErrUnsupported
}

func (noSwap) launch(string, string) (*os.Process, error) { return nil, errors.ErrUnsupported }
