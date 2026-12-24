package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Whether the pass a chained job goes on from still counts (job_chain_now.go).

// state asks for state of job id, from the CLI ("socket") or a browser.
func (cs *chainStarts) state(jt *jobsTest, as, id, state string) (int, string) {
	cs.t.Helper()
	body := map[string]any{"state": state}
	if as != "socket" {
		body["updated"] = got(cs.t, cs.a.jobs, id).Updated.Format(time.RFC3339Nano)
	}
	code, out := jt.do(as, http.MethodPatch, "/api/mux/jobs/"+id, body)
	c, _ := out["code"].(string)
	return code, c
}

// waits is what a round finds job id waits for, as the list shows it.
func (cs *chainStarts) waits(id string) []autoWait {
	cs.t.Helper()
	snap, err := cs.a.freshSnapshot(context.Background())
	if err != nil {
		cs.t.Fatal(err)
	}
	cs.a.chainRound(context.Background(), snap)
	return cs.a.viewJob(got(cs.t, cs.a.jobs, id)).AutoWaits
}

// The agent of a job whose check passed is resumed: that pass is over, for a
// job in review and one done, whoever sets it done, and what the agent spent
// stays spent.
func TestChainPassEndsOnceResumed(t *testing.T) {
	for _, as := range []string{"socket", "full"} {
		t.Run(as, func(t *testing.T) {
			cs, jt := newChainCLI(t)
			cs.a.dispatch.cfg.cur.Enabled = true
			stubUnattended(t, true)
			a := cs.add("feat/a")
			b := cs.add("feat/b", a)
			cs.start(a)
			agent := *got(t, cs.a.jobs, a).Agent
			cs.passes(a, "review")
			set(t, cs.a.jobs, a, func(j *job) {
				j.Agent = &agent
				j.Check.TurnTS, j.Check.Rounds, j.Check.Resumes = "2026-01-01T00:00:00Z", 2, 1
			})
			self := askSelfClaim()
			l := jobLease{At: time.Now(), PID: self.PID, ProcStart: self.ProcStart, Step: leaseTaken, Resume: true}
			if _, err := cs.a.jobs.takeLease(a, runDigest(got(t, cs.a.jobs, a)), l); err != nil {
				t.Fatal(err)
			}
			// Already while the resume is under way.
			if w := cs.waits(b); !slices.Equal(w, []autoWait{{a, chainWaitCheck}}) || cs.next() != "" {
				t.Errorf("being resumed: %v", w)
			}
			if _, err := cs.a.jobs.bindDispatched(a, agent, nil, true); err != nil {
				t.Fatal(err)
			}
			j := got(t, cs.a.jobs, a)
			if j.State != "active" || j.checkPassed() || j.Check.TurnTS == "" || j.Check.Rounds != 2 || j.Check.Resumes != 1 ||
				!slices.Contains(jobEventTextsOf(j, "check"), checkAgainEvent) {
				t.Errorf("resumed %s %+v", j.State, j.Check)
			}
			wt := j.Worktree.Dir
			gitIn(t, wt, "commit", "-q", "--allow-empty", "-m", "more")
			more := headOf(t, wt, "HEAD")
			if code, why := cs.state(jt, as, a, "done"); code != http.StatusOK {
				t.Fatalf("done = %d %s", code, why)
			}
			if as == "socket" {
				if w := cs.waits(b); len(w) != 1 || w[0].Job != a || cs.next() != "" {
					t.Errorf("goes on from a pass that is over: %v", w)
				}
				return
			}
			// The user's word: from the commit there is now, not the one that passed.
			if n := cs.next(); n != b {
				t.Fatalf("let through: next %q", n)
			}
			if jb := cs.start(b); jb.Dispatch.Tree == nil || jb.Dispatch.Tree.Base != more {
				t.Errorf("b %+v", jb.Dispatch)
			}
		})
	}
}

