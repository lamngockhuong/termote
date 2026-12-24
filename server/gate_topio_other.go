//go:build !linux && !darwin && !windows

package main

import "errors"

const gateIODiskOnly = false

func readGateIO() (gateIOTable, error) { return gateIOTable{}, errors.ErrUnsupported }
func procCwd(int) string               { return "" }
