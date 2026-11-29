//go:build !darwin

package main

import "context"

// planKeychain is nil where Claude Code keeps no login in a Keychain.
var planKeychain func(ctx context.Context, service, account string) ([]byte, error)