// Work in the worktree since its check passed keeps the next job waiting, with
// why, on every way it could start, until the worktree is back at the commit
// that passed or the user lets the job through from where it is now.
func TestChainWaitsForChangedWork(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, wt string){
		"a commit":       func(t *testing.T, wt string) { gitIn(t, wt, "commit", "-q", "--allow-empty", "-m", "asked in review") },
		"another branch": func(t *testing.T, wt string) { gitIn(t, wt, "checkout", "-q", "-b", "elsewhere") },
		"not committed": func(t *testing.T, wt string) {
			if err := os.WriteFile(filepath.Join(wt, "new"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		for _, state := range []string{"review", "done"} {
			t.Run(name+", "+state, func(t *testing.T) {
				cs, jt := newChainCLI(t)
				a := cs.add("feat/a")
				b := cs.add("feat/b", a)
				cs.start(a)
				cs.a.dispatch.cfg.cur.Enabled = true
				cs.start(a)
				passed := cs.passes(a, state)
				if n := cs.next(); n != b {
					t.Fatalf("passed: next %q", n)
				}
				wt := got(t, cs.a.jobs, a).Worktree.Dir
				change(t, wt)
				want := []autoWait{{a, chainWaitChanged}}
				if n := cs.next(); n != "" {
					t.Errorf("next %q", n)
				}
				if j := cs.start(b); j.State != "todo" || j.leasing() || len(cs.wm.bases) != 1 {
					t.Errorf("started %+v", j.Dispatch)
				}
				cs.a.dispatch.cfg.cur.Enabled = false
				if w := cs.waits(b); !slices.Equal(w, want) {
					t.Errorf("Automation off: waits %v", w)
				}
				if v := cs.a.viewJob(got(t, cs.a.jobs, b)); v.Ready || v.BlockedBy != blockWaitsOn {
					t.Errorf("ready: %q", v.BlockedBy)
				}
				if code, why := cs.ask(jt, b); code != http.StatusConflict || why != "chain_work_changed" {
					t.Errorf("start --job = %d %s", code, why)
				}
				// A command's done is not the user's word.
				if code, _ := cs.state(jt, "socket", a, "done"); code != http.StatusOK || got(t, cs.a.jobs, a).Cleared != nil {
					t.Errorf("done by a command = %d", code)
				}
				if w := cs.waits(b); !slices.Equal(w, want) {
					t.Errorf("done by a command: waits %v", w)
				}
				base := passed
				if name == "a commit" {
					base = headOf(t, wt, "HEAD")
				} else {
					if code, why := cs.state(jt, "full", a, "done"); code != http.StatusConflict || why != "chain_head_unread" {
						t.Errorf("let through = %d %s", code, why)
					}
					os.Remove(filepath.Join(wt, "new"))
					gitIn(t, wt, "checkout", "-q", "feat/a")
					if w := cs.waits(b); len(w) != 0 {
						t.Errorf("back at the commit that passed: waits %v", w)
					}
				}
				if code, why := cs.state(jt, "full", a, "done"); code != http.StatusOK {
					t.Fatalf("done = %d %s", code, why)
				}
				if c := got(t, cs.a.jobs, a).Cleared; (c != nil) != (name == "a commit") {
					t.Errorf("cleared %+v", c)
				}
				if v := cs.a.viewJob(got(t, cs.a.jobs, b)); len(v.AutoWaits) != 0 {
					t.Errorf("shown at once: waits %v", v.AutoWaits)
				}
				cs.a.dispatch.cfg.cur.Enabled = true
				if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != base {
					t.Errorf("b %+v, want %s", j.Dispatch, base)
				}
			})
		}
	}
}

// Once its worktree is cleaned up the commit that passed is what counts, also
// when something else is at that path since.
func TestChainWorktreeGone(t *testing.T) {
	for name, after := range map[string]func(wt string){
		"nothing there": func(string) {},
		"a folder":      func(wt string) { os.MkdirAll(wt, 0o700) },
	} {
		t.Run(name, func(t *testing.T) {
			cs := newChainStarts(t)
			a := cs.add("feat/a")
			b := cs.add("feat/b", a)
			cs.start(a)
			passed := cs.passes(a, "review")
			wt := got(t, cs.a.jobs, a).Worktree.Dir
			gitIn(t, cs.f.dir, "worktree", "remove", "--force", wt)
			after(wt)
			if n := cs.next(); n != b {
				t.Fatalf("next %q", n)
			}
			if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != passed {
				t.Errorf("b %+v", j.Dispatch)
			}
		})
	}
}

// What is there but is not its worktree, or cannot be told to be, is not taken
// for a worktree that was cleaned up.
func TestChainWorktreeReplaced(t *testing.T) {
	for name, after := range map[string]func(t *testing.T, wt string){
		"another repository": func(t *testing.T, wt string) {
			os.MkdirAll(wt, 0o700)
			gitIn(t, wt, "init", "-q")
		},
		"a broken link": func(t *testing.T, wt string) {
			os.MkdirAll(wt, 0o700)
			os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /nowhere\n"), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			cs, jt := newChainCLI(t)
			cs.a.dispatch.cfg.cur.Enabled = true
			a := cs.add("feat/a")
			b := cs.add("feat/b", a)
			cs.start(a)
			cs.passes(a, "review")
			wt := got(t, cs.a.jobs, a).Worktree.Dir
			gitIn(t, cs.f.dir, "worktree", "remove", "--force", wt)
			after(t, wt)
			if w := cs.waits(b); !slices.Equal(w, []autoWait{{a, chainWaitChanged}}) || cs.next() != "" {
				t.Errorf("waits %v", w)
			}
			if code, why := cs.state(jt, "full", a, "done"); code != http.StatusConflict || why != "chain_head_unread" {
				t.Errorf("let through = %d %s", code, why)
			}
		})
	}
}

// A worktree whose repository takes too long to read is not known to be gone,
// nor to have changed.
func TestChainWorktreeSlow(t *testing.T) {
	cr := passedRoutes(t)
	rr := newRootResolver(cr.agent.files.git)
	rr.resolved = newTTLCache[filesRoot](time.Hour)
	rr.resolved.do(cr.wt, func() (filesRoot, error) { return filesRoot{}, context.DeadlineExceeded })
	cr.agent.files.roots = rr
	if _, err := cr.agent.ownTree(t.Context(), cr.wt, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("read: %v", err)
	}
	cr.wantWait("too slow", chainWaitUnread)
}

// A job without a worktree has no commit: the next one starts from its own
// base, and the history says so.
func TestChainLetThroughWithoutWorktree(t *testing.T) {
	cs, jt := newChainCLI(t)
	cs.a.dispatch.cfg.cur.Enabled = true
	commitOn(t, cs.f.dir, "feat/a", "main")
	j, err := cs.a.jobs.create(job{Title: "a", State: "review", Workspace: "g", Repo: cs.f.dir})
	if err != nil {
		t.Fatal(err)
	}
	b := cs.add("feat/b", j.ID)
	if code, why := cs.state(jt, "full", j.ID, "done"); code != http.StatusOK {
		t.Fatalf("done = %d %s", code, why)
	}
	if ev := jobEventTextsOf(got(t, cs.a.jobs, j.ID), "check"); len(ev) != 1 || !strings.Contains(ev[0], "from their own base") {
		t.Errorf("events %q", ev)
	}
	if n := cs.next(); n != b {
		t.Fatalf("next %q", n)
	}
	if jb := cs.start(b); jb.Dispatch.Tree.Base != headOf(t, cs.f.dir, "main") || jb.Dispatch.Tree.From != "" {
		t.Errorf("b %+v", jb.Dispatch.Tree)
	}
}

// A pass kept without its repository never drops its commit for what the
// workspace shows now: the worktree tells the repository, else the commit
// itself, else the user decides.
func TestChainPassWithoutRepository(t *testing.T) {
	setup := func(t *testing.T) (cs *chainStarts, jt *jobsTest, a, b, passed string) {
		cs, jt = newChainCLI(t)
		cs.a.dispatch.cfg.cur.Enabled = true
		a = cs.add("feat/a")
		b = cs.add("feat/b", a)
		cs.start(a)
		passed = cs.passes(a, "done")
		set(t, cs.a.jobs, a, func(j *job) { j.Check.Repo, j.Repo = "", "/other" })
		return cs, jt, a, b, passed
	}
	drop := func(cs *chainStarts, a string) {
		gitIn(cs.t, cs.f.dir, "worktree", "remove", "--force", got(cs.t, cs.a.jobs, a).Worktree.Dir)
	}
	t.Run("its worktree tells", func(t *testing.T) {
		cs, _, _, b, passed := setup(t)
		if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != passed {
			t.Errorf("b %+v", j.Dispatch)
		}
	})
	t.Run("the commit tells", func(t *testing.T) {
		cs, _, a, b, passed := setup(t)
		drop(cs, a)
		if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != passed {
			t.Errorf("b %+v", j.Dispatch)
		}
	})
	t.Run("nothing tells", func(t *testing.T) {
		cs, jt, a, b, _ := setup(t)
		drop(cs, a)
		set(t, cs.a.jobs, a, func(j *job) { j.Check.Head = shaA })
		want := []autoWait{{a, chainWaitRepo}}
		if w := cs.waits(b); !slices.Equal(w, want) || cs.next() != "" {
			t.Errorf("waits %v", w)
		}
		if code, why := cs.ask(jt, b); code != http.StatusConflict || why != "chain_repo_unknown" {
			t.Errorf("start --job = %d %s", code, why)
		}
		// The user may still say it is done; that names no commit.
		if code, why := cs.state(jt, "full", a, "done"); code != http.StatusOK || got(t, cs.a.jobs, a).Cleared != nil {
			t.Errorf("done = %d %s", code, why)
		}
		if w := cs.waits(b); !slices.Equal(w, want) {
			t.Errorf("done: waits %v", w)
		}
	})
	t.Run("another repository", func(t *testing.T) {
		// Its worktree is of the repository it says: b's is another.
		for _, state := range []string{"review", "done"} {
			cs, _, a, b, _ := setup(t)
			other := worktreeRepo(t)
			set(t, cs.a.jobs, a, func(j *job) { j.State = state })
			set(t, cs.a.jobs, b, func(j *job) { j.Repo = other; approveNow(j) })
			f, _ := cs.a.jobs.file()
			snap, _ := cs.a.freshSnapshot(t.Context())
			head, waits, err := cs.a.chainNow(t.Context(), snap, f, got(t, cs.a.jobs, b))
			if err != nil || len(waits) != 0 || head != (chainHead{"", headOf(t, other, "HEAD")}) {
				t.Errorf("%s: %+v %v %v", state, head, waits, err)
			}
		}
	})
}

// What cannot be read starts nothing, and says so.
func TestChainWorkUnread(t *testing.T) {
	cs, jt := newChainCLI(t)
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	cs.a.dispatch.cfg.cur.Enabled = true
	cs.start(a)
	cs.passes(a, "review")
	files := cs.a.files
	cs.a.files = nil
	want := []autoWait{{a, chainWaitUnread}}
	if w := cs.waits(b); !slices.Equal(w, want) {
		t.Errorf("no git: waits %v", w)
	}
	if code, why := cs.ask(jt, b); code != http.StatusConflict || why != "chain_work_unread" {
		t.Errorf("start --job = %d %s", code, why)
	}
	// Its worktree gone and its repository not kept: b's cannot be read either.
	set(t, cs.a.jobs, a, func(j *job) { j.Check.Repo, j.Worktree, j.Dispatch.Tree = "", nil, nil })
	if w := cs.waits(b); !slices.Equal(w, want) {
		t.Errorf("no repository: waits %v", w)
	}
	cs.a.files = files
	if w := cs.waits(b); len(w) != 0 {
		t.Errorf("read again: waits %v", w)
	}
	// The base cannot be chosen: what was found before stays.
	cs.a.dispatch.chains.set(b, want)
	set(t, cs.a.jobs, a, func(j *job) { j.State, j.Check, j.Cleared = "done", nil, &jobCleared{} })
	cs.a.files = nil
	if w := cs.waits(b); !slices.Equal(w, want) {
		t.Errorf("no base: waits %v", w)
	}
}

func TestChainRefusal(t *testing.T) {
	for reason, code := range map[string]string{chainWaitMerge: "chain_unmerged", chainWaitChanged: "chain_work_changed",
		chainWaitUnread: "chain_work_unread", chainWaitRepo: "chain_repo_unknown", chainWaitCheck: "job_waits"} {
		if c := codeOr(chainRefusal(autoWait{"x1", reason}), ""); c != code {
			t.Errorf("%s = %s", reason, c)
		}
	}
	if err := chainRefusal(autoWait{"x1", chainWaitChanged}); !strings.HasPrefix(err.Error(), "job x1: ") || strings.Contains(errChainWorkChanged.Error(), "x1") {
		t.Errorf("%v", err)
	}
}

// passedRoutes is newChainRoutes whose job passed its check, its agent at rest.
func passedRoutes(t *testing.T) *chainRoutes {
	t.Helper()
	cr := newChainRoutes(t)
	cr.commit("a.txt")
	cr.say("assistant", "Did it.\nTERMOTE-JOB: done")
	cr.rounds(2)
	cr.want("review", checkPassed, "")
	return cr
}

func (cr *chainRoutes) round1() {
	cr.t.Helper()
	snap, err := cr.agent.freshSnapshot(cr.t.Context())
	if err != nil {
		cr.t.Fatal(err)
	}
	cr.agent.chainRound(cr.t.Context(), snap)
}

func (cr *chainRoutes) wantWait(what, reason string) {
	cr.t.Helper()
	cr.round1()
	want := "null"
	if reason != "" {
		want = `[{"job":"` + cr.id + `","reason":"` + reason + `"}]`
	}
	if w := cr.waitsOf(cr.next); w != want {
		cr.t.Errorf("%s: waits %s, want %s", what, w, want)
	}
}

// The agent goes on in review, asked by anyone: the pass is over at once, and
// the job goes back to the check, whose next pass the next job goes on from.
func TestChainAgentGoesOnInReview(t *testing.T) {
	logs := captureLog(t)
	cr := passedRoutes(t)
	cr.wantWait("passed", "")
	was := cr.job()
	setPaneStatus(cr.f, "working")
	cr.wantWait("at work again", chainWaitCheck)
	j := cr.want("active", "", "")
	if j.Check.TurnTS != was.Check.TurnTS || !slices.Contains(jobEventTextsOf(j, "check"), checkAgainEvent) || !strings.Contains(logs.String(), `job_check_again job="`+cr.id+`"`) {
		t.Errorf("given back: %+v", j.Check)
	}
	setPaneStatus(cr.f, "idle")
	cr.rounds(3)
	// The turn that passed does not pass again.
	cr.want("active", "", "")
	cr.commit("b.txt")
	cr.say("assistant", "More.\nTERMOTE-JOB: done")
	cr.rounds(2)
	if j := cr.want("review", checkPassed, ""); j.Check.Head == was.Check.Head {
		t.Error("the commit before passed again")
	}
	cr.wantWait("passed again", "")
}

// The rest that tells an agent went on, and where the job stays as it is, for
// the user.
func TestChainAgentWentOn(t *testing.T) {
	t.Run("somebody wrote to it", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.say("user", "also rename it")
		cr.wantWait("not begun yet", chainWaitCheck)
		cr.want("active", "", "")
	})
	t.Run("Automation off", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.agent.dispatch.cfg.cur.Enabled = false
		cr.say("assistant", "One more thing.")
		cr.wantWait("a later turn", chainWaitChanged)
		cr.want("review", checkPassed, "")
	})
	t.Run("not approved any more", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.edit(func(j *job) { j.Run.Approval = nil })
		cr.say("assistant", "One more thing.")
		cr.wantWait("a later turn", chainWaitChanged)
		cr.want("review", checkPassed, "")
	})
	t.Run("another agent's now", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.edit(func(j *job) { j.Dispatch.AgentKey = "other" })
		cr.say("assistant", "One more thing.")
		cr.wantWait("a later turn", chainWaitChanged)
		cr.want("review", checkPassed, "")
	})
	t.Run("an answer on its way", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.addAsk(map[string]any{"text": "rename it?", "job": cr.id})
		cr.wantWait("asked", "")
		q, _ := cr.agent.jobs.askByID("Q1")
		if err := cr.agent.jobs.changeFile(func(f *jobFile) error {
			i := slices.IndexFunc(f.Asks, func(a ask) bool { return a.ID == q.ID })
			f.Asks[i].State, f.Asks[i].AnsweredBy, f.Asks[i].Delivery = askAnswered, "pwa", deliveryPending
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		cr.wantWait("answered", chainWaitCheck)
	})
	t.Run("its agent cannot be read", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.agent.loc = nil
		cr.wantWait("no agent lookup", chainWaitUnread)
		cr.want("review", checkPassed, "")
	})
}

