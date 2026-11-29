//go:build darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// keychainTimeout bounds one read of the Keychain: a dialog asking the user
// to allow it never holds the overview.
const keychainTimeout = 5 * time.Second

// readKeychain reads a generic password item's data through
// /usr/bin/security, by argv (never a shell). A missing item is
// errPlanNoLogin; a refusal or a timeout is errPlanUnreadable.
func readKeychain(ctx context.Context, service, account string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, keychainTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-s", service, "-a", account, "-w")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		// 44: errSecItemNotFound.
		if errors.As(err, &ee) && ee.ExitCode() == 44 && ctx.Err() == nil {
			return nil, errPlanNoLogin
		}
		return nil, errPlanUnreadable
	}
	if out.Len() > planCredMaxSize {
		return nil, errPlanUnreadable
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// planKeychain is the Keychain reader of this OS.
var planKeychain = readKeychain
