//go:build !linux && !darwin

package main

import "os"

// fileIdentOf has no answer here: Windows' stat carries neither an owner nor
// a change time that a program cannot set back, so nothing is proven and git
// is asked every time.
func fileIdentOf(os.FileInfo) (fileIdent, bool) { return fileIdent{}, false }