// The user's done lets the others go on from what there is now when the pass
// does not count any more, and records nothing while it does.
func TestChainLetThroughOverAPass(t *testing.T) {
	done := func(cr *chainRoutes) (int, map[string]any) {
		return cr.patch("full", cr.id, map[string]any{"state": "done"})
	}
	t.Run("it counts", func(t *testing.T) {
		cr := passedRoutes(t)
		if code, out := done(cr); code != http.StatusOK || cr.job().Cleared != nil {
			t.Errorf("= %d %v %+v", code, out, cr.job().Cleared)
		}
		cr.wantWait("done", "")
	})
	t.Run("work since", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.commit("b.txt")
		cr.wantWait("changed", chainWaitChanged)
		head, _ := cr.agent.treeHead(t.Context(), cr.wt)
		if code, out := done(cr); code != http.StatusOK {
			t.Fatalf("= %d %v", code, out)
		}
		if c := cr.job().Cleared; c == nil || c.Head != head || c.Repo != cr.repo {
			t.Errorf("cleared %+v", c)
		}
		if w := cr.waitsOf(cr.next); w != "null" {
			t.Errorf("shown at once: %s", w)
		}
		// Said again, it is said of the commit there is by then.
		cr.commit("c.txt")
		if code, _ := done(cr); code != http.StatusOK || cr.job().Cleared.Head == head {
			t.Errorf("again = %d %+v", code, cr.job().Cleared)
		}
	})
	t.Run("its agent went on, its worktree gone", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.say("user", "clean up")
		gitIn(t, cr.repo, "worktree", "remove", "--force", cr.wt)
		passed := cr.job().Check.Head
		if code, out := done(cr); code != http.StatusOK {
			t.Fatalf("= %d %v", code, out)
		}
		if c := cr.job().Cleared; c == nil || c.Head != passed || c.Repo != cr.repo {
			t.Errorf("cleared %+v", c)
		}
	})
	t.Run("work put back", func(t *testing.T) {
		cr := passedRoutes(t)
		os.WriteFile(filepath.Join(cr.wt, "b.txt"), []byte("b"), 0o600)
		cr.wantWait("changed", chainWaitChanged)
		os.Remove(filepath.Join(cr.wt, "b.txt"))
		if code, out := done(cr); code != http.StatusOK || cr.job().Cleared != nil {
			t.Fatalf("= %d %v %+v", code, out, cr.job().Cleared)
		}
		if w := cr.waitsOf(cr.next); w != "null" {
			t.Errorf("shown at once: %s", w)
		}
	})
	t.Run("its repository not kept, its worktree gone", func(t *testing.T) {
		legacy := func() *chainRoutes {
			cr := passedRoutes(t)
			cr.edit(func(j *job) { j.Check.Repo = "" })
			cr.say("user", "clean up")
			gitIn(t, cr.repo, "worktree", "remove", "--force", cr.wt)
			return cr
		}
		cr := legacy()
		passed := cr.job().Check.Head
		if code, out := done(cr); code != http.StatusOK {
			t.Fatalf("= %d %v", code, out)
		}
		if c := cr.job().Cleared; c == nil || c.Head != passed || c.Repo != cr.repo {
			t.Errorf("cleared %+v", c)
		}
		cr.wantWait("let through", "")
		for name, op := range map[string]func(cr *chainRoutes){
			"not in it": func(cr *chainRoutes) { cr.edit(func(j *job) { j.Check.Head = shaA }) },
			"no repository": func(cr *chainRoutes) {
				set(t, cr.agent.jobs, cr.next, func(j *job) { j.Repo = t.TempDir() })
			},
			"in two": func(cr *chainRoutes) {
				clone := filepath.Join(tempDirReal(t), "clone")
				gitIn(t, cr.repo, "clone", "-q", ".", clone)
				id := cr.todo("c", cr.id)
				set(t, cr.agent.jobs, id, func(j *job) { j.Repo = clone })
			},
		} {
			cr := legacy()
			op(cr)
			if code, out := done(cr); code != http.StatusConflict || out["code"] != "chain_head_unknown" || cr.job().State != "review" {
				t.Errorf("%s = %d %v %s", name, code, out["code"], cr.job().State)
			}
		}
	})
	t.Run("the panes cannot be read", func(t *testing.T) {
		cr := passedRoutes(t)
		cr.agent.m = unreadMux{cr.agent.m}
		if cr.agent.passReason(t.Context(), cr.job()) != chainWaitUnread {
			t.Error("counts though nothing was read")
		}
		if _, ok := cr.agent.vouchWork(t.Context(), cr.id)(cr.job(), cr.stored(cr.next)); ok {
			t.Error("vouched though nothing was read")
		}
		var l jobLease
		if err := cr.agent.chainLease(t.Context(), cr.stored(cr.next), &l); err == nil || l.Base != "" {
			t.Errorf("lease %+v %v", l, err)
		}
	})
}

