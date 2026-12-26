package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Only the user may read the history, whoever may read the folder: when it is
// made, and when it is made anew without its old lines.
func TestGateHistoryOwnerOnly(t *testing.T) {
	c, _, _ := newGateHome(t).cli()
	d, err := c.makeGateDir()
	if err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		sd, err := windows.GetNamedSecurityInfo(d.historyFile(), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		tu, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			t.Fatal(err)
		}
		// Windows writes some accounts by an alias, so want goes through it too.
		want, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + tu.User.Sid.String() + ")")
		if err != nil {
			t.Fatal(err)
		}
		flags, aces, _ := strings.Cut(sd.String(), "(")
		if _, only, _ := strings.Cut(want.String(), "("); !strings.HasPrefix(flags, "D:P") || aces != only {
			t.Errorf("%s: %s, want %s", when, sd, want)
		}
	}
	row := newGateHistoryRow("go vet")
	row.Outcome, row.At = gateRan, time.Now()
	if err := d.appendHistory(row); err != nil {
		t.Fatal(err)
	}
	check("made")
	if err := d.cutHistory(row.At); err != nil {
		t.Fatal(err)
	}
	check("cut")
	// An empty one, left by a writer that ended before it could restrict it.
	if err := errors.Join(os.Remove(d.historyFile()), os.WriteFile(d.historyFile(), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := d.appendHistory(row); err != nil {
		t.Fatal(err)
	}
	check("found empty")
}
