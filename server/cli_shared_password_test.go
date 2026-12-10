package main

import (
	"strings"
	"testing"
)

// Only a saved container with sign-in on and no password of its own, beside a
// native password, still runs with the native server's.
func TestSharesNativePassword(t *testing.T) {
	for name, tt := range map[string]struct {
		saved *savedConfig
		want  bool
	}{
		"no config":            {nil, false},
		"no container":         {&savedConfig{Password: "pw"}, false},
		"container shares":     {&savedConfig{Password: "pw", Container: &containerConfig{Port: 7681}}, true},
		"container has own":    {&savedConfig{Password: "pw", Container: &containerConfig{Port: 7681, Password: "cpw"}}, false},
		"container no-auth":    {&savedConfig{Password: "pw", Container: &containerConfig{Port: 7681, NoAuth: true}}, false},
		"container unreadable": {&savedConfig{Password: "pw", Container: &containerConfig{Port: 7681, PasswordUnreadable: true}}, false},
		"no native password":   {&savedConfig{Container: &containerConfig{Port: 7681}}, false},
	} {
		if got := sharesNativePassword(tt.saved); got != tt.want {
			t.Errorf("%s = %v, want %v", name, got, tt.want)
		}
	}
}

// update warns, never naming a password, while the saved container still
// runs with the native server's; not once it has its own.
func TestUpdateWarnsSharedContainerPassword(t *testing.T) {
	for _, own := range []string{"", "container-secret-91c2"} {
		tc, _, svc := setupUpdate(t)
		tc.saveConfig(savedConfig{Port: svc.port, Mux: "tmux", Password: "native-secret-7f3a", Container: &containerConfig{Port: 7681, Password: own}})
		if code := tc.main([]string{"update"}); code != 0 || tc.currentVersion() != "1.0.1" {
			t.Fatalf("own %q: code %d\n%s%s", own, code, tc.stdout.String(), tc.stderr.String())
		}
		out := tc.stdout.String() + tc.stderr.String()
		warned := strings.Contains(out, "'termote container up', then change the native server's with 'termote start --fresh'")
		if warned != (own == "") {
			t.Errorf("own %q: warned = %v\n%s", own, warned, out)
		}
		if strings.Contains(out, "native-secret-7f3a") || own != "" && strings.Contains(out, own) {
			t.Errorf("own %q: output names a password:\n%s", own, out)
		}
	}
}