// unreadMux is a backend whose panes cannot be read.
type unreadMux struct{ Mux }

func (unreadMux) Snapshot(context.Context) (Snapshot, error) {
	return Snapshot{}, errors.New("no backend")
}

// An agent that left after its check passed left its work as it was,
// and a ledger of a newer Termote is left alone.
func TestChainAgentLeft(t *testing.T) {
	cr := passedRoutes(t)
	cr.f.mu.Lock()
	cr.f.snap = Snapshot{Backend: cr.f.snap.Backend}
	cr.f.mu.Unlock()
	cr.wantWait("gone", "")
	raw, _ := os.ReadFile(filepath.Join(cr.dir, jobsFile))
	os.WriteFile(filepath.Join(cr.dir, jobsFile), bytes.Replace(raw, []byte(`{"v":5`), []byte(`{"v":99`), 1), 0o600)
	want := []autoWait{{cr.id, chainWaitChanged}}
	cr.agent.dispatch.chains.set(cr.next, want)
	cr.round1()
	if w := cr.agent.dispatch.chains.get(cr.next); !slices.Equal(w, want) {
		t.Errorf("a newer ledger: %v", w)
	}
}

// Removing a job a chained one waits on hands its commit over only while its
// pass counts.
func TestChainRemoveLooksAtTheWork(t *testing.T) {
	remove := func(cr *chainRoutes) {
		cr.t.Helper()
		cr.edit(func(j *job) { j.State = "done" })
		if code, out := cr.do("socket", http.MethodDelete, "/api/mux/jobs/"+cr.id, nil); code != http.StatusOK {
			cr.t.Fatalf("remove = %d %v", code, out)
		}
	}
	approve := func(cr *chainRoutes) { set(cr.t, cr.agent.jobs, cr.next, approveNow) }
	cr := passedRoutes(t)
	approve(cr)
	passed := cr.job().Check.Head
	remove(cr)
	if j := cr.stored(cr.next); !runApproved(j) || !slices.Equal(j.Run.AfterHeads, []string{passed}) {
		t.Errorf("counts: %+v", j.Run)
	}
	cr = passedRoutes(t)
	approve(cr)
	cr.commit("b.txt")
	remove(cr)
	if j := cr.stored(cr.next); j.Run.Approval != nil || j.Run.AfterHeads != nil {
		t.Errorf("changed: %+v", j.Run)
	}
	// Changed between the look and the removal: it was not that work.
	cr = passedRoutes(t)
	vouch := cr.agent.vouchWork(t.Context(), cr.id)
	was := cr.job()
	if sha, ok := vouch(was, cr.stored(cr.next)); !ok || sha != was.Check.Head {
		t.Errorf("vouched %q %v", sha, ok)
	}
	// The one waiting is in another repository by then: the commit is not its.
	set(t, cr.agent.jobs, cr.next, func(j *job) { j.Repo = "/other" })
	if _, ok := vouch(was, cr.stored(cr.next)); ok {
		t.Error("vouched for a job in another repository")
	}
	cr.edit(func(j *job) { j.Title = "other" })
	if _, ok := vouch(cr.job(), cr.stored(cr.next)); ok {
		t.Error("vouched for a job that changed")
	}
	if _, ok := cr.agent.vouchWork(t.Context(), "gone")(job{}, job{}); ok {
		t.Error("vouched for no job")
	}
}

