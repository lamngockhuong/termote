package main

import (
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
		if s := sd.String(); !strings.HasPrefix(s, "D:P") || strings.Count(s, "(") != 1 || !strings.Contains(s, tu.User.Sid.String()) {
			t.Errorf("%s: %s", when, s)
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
}
