//go:build !windows

package core

// ListTargets is this computer's Termote: WSL is Windows only.
func ListTargets(bin string) []Target {
	return []Target{NativeTarget(bin)}
}