// One approval gives one start, however many ask for it at once.
func TestChainOneStartAtOnce(t *testing.T) {
	cs, jt := newChainCLI(t)
	cs.a.dispatch.cfg.cur.Enabled = true
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	cs.bypassed(b)
	cs.start(a)
	cs.passes(a, "review")
	before := len(cs.f.typedLines())
	jb := got(t, cs.a.jobs, b)
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			if i%3 == 0 {
				cs.a.dispatchJob(t.Context(), jb)
				return
			}
			jt.do("socket", http.MethodPost, "/api/mux/jobs/"+b+"/run/start", map[string]any{"digest": runDigest(jb)})
		})
	}
	wg.Wait()
	if j := cs.settle(b); len(cs.f.typedLines())-before != 1 || !j.Dispatch.Used {
		t.Errorf("typed %d, %+v", len(cs.f.typedLines())-before, j.Dispatch)
	}
}

// What a command changes of an approved chained job ends its approval, and
// what no request may write of a job (its check, the user's word) is not kept.
func TestChainCommandsLoosenNothing(t *testing.T) {
	for name, body := range map[string]map[string]any{
		"prompt": {"prompt": "other"},
		"after":  {"after": []string{}},
		"base":   {"run": map[string]any{"kind": "claude", "branch": "feat/b", "base": "other", "afterCheck": true, "setup": "none"}},
	} {
		cs, jt := newChainCLI(t)
		b := cs.add("feat/b", cs.add("feat/a"))
		if code, _ := jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+b, body); code != http.StatusOK || runApproved(got(t, cs.a.jobs, b)) {
			t.Errorf("%s = %d, still approved", name, code)
		}
	}
	cs, jt := newChainCLI(t)
	cs.a.dispatch.cfg.cur.Enabled = true
	a := cs.add("feat/a")
	b := cs.add("feat/b", a)
	jt.do("socket", http.MethodPatch, "/api/mux/jobs/"+a, map[string]any{"state": "done",
		"cleared": map[string]any{"head": shaA, "by": "x"}, "check": map[string]any{"state": "passed", "head": shaA}})
	if j := got(t, cs.a.jobs, a); j.State != "done" || j.Cleared != nil || j.Check != nil || cs.next() == b {
		t.Errorf("kept: %+v", j)
	}
}

