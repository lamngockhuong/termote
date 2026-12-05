package core

import "testing"

// The installed version is synced only once the start is final, and never
// by a build from source.
func TestConfirmStart(t *testing.T) {
	var synced []string
	syncInstalledVersion = func(v string) { synced = append(synced, v) }
	t.Cleanup(func() { syncInstalledVersion = syncUninstallEntry })
	yes := func() bool { return true }
	no := func() bool { return false }
	for _, c := range []struct {
		name    string
		confirm func() bool
		version string
		ok      bool
		synced  bool
	}{
		{"no update pending", nil, "2.40.0", true, true},
		{"update confirmed", yes, "2.40.0", true, true},
		{"old copy took over", no, "2.40.0", false, false},
		{"from source", nil, DevVersion, true, false},
		{"from source, update confirmed", yes, DevVersion, true, false},
	} {
		synced = nil
		if got := ConfirmStart(c.confirm, c.version); got != c.ok {
			t.Errorf("%s: %v", c.name, got)
		}
		if (len(synced) == 1 && synced[0] == c.version) != c.synced || len(synced) > 1 {
			t.Errorf("%s: synced %v", c.name, synced)
		}
	}
}
