//go:build windows

package main

// muxDirWritable: no Homebrew on Windows, so no Cellar to write.
func muxDirWritable(string) bool { return false }