// A job of a schedule or a trigger is approved with it, never in a chain.
func TestChainRefusesADerivedJob(t *testing.T) {
	cr := newChainRoutes(t)
	d := cr.todo("derived")
	set(t, cr.agent.jobs, d, func(j *job) {
		j.Run.Check = false
		j.Run.ApprovedFrom = &jobRunSource{Source: scheduleSource, ID: "x", Digest: "y"}
	})
	if code, out := cr.approveAll("full", cr.entryOf(d)); code != http.StatusConflict || refusedCodes(out)[d] != "run_bound" {
		t.Errorf("= %d %v", code, out)
	}
}

func TestAutoWaitTextOfChangedWork(t *testing.T) {
	for reason, words := range map[string]string{chainWaitChanged: "changed since its check passed", chainWaitUnread: "cannot be read now",
		chainWaitRepo: "was not kept"} {
		if s := autoWaitText(autoWait{"x1", reason}); !strings.HasPrefix(s, "job x1, ") || !strings.Contains(s, words) {
			t.Errorf("%s = %s", reason, s)
		}
	}
}

// through writes the worktree of the job, not started a check yet, as another
// path to it, as a backend may name it.
func (cr *chainRoutes) through(dir string) {
	cr.t.Helper()
	if dir == cr.wt {
		cr.t.Fatalf("%s is no other path", dir)
	}
	cr.edit(func(j *job) { j.Worktree.Dir, j.Dispatch.Tree.Dir = dir, dir })
}

