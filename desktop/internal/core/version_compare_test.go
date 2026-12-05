package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The server's own cases (server/cli_update_test.go), plus the ones the
// app's update leans on.
var compareCases = []struct {
	a, b string
	want int
}{
	{"1.0.0", "0.1.0", 1},
	{"0.1.0", "0.1.0", 0},
	{"0.9.9", "0.10.0", -1},
	{"1.0.0-rc.1", "1.0.0", -1},
	{"1.0.0-rc.1", "0.1.5", 1},
	{"1.0.0-rc.2", "1.0.0-rc.10", -1},
	{"1.0.0-alpha", "1.0.0-beta", -1},
	{"1.0.0-1", "1.0.0-alpha", -1},
	{"2.41.0-rc.2", "2.41.0-rc.1", 1},
	{"2.40.0", "2.41.0-rc.1", -1},
	{"1.0", "1.0.1", -1},
	{"1.a.0", "1.b.0", -1},
}

func TestVersionCompare(t *testing.T) {
	for _, c := range compareCases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := compareVersions(c.b, c.a); got != -c.want {
			t.Errorf("compareVersions(%s, %s) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
}

// The copy stays the server's: its two functions, read from the server's
// source, are the same text as these.
func TestFuncBodyCRLF(t *testing.T) {
	if got := funcBody("x\r\nfunc f() {\r\n\treturn\r\n}\r\n", "func f() {"); got != "\n\treturn" {
		t.Fatalf("%q", got)
	}
}

func TestVersionCompareMatchesServer(t *testing.T) {
	server, err := os.ReadFile(filepath.Join("..", "..", "..", "server", "cli_update.go"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := os.ReadFile("version_compare.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"func compareVersions(a, b string) int {", "func compareDotted(a, b string, numericOnly bool) int {"} {
		if a, b := funcBody(string(server), fn), funcBody(string(own), fn); a == "" || a != b {
			t.Errorf("%s differs from the server's:\n%s\n---\n%s", fn, a, b)
		}
	}
}

// funcBody is the text of the function that starts with sig, to its
// closing brace at the start of a line. Line ends are read as \n: a
// Windows checkout may give the sources \r\n.
func funcBody(src, sig string) string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	_, rest, ok := strings.Cut(src, sig)
	if !ok {
		return ""
	}
	body, _, ok := strings.Cut(rest, "\n}\n")
	if !ok {
		return ""
	}
	return body
}
