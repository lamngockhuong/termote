package core

import (
	"strconv"
	"strings"
)

// compareVersions orders two Termote versions as the server does
// (compareVersions in server/cli_update.go, kept the same; a test runs both
// on one table): -1, 0 or 1. A pre-release comes before its release, and
// two pre-releases compare by their dotted identifiers (rc.2 < rc.10).
// versionBefore (transport.go) is not used for the app's own update: it
// treats every pre-release of b alike.
func compareVersions(a, b string) int {
	ac, ap, _ := strings.Cut(a, "-")
	bc, bp, _ := strings.Cut(b, "-")
	if d := compareDotted(ac, bc, true); d != 0 {
		return d
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	return compareDotted(ap, bp, false)
}

func compareDotted(a, b string, numericOnly bool) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		if i >= len(as) {
			return -1
		}
		if i >= len(bs) {
			return 1
		}
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
			continue
		}
		if numericOnly {
			return strings.Compare(as[i], bs[i])
		}
		// Numeric identifiers sort before alphanumeric ones (semver).
		switch {
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		}
		if d := strings.Compare(as[i], bs[i]); d != 0 {
			return d
		}
	}
	return 0
}