// checkedThrough: a worktree known by another path to it (from other) is
// checked, and goes on being the one that passed until something is committed
// in it or it is gone.
func checkedThrough(t *testing.T, other func(t *testing.T, dir string) string) {
	t.Helper()
	cr := newChainRoutes(t)
	cr.through(other(t, cr.wt))
	cr.commit("a.txt")
	cr.say("assistant", "Did it.\nTERMOTE-JOB: done")
	cr.rounds(2)
	cr.want("review", checkPassed, "")
	cr.wantWait("passed", "")
	cr.commit("b.txt")
	cr.wantWait("a commit since", chainWaitChanged)
	gitIn(t, cr.repo, "worktree", "remove", "--force", cr.wt)
	cr.wantWait("cleaned up", "")
}

func TestChainWorktreeThroughALink(t *testing.T) { checkedThrough(t, linkTo) }

// A path that now leads to another folder is not the worktree that passed,
// though it is one of the same repository.
func TestChainLinkMoved(t *testing.T) {
	for name, target := range map[string]func(cr *chainRoutes) string{
		"another worktree": func(cr *chainRoutes) string {
			dir := filepath.Join(tempDirReal(t), "other")
			gitIn(t, cr.repo, "worktree", "add", "-q", "-b", "other", dir, "feat/job")
			return dir
		},
		"the main checkout": func(cr *chainRoutes) string { return cr.repo },
		"a clone": func(cr *chainRoutes) string {
			dir := filepath.Join(tempDirReal(t), "clone")
			gitIn(t, cr.repo, "clone", "-q", ".", dir)
			gitIn(t, dir, "worktree", "add", "-q", "-b", "feat/job", dir+"-wt", "origin/feat/job")
			return dir + "-wt"
		},
	} {
		t.Run(name, func(t *testing.T) {
			cr := passedRoutes(t)
			link := linkTo(t, cr.wt)
			cr.through(link)
			cr.wantWait("its own", "")
			os.Remove(link)
			if err := os.Symlink(target(cr), link); err != nil {
				t.Fatal(err)
			}
			cr.agent.files.roots = newRootResolver(cr.agent.files.git)
			cr.wantWait(name, chainWaitChanged)
		})
	}
}

