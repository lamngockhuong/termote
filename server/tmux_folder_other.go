//go:build !darwin

package main

// foregroundFolders tells nothing: on Linux tmux itself goes on to the
// pane's shell when the job's first process has ended, and psmux reads the
// folder its own way.
func foregroundFolders([]int) map[int]string { return nil }
