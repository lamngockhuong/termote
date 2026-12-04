package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

// On Herdr, the herdr-worktree-setup plugin may set worktrees up too: it
// runs on every worktree.created. Termote says so (in the form and at the
// head of each log) and never stops or changes it.

const (
	herdrSetupPluginID = "lamngockhuong.worktree-setup"
	// herdrRepoSetupFile is the plugin's own config at a repository's top:
	// with it, both run their commands.
	herdrRepoSetupFile  = ".herdr-worktree.toml"
	herdrPluginCacheFor = 60 * time.Second
	herdrPluginOutMost  = 64 << 10
)

// herdrPluginState is what the PWA and the log are told of the plugin.
type herdrPluginState struct {
	Enabled    bool `json:"enabled"`
	RepoConfig bool `json:"repoConfig"`
}

// herdrPluginProbe asks `herdr plugin list` (argv, the server's socket,
// bounded output) whether the plugin is on, remembering the answer for
// herdrPluginCacheFor. An answer it cannot read counts as off, logged once.
type herdrPluginProbe struct {
	socket string
	now    func() time.Time
	run    func(ctx context.Context, socket string) ([]byte, error)

	mu      sync.Mutex
	at      time.Time
	enabled bool
	warned  bool
}

func newHerdrPluginProbe(socket string) *herdrPluginProbe {
	return &herdrPluginProbe{socket: socket, now: time.Now, run: herdrPluginList}
}

// herdrPluginList runs herdr plugin list --json for the setup plugin.
func herdrPluginList(ctx context.Context, socket string) ([]byte, error) {
	bin, err := herdrResolveBin(herdrBin)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, muxTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "plugin", "list", "--json", "--plugin", herdrSetupPluginID)
	cmd.Env = herdrServerEnv(socket)
	cmd.Stdin = nil
	var out limitedBuffer
	out.max = herdrPluginOutMost
	cmd.Stdout = &out
	cmd.SysProcAttr = setupSysProcAttr()
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	if out.over {
		return nil, errors.New("the plugin list is too long")
	}
	return out.Bytes(), nil
}

// parseHerdrPluginList reads the JSON answer: whether the setup plugin is
// listed enabled.
func parseHerdrPluginList(raw []byte) (bool, error) {
	var ans struct {
		Result *struct {
			Plugins []struct {
				PluginID string `json:"plugin_id"`
				Enabled  bool   `json:"enabled"`
			} `json:"plugins"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &ans); err != nil {
		return false, err
	}
	if ans.Result == nil {
		return false, errors.New("no result")
	}
	for _, p := range ans.Result.Plugins {
		if p.PluginID == herdrSetupPluginID && p.Enabled {
			return true, nil
		}
	}
	return false, nil
}

// pluginEnabled reports whether the setup plugin is on.
func (p *herdrPluginProbe) pluginEnabled(ctx context.Context) bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.at.IsZero() && p.now().Sub(p.at) < herdrPluginCacheFor {
		return p.enabled
	}
	raw, err := p.run(ctx, p.socket)
	enabled := false
	if err == nil {
		enabled, err = parseHerdrPluginList(raw)
	}
	if err != nil && !p.warned {
		p.warned = true
		log.Printf("worktree setup: cannot tell whether the Herdr plugin %s is on: %v", herdrSetupPluginID, err)
	}
	p.at, p.enabled = p.now(), enabled
	return enabled
}

// state is the plugin's state for the repository whose main checkout is
// main: a .herdr-worktree.toml there is only looked at (Lstat through a
// root), never read.
func (p *herdrPluginProbe) state(ctx context.Context, main string) *herdrPluginState {
	if p == nil {
		return nil
	}
	st := &herdrPluginState{Enabled: p.pluginEnabled(ctx)}
	if st.Enabled && main != "" {
		if r, err := os.OpenRoot(main); err == nil {
			_, err := r.Lstat(herdrRepoSetupFile)
			st.RepoConfig = err == nil || !errors.Is(err, fs.ErrNotExist)
			r.Close()
		}
	}
	return st
}

// logLines are the lines a run's log starts with about the plugin.
func (st *herdrPluginState) logLines() []string {
	if st == nil || !st.Enabled {
		return nil
	}
	out := []string{"note: the Herdr plugin " + herdrSetupPluginID + " is on; it sets up every new worktree too"}
	if st.RepoConfig {
		out = append(out, "note: this repository has "+herdrRepoSetupFile+", so its commands may run twice (the plugin's and Termote's)")
	}
	return out
}