// The repository written as another path to it takes no commit from the next
// job, of a pass or of work the user let through.
func TestChainRepoThroughALink(t *testing.T) {
	dir := tempDirReal(t)
	link := linkTo(t, dir)
	sha := strings.Repeat("a", 40)
	pass := job{State: "done", Check: &jobCheck{State: checkPassed, Head: sha, Repo: dir}}
	cleared := job{State: "done", Cleared: &jobCleared{Head: sha, Repo: dir}}
	a := &agentAPI{}
	for name, p := range map[string]job{"pass": pass, "let through": cleared} {
		for repo, want := range map[string]string{dir: sha, link: sha, tempDirReal(t): ""} {
			if got := chainFrom(p, job{Repo: repo}, sha); got != want {
				t.Errorf("%s: chainFrom in %s = %q", name, repo, got)
			}
			if got, why := a.workNow(t.Context(), Snapshot{}, nil, p, job{Repo: repo}); got != want || why != "" {
				t.Errorf("%s: workNow in %s = %q %q", name, repo, got, why)
			}
		}
	}
}

// Nothing is looked up in a folder of another computer.
func TestChainWorktreeRemote(t *testing.T) {
	cr := passedRoutes(t)
	cr.agent.files.roots.windows = true
	if _, err := cr.agent.ownTree(t.Context(), `\\termote-test.invalid\share`, nil); err != errWorktreeChanged {
		t.Errorf("a share: %v", err)
	}
	if _, problem, err := cr.agent.checkTree(t.Context(), dispatchTree{Dir: `\\termote-test.invalid\share`}, cr.repo, nil); err != nil || problem != checkWorktreeGone {
		t.Errorf("the check of a share: %q %v", problem, err)
	}
}

// Of two in review, one whose repository was not kept takes the place of the
// other only when its worktree is in the waiting job's.
func TestChainTwoInReviewOneUnsure(t *testing.T) {
	for _, c := range []struct {
		name  string
		first bool // the unsure one is the first waited on
		other bool // and in another repository
	}{
		{"first, another repository", true, true},
		{"second, another repository", false, true},
		{"first, the same", true, false},
		{"second, the same", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs, _ := newChainCLI(t)
			cs.a.dispatch.cfg.cur.Enabled = true
			known, unsure := cs.add("feat/known"), cs.add("feat/unsure")
			cs.start(known)
			passed := cs.passes(known, "review")
			if j := cs.start(unsure); j.State != "active" || j.Worktree == nil {
				t.Fatalf("unsure %s %+v", j.State, j.Dispatch)
			}
			cs.passes(unsure, "review")
			set(t, cs.a.jobs, unsure, func(j *job) {
				j.Check.Repo = ""
				if c.other {
					repo := worktreeRepo(t)
					wt := filepath.Join(tempDirReal(t), "wt")
					gitIn(t, repo, "worktree", "add", "-q", "-b", "x", wt)
					j.Check.Head, j.Worktree = headOf(t, wt, "HEAD"), &jobTree{Dir: wt, Branch: "x"}
				}
			})
			after := []string{known, unsure}
			if c.first {
				slices.Reverse(after)
			}
			b := cs.add("feat/b", after...)
			if !c.other {
				if w := cs.waits(b); !slices.Equal(w, []autoWait{{after[1], chainWaitDone}}) || cs.next() != "" {
					t.Errorf("waits %v", w)
				}
				return
			}
			if w := cs.waits(b); len(w) != 0 || cs.next() != b {
				t.Errorf("waits %v", w)
			}
			if j := cs.start(b); j.State != "active" || j.Dispatch.Tree.Base != passed {
				t.Errorf("b %+v", j.Dispatch)
			}
		})
	}
}
