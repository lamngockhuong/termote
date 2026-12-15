//go:build !linux && !windows && !(darwin && cgo)

package core

// screenLocked cannot tell here: an answer from a notification is refused
// (Answers.unknownUnlocked is Linux's alone).
func screenLocked() (locked, known bool) { return false, false }
