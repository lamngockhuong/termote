package main

import (
	"errors"
	"maps"
	"testing"
)

// orderPanes is a listing: tab-bar plugin, then terminals 0 (/a), 1 (/b), 2 (/c).
func orderPanes() []zellijPaneInfo {
	return []zellijPaneInfo{
		{ID: 0, IsPlugin: true},
		{ID: 0, Cwd: "/a"},
		{ID: 2, Cwd: "/c"},
		{ID: 1, Cwd: "/b"},
	}
}

// orderKids are the server's children: the shells of 0, 1, 2 (listed out of
// order) and a command a plugin runs (no terminal).
func orderKids() []zellijChild {
	return []zellijChild{
		{pid: 300, start: 3000, leader: true, cwd: "/c"},
		{pid: 100, start: 1000, leader: true, cwd: "/a"},
		{pid: 999, start: 1500, cwd: "/a"},
		{pid: 200, start: 2000, leader: true, cwd: "/b"},
	}
}

func noEnviron(int) ([]string, bool) { return nil, true }

func TestZellijMatchByOrder(t *testing.T) {
	got, err := zellijMatchByOrder(orderPanes(), orderPanes(), orderKids(), noEnviron)
	want := map[int]int{0: 100, 1: 200, 2: 300}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}

	// An exited pane has no process; it is skipped, the others still match.
	panes := orderPanes()
	panes[3].Exited = true
	kids := orderKids()[:3]
	got, err = zellijMatchByOrder(panes, panes, kids, noEnviron)
	if want := map[int]int{0: 100, 2: 300}; err != nil || !maps.Equal(got, want) {
		t.Errorf("exited pane: got %v %v, want %v", got, err, want)
	}

	// Environments that can be read and name the right pane.
	env := func(pid int) ([]string, bool) {
		return []string{"ZELLIJ_PANE_ID=" + map[int]string{100: "0", 200: "1", 300: "2"}[pid]}, true
	}
	if _, err := zellijMatchByOrder(orderPanes(), orderPanes(), orderKids(), env); err != nil {
		t.Errorf("matching environments: %v", err)
	}
}

// Every doubt fails the whole session: no pane is ever given another's shell.
func TestZellijMatchByOrderRefuses(t *testing.T) {
	cases := map[string]func(before, after *[]zellijPaneInfo, kids *[]zellijChild, env *func(int) ([]string, bool)){
		"command pane running": func(b, a *[]zellijPaneInfo, _ *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*b)[2].TerminalCommand, (*a)[2].TerminalCommand = "make", "make"
		},
		"pane closed between listings": func(_, a *[]zellijPaneInfo, _ *[]zellijChild, _ *func(int) ([]string, bool)) {
			*a = (*a)[:3]
		},
		"pane closed and one opened between listings": func(_, a *[]zellijPaneInfo, _ *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*a)[3] = zellijPaneInfo{ID: 3, Cwd: "/b"}
		},
		"pane exited between listings": func(_, a *[]zellijPaneInfo, _ *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*a)[3].Exited = true
		},
		"process gone before Zellij noticed": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			*k = (*k)[:3]
		},
		"process a zombie": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*k)[3].leader = false
		},
		"unlisted process": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			*k = append(*k, zellijChild{pid: 400, start: 4000, leader: true, cwd: "/d"})
		},
		"same start": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*k)[3].start = 1000
		},
		"directory differs": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*k)[3].cwd = "/elsewhere"
		},
		"directory unknown": func(b, a *[]zellijPaneInfo, _ *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*b)[1].Cwd, (*a)[1].Cwd = "", ""
		},
		// Pane 1 was respawned after pane 2 (a rerun): the order no longer
		// follows the ids, and the directories catch it.
		"order not by id": func(_, _ *[]zellijPaneInfo, k *[]zellijChild, _ *func(int) ([]string, bool)) {
			(*k)[3].start = 5000
		},
		"environment names another pane": func(_, _ *[]zellijPaneInfo, _ *[]zellijChild, e *func(int) ([]string, bool)) {
			*e = func(pid int) ([]string, bool) {
				if pid == 200 {
					return []string{"ZELLIJ_PANE_ID=2"}, true
				}
				return nil, true
			}
		},
	}
	for name, change := range cases {
		before, after, kids, env := orderPanes(), orderPanes(), orderKids(), noEnviron
		change(&before, &after, &kids, &env)
		if got, err := zellijMatchByOrder(before, after, kids, env); !errors.Is(err, errZellijOrder) {
			t.Errorf("%s: got %v %v, want refused", name, got, err)
		}
	}
}

func TestZellijOrderVerified(t *testing.T) {
	for v, want := range map[[3]int]bool{
		{0, 45, 0}: true, {0, 45, 1}: true, {0, 46, 1}: true,
		{0, 44, 3}: false, {0, 47, 0}: false, {1, 45, 0}: false,
	} {
		if zellijOrderVerified(v) != want {
			t.Errorf("%v: got %v", v, !want)
		}
	}
}

func TestParseLsofCwds(t *testing.T) {
	out := "p12\nfcwd\nn/Users/me/a b\np34\nfcwd\nn/\n"
	got := parseLsofCwds(out)
	if want := map[int]string{12: "/Users/me/a b", 34: "/"}; !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
