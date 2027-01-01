package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// termote backend switch: Termote runs another backend from now on, and
// herdr-core and Herdr get the workspaces of the one it leaves (their tabs,
// names, folders and splits; backend_layout.go reads them,
// cli_backend_recreate.go makes them). Programs, their output and the backend
// left are never touched, but for the idle agents the user chose to take along
// (cli_switch_agents.go). Going back to the backend a move came from, or to
// tmux or Zellij, changes the backend only.

// switchResult is switch --json. With --dry-run the counts are what would be
// made, without it what was.
type switchResult struct {
	Backend  string `json:"backend"`
	Name     string `json:"name"`
	From     string `json:"from"`
	FromName string `json:"fromName"`
	OK       bool   `json:"ok"`
	DryRun   bool   `json:"dryRun,omitempty"`
	// Back: only the backend changes, nothing is made. Stay counts the
	// workspaces that are only in the backend left.
	Back bool `json:"back"`
	Stay int  `json:"stay"`
	// Resume: the last move to Backend was cut short and goes on.
	Resume bool `json:"resume,omitempty"`
	Groups int  `json:"workspaces"`
	Tabs   int  `json:"tabs"`
	Panes  int  `json:"panes"`
	// Kept are the workspaces an earlier move made that are still there.
	Kept int `json:"kept"`
	// AsTabs are the panes that became a tab of their own, Unnamed the tabs
	// whose name, or a pane's, could not be given.
	AsTabs  int `json:"asTabs"`
	Unnamed int `json:"unnamed,omitempty"`
	// Left are the terminals that belong to no workspace.
	Left    int             `json:"left,omitempty"`
	Skipped []switchSkipped `json:"skipped"`
	Running []switchRunning `json:"running"`
	// Agents are the agents of the backend left and what becomes of each: with
	// --dry-run what would if they came along, without it only when they did.
	// Links counts what follows them.
	Agents []switchAgentResult `json:"agents,omitempty"`
	Links  relinked            `json:"links,omitzero"`
	// taking: agents go along, so not every one stays.
	taking bool
	// shown are the agents as the user is told of them.
	shown []*switchAgent
	// staying are the agents that were not chosen.
	staying []*switchAgent
	// Install is what is installed first; empty: it is here.
	Install []string `json:"install,omitempty"`
	// version is what Backend is, or will be once installed.
	version string
	Code    string `json:"code,omitempty"`
	Error   string `json:"error,omitempty"`
	// Cause is why it is rolled_back or unfinished, one line without what
	// became of the move: the app says that in its own words.
	Cause string `json:"cause,omitempty"`
}

// switchSkipped is a pane that is not recreated, and why (a code).
type switchSkipped struct {
	Workspace string `json:"workspace"`
	Folder    string `json:"folder"`
	Reason    string `json:"reason"`
}

// switchRunning is an agent or a program that goes on in the backend left.
type switchRunning struct {
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
	Agent     bool   `json:"agent"`
	Status    string `json:"status,omitempty"`
	// Tab tells it from others of the same name in the workspace, else "".
	Tab string `json:"tab,omitempty"`
	// CanMove: this agent stays only when agents are not taken along; one that
	// is taken along is not listed.
	CanMove bool `json:"canMove,omitempty"`
}

// backendOffer is where the user can move from the saved backend: To, the
// preferred first, from tmux, psmux or Zellij; Back, the backend they came
// from; Resume, a move to the saved one that was cut short.
type backendOffer struct {
	To     []string `json:"to"`
	Back   string   `json:"back,omitempty"`
	Resume bool     `json:"resume,omitempty"`
}

func (c *cli) switchOffer(l backendListing) *backendOffer {
	o := &backendOffer{To: []string{}}
	if !receives(l.Saved) {
		for _, b := range l.Backends {
			if receives(b.ID) && (b.Usable || b.Install != nil && b.Install.Action == muxActionButton) {
				o.To = append(o.To, b.ID)
			}
		}
	}
	rec, err := c.loadSwitchRecord()
	if err != nil {
		return o
	}
	at := ""
	for _, m := range rec.Moves {
		// A way back cut short while agents went along goes on too.
		o.Resume = o.Resume || m.From == l.Saved && m.Back != nil && !m.Back.Done
		if m.To != l.Saved {
			continue
		}
		o.Resume = o.Resume || !m.Done
		if i := slices.IndexFunc(l.Backends, func(b backendInfo) bool { return b.ID == m.From }); m.At >= at && i >= 0 && l.Backends[i].Usable {
			o.Back, at = m.From, m.At
		}
	}
	return o
}

// switchOptions: agents takes idle agents along; --yes alone does not.
type switchOptions struct{ dryRun, yes, agents bool }

func (c *cli) backendSwitch(args []string) error {
	asJSON, o := false, switchOptions{}
	fs := c.newFlagSet("backend switch")
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&o.yes, "yes", false, "")
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.BoolVar(&o.agents, "agents", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 || backendCommand(pos[0]) == "" {
		return usageError(backendUsage)
	}
	mux := pos[0]
	res := switchResult{Backend: mux, Name: c.backendName(mux), DryRun: o.dryRun, Skipped: []switchSkipped{}, Running: []switchRunning{}}
	out := c.out
	if asJSON {
		// Only the result goes to stdout.
		c.out = c.errOut
	}
	err = c.switchBackend(mux, o, &res)
	c.out = out
	if !asJSON {
		return err
	}
	res.OK = err == nil
	if err != nil {
		res.Error, res.Code = err.Error(), backendCodes[backendFailed]
		var ee *exitError
		if errors.As(err, &ee) && backendCodes[ee.code] != "" {
			res.Code, res.Cause = backendCodes[ee.code], ee.cause
			err = &exitError{code: ee.code}
		} else {
			err = &exitError{code: backendFailed}
		}
	}
	if jerr := c.backendJSON(res); jerr != nil {
		return jerr
	}
	return err
}

// receives: a move makes workspaces in mux. The others are only gone back to.
func receives(mux string) bool { return mux == "hc" || mux == "herdr" }

func (c *cli) switchBackend(mux string, o switchOptions, res *switchResult) error {
	refuse := func(err error) error { return backendErr(backendRefused, "%v", err) }
	host := c.backendMachine()
	switch {
	case mux == "zellij" && c.goos == "windows":
		return refuse(errZellijWindows)
	case host.container:
		return backendErr(backendRefused, "this is a container: its backend comes with its image (termote container up --mux <backend>)")
	case host.root:
		return backendErr(backendRefused, "run it as your own user, not as root and not with sudo")
	}
	unlock, err := c.lockSwitch()
	if err != nil {
		return refuse(err)
	}
	defer unlock()
	saved, err := c.loadConfig()
	if err != nil {
		return refuse(fmt.Errorf("cannot read %s: %v", c.configFile(), err))
	}
	if saved == nil || c.installedSupervisor() == nil {
		return refuse(errNotSetUp)
	}
	from := saved.Mux
	if from == "" {
		from = "tmux"
	}
	res.From, res.FromName = from, c.backendName(from)
	if err := validateMux(mux, saved.NoAuth, saved.HerdrAllowNoAuth, saved.HcAllowNoAuth); err != nil {
		return backendErr(backendRefused, "sign-in is off, so everyone who reaches Termote would reach every terminal of %s; turn sign-in on (termote restart --no-auth=false), or accept that with: termote restart --allow-%s-no-auth", res.Name, mux)
	}
	rec, err := c.loadSwitchRecord()
	if err != nil {
		return refuse(err)
	}
	if from == mux {
		return c.finishSwitch(saved, rec, o, res)
	}
	now := c.backendState(mux)
	res.version = now.Version
	if !now.Usable {
		if now.Installed {
			return backendErr(backendRefused, "%s", now.Problem)
		}
		if err := c.planSwitchInstall(mux, res); err != nil {
			return err
		}
	} else if err := c.checkSwitch(mux); err != nil {
		return refuse(err)
	}
	res.Back = !receives(mux) || rec.move(mux, from) != nil
	port := c.savedPort(saved)
	// The agents are read only when somebody is told of them or takes them.
	l, err := c.fetchLayout(port, o.agents || o.dryRun || !o.yes && c.interactive)
	if err == nil && l.Backend != from {
		err = fmt.Errorf("the running Termote uses %s, but %s is saved; run: termote restart", c.backendName(l.Backend), res.FromName)
	}
	if err != nil {
		if !res.Back || o.agents {
			return refuse(fmt.Errorf("the workspaces of %s could not be read: %v", res.FromName, err))
		}
		c.warnf("What runs in %s could not be read: %v", res.FromName, err)
		l = backendLayout{Backend: from}
	}
	if o.agents && !l.AgentsRead {
		return refuse(errors.New("the running Termote is older and cannot take agents along; run: termote restart"))
	}
	last, came := rec.move(from, mux), rec.move(mux, from)
	move := newSwitchMove(l, mux, last)
	shown := c.planAgents(port, l, res.Back, came)
	res.taking, res.shown = o.agents, shown
	c.previewSwitch(l, move, came, res)
	c.printAgents(res, shown, o.agents)
	c.warnAdrift(last)
	if o.dryRun {
		c.setAgents(res, shown)
		return nil
	}
	if err := c.askSwitch(o, "Move to "+res.Name+"?"); err != nil {
		return err
	}
	if err := c.askAgents(&o, len(chosenAgents(shown))); err != nil {
		return err
	}
	if len(res.Install) > 0 {
		if err := c.installBackend(mux, true, &backendResult{}); err != nil {
			return err
		}
		if err := c.checkSwitch(mux); err != nil {
			return refuse(err)
		}
	}
	var hold *switchHold
	var chosen []*switchAgent
	if o.agents {
		var release func()
		if hold, release, err = c.takeHold(); err != nil {
			return backendErr(backendFailed, "nothing was changed: agents cannot be kept still: %v", err)
		}
		defer release()
		if chosen, err = c.chooseAgents(port, from, shown, res.Back, came, hold, res); err != nil {
			return refuse(err)
		}
	}
	goesBack := res.Back && len(chosen) > 0
	var lastBack *switchBack
	if goesBack {
		lastBack, came.Back = came.Back, &switchBack{At: time.Now().UTC().Format(time.RFC3339), Agents: chosen}
	}
	if !res.Back {
		move.At = time.Now().UTC().Format(time.RFC3339)
		move.take(chosen)
		rec.put(move)
	}
	if !res.Back || goesBack {
		if err := c.saveSwitchRecord(rec); err != nil {
			return backendErr(backendFailed, "nothing was changed: the record of the move could not be saved: %v", err)
		}
	}
	c.infof("Changing from %s to %s...", res.FromName, res.Name)
	if err := c.runBackend(mux); err != nil {
		if !res.Back && last != nil {
			rec.put(last)
		} else if !res.Back {
			rec.drop(move)
		}
		if goesBack {
			came.Back = lastBack
		}
		if !res.Back || goesBack {
			if serr := c.saveSwitchRecord(rec); serr != nil {
				c.warnf("The record of the move could not be put back: %v", serr)
			}
		}
		return err
	}
	c.auditToServerLog(auditLine("backend_switch", "from", from, "to", mux, "back", res.Back, "by", "cli"))
	if res.Back {
		c.infof("Termote uses %s now; %s runs on as it was", res.Name, res.FromName)
		if o.agents {
			return c.takeBack(port, rec, came, hold, res)
		}
		return nil
	}
	return c.makeMove(port, rec, move, hold, res)
}

// finishSwitch goes on with a move to the backend Termote uses already.
func (c *cli) finishSwitch(saved *savedConfig, rec *switchRecord, o switchOptions, res *switchResult) error {
	var move, came *switchMove
	for _, m := range rec.Moves {
		if m.To == res.Backend && !m.Done && receives(m.To) {
			move = m
		}
		if m.From == res.Backend && m.Back != nil && !m.Back.Done && (came == nil || m.Back.At > came.Back.At) {
			came = m
		}
	}
	// The one begun last goes on.
	if move != nil && came != nil {
		if came.Back.At > move.At {
			move = nil
		} else {
			came = nil
		}
	}
	if came != nil {
		return c.finishBack(saved, rec, came, o, res)
	}
	if move == nil {
		return backendErr(backendRefused, "Termote uses %s already", res.Name)
	}
	res.Resume, res.From, res.FromName = true, move.From, c.backendName(move.From)
	res.version = c.backendState(res.Backend).Version
	c.previewSwitch(backendLayout{Backend: move.From}, move, nil, res)
	hold, release, err := c.finishAgents(saved, move.Agents, "Go on with the move to "+res.Name+"?", o, res)
	if err != nil || o.dryRun {
		return err
	}
	defer release()
	return c.makeMove(c.savedPort(saved), rec, move, hold, res)
}

// finishBack goes on with a way back that takes agents along.
func (c *cli) finishBack(saved *savedConfig, rec *switchRecord, came *switchMove, o switchOptions, res *switchResult) error {
	res.Resume, res.Back, res.From, res.FromName = true, true, came.To, c.backendName(came.To)
	res.version = c.backendState(res.Backend).Version
	c.previewSwitch(backendLayout{Backend: came.To}, nil, came, res)
	hold, release, err := c.finishAgents(saved, came.Back.Agents, "Go on with the move to "+res.Name+"?", o, res)
	if err != nil || o.dryRun {
		return err
	}
	defer release()
	return c.takeBack(c.savedPort(saved), rec, came, hold, res)
}

// finishAgents asks before a move cut short goes on, with the agents of list
// it still has to take, and starts Termote when it does not run. Those ended
// already always go on; the others only when that is chosen again.
func (c *cli) finishAgents(saved *savedConfig, list []*switchAgent, question string, o switchOptions, res *switchResult) (*switchHold, func(), error) {
	left := slices.DeleteFunc(slices.Clone(list), func(a *switchAgent) bool { return a.settled() })
	c.printAgents(res, left, o.agents)
	c.printAdrift(res, left)
	if o.dryRun {
		for _, a := range left {
			res.Agents = append(res.Agents, c.agentResult(a, agentMoves))
		}
		return nil, nil, nil
	}
	if err := c.askSwitch(o, question); err != nil {
		return nil, nil, err
	}
	if err := c.askAgents(&o, len(chosenAgents(left))); err != nil {
		return nil, nil, err
	}
	hold, release := (*switchHold)(nil), func() {}
	if len(left) > 0 {
		var err error
		if hold, release, err = c.takeHold(); err == nil {
			for _, a := range left {
				hold.Panes = append(hold.Panes, a.Pane)
			}
			err = c.saveHold(hold)
		}
		if err != nil {
			release()
			return nil, nil, backendErr(backendFailed, "nothing was changed: agents cannot be kept still: %v", err)
		}
	}
	if !o.agents {
		for _, a := range chosenAgents(left) {
			a.State, a.Why = agentStays, staysNotAsked
			res.staying = append(res.staying, a)
		}
	}
	port := c.savedPort(saved)
	if h, _ := c.fetchHealth(port); h.Status != "ok" {
		if err := c.startForSwitch(port, res.Backend); err != nil {
			release()
			return nil, nil, because(backendErr(backendUnfinished, "%v; run this command again once Termote runs", err), err.Error())
		}
	}
	return hold, release, nil
}

// startForSwitch starts the registered service, when it does not run, and
// waits for its backend.
func (c *cli) startForSwitch(port int, mux string) error {
	sup := c.installedSupervisor()
	if !c.serviceRunning([]supervisor{sup}) {
		if err := sup.Start(); err != nil {
			return err
		}
	}
	return c.waitBackend(port, mux)
}

// makeMove makes move's workspaces, takes its agents there, and says what came
// of it.
func (c *cli) makeMove(port int, rec *switchRecord, move *switchMove, hold *switchHold, res *switchResult) error {
	res.Groups, res.Tabs, res.Panes, res.Kept, res.AsTabs = 0, 0, 0, 0, 0
	err := c.recreateMove(port, rec, move, res)
	res.Skipped = move.skipped()
	if err != nil {
		return because(backendErr(backendUnfinished, "Termote uses %s now, but not every workspace was made there yet: %v; to go on: termote backend switch %s", res.Name, err, res.Backend), err.Error())
	}
	c.infof("Termote uses %s now: made %s", res.Name, countOf(res.Groups, res.Tabs, res.Panes))
	if res.Kept > 0 {
		c.infof("%s of the last move still there", plural(res.Kept, "workspace"))
	}
	if res.AsTabs > 0 {
		c.infof("%s", oneOrMany(res.AsTabs, "pane became a tab of its own", "panes became tabs of their own"))
	}
	if res.Unnamed > 0 {
		c.warnf("Some tabs or panes did not get their names")
	}
	c.printSkipped(res)
	if hold != nil {
		err = c.moveAgents(port, rec, move, hold, res)
		c.sayAgents(res)
		if err != nil {
			return c.agentsUnfinished(res, err)
		}
	}
	c.infof("To go back: termote backend switch %s", move.From)
	return nil
}

// takeBack takes the agents of came's way back, and says what came of it.
func (c *cli) takeBack(port int, rec *switchRecord, came *switchMove, hold *switchHold, res *switchResult) error {
	var err error
	if came != nil && came.Back != nil && !came.Back.Done {
		err = c.returnAgents(port, rec, came, hold, res)
	} else {
		c.setAgents(res, res.staying)
	}
	c.sayAgents(res)
	if err != nil {
		return c.agentsUnfinished(res, err)
	}
	return nil
}

func (c *cli) agentsUnfinished(res *switchResult, err error) error {
	return because(backendErr(backendUnfinished, "Termote uses %s now, but not every agent came along yet: %v; to go on: termote backend switch %s --agents", res.Name, err, res.Backend), err.Error())
}

// lockSwitch keeps updates, installs and other switches out.
func (c *cli) lockSwitch() (func(), error) {
	life, err := c.holdLifecycleLock()
	if err != nil {
		return nil, err
	}
	if err := c.ensureStateDir(); err != nil {
		life()
		return nil, err
	}
	own, err := lockStateFile(filepath.Join(c.stateDir(), backendSwitchLock), 0)
	if err != nil {
		life()
		if errors.Is(err, errStateLockTimeout) {
			err = errors.New("another termote backend switch is running")
		}
		return nil, err
	}
	// installBackend takes this one itself.
	install, err := lockStateFile(filepath.Join(c.stateDir(), backendInstallLock), 0)
	if err != nil {
		own()
		life()
		if errors.Is(err, errStateLockTimeout) {
			err = errors.New("a termote backend install is running; wait for it to finish")
		}
		return nil, err
	}
	install()
	return func() { own(); life() }, nil
}

// checkSwitch runs every check of a restart with mux and refuses what would
// change more than the backend.
func (c *cli) checkSwitch(mux string) error {
	p, err := c.planStart(startOptions{mux: mux}, map[string]bool{"mux": true}, true, true)
	switch {
	case err != nil:
		return err
	case p.portMoved:
		return fmt.Errorf("port %d is in use by another program; stop it first, then run this again", p.movedFrom)
	case p.devicesWillSignOut || p.auth.newPass():
		return errors.New("the saved password is from an older version; run termote restart once first")
	}
	return nil
}

// planSwitchInstall says what is installed first, or refuses.
func (c *cli) planSwitchInstall(mux string, res *switchResult) error {
	way := c.backendWayFor(mux)
	if way.Action != muxActionButton {
		how := way.Reason + "; see " + way.URL
		if way.Command != "" {
			how = "install it yourself: " + way.Command
		}
		return backendErr(backendRefused, "%s is not here, and Termote cannot install it: %s", res.Name, how)
	}
	version := ""
	if way.argv == nil {
		l, err := c.backendRelease(mux)
		if err != nil {
			return err
		}
		version = l.Version
	}
	res.version = version
	res.Install = c.backendQuestion(mux, version, way)
	return nil
}

func (c *cli) askSwitch(o switchOptions, question string) error {
	if o.yes {
		return nil
	}
	if !c.interactive {
		return backendErr(backendRefused, "nothing was changed: without a terminal to ask in, pass --yes")
	}
	if !c.confirm(question) {
		return backendErr(backendRefused, "nothing was changed")
	}
	return nil
}

// previewSwitch fills res with what move does and prints it. l is the
// backend left; came the move that brought the user from res.Backend, if any.
func (c *cli) previewSwitch(l backendLayout, move, came *switchMove, res *switchResult) {
	res.Left = l.Left
	labels, moves := layoutLabels(l), map[string]bool{}
	for _, a := range chosenAgents(res.shown) {
		moves[a.Pane] = true
	}
	for _, g := range l.Groups {
		if came == nil || !slices.ContainsFunc(came.Groups, func(o *switchGroup) bool { return o.Target == g.ID }) {
			res.Stay++
		}
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if name := p.Agent + p.Program; name != "" && !(res.taking && moves[p.ID]) {
					res.Running = append(res.Running, switchRunning{Workspace: g.Name, Name: name, Agent: p.Agent != "", Status: p.Status, Tab: labels[p.ID], CanMove: moves[p.ID]})
				}
			}
		}
	}
	if !res.Back {
		res.Stay = 0
		res.Skipped = move.skipped()
		splits := c.canSplitIn(res)
		for _, g := range move.Groups {
			made := 0
			for _, t := range g.Tabs {
				panes := 0
				for _, p := range t.Panes {
					if p.Skipped == "" && p.Target == "" {
						panes++
					}
				}
				if panes > 0 && t.Target == "" {
					made++
				}
				res.Panes += panes
				if !splits && panes > 0 {
					res.AsTabs += panes
					if t.Target == "" {
						res.AsTabs--
					}
				}
			}
			res.Tabs += made
			if g.Target != "" {
				res.Kept++
			} else if made > 0 {
				res.Groups++
			}
		}
	}
	c.printPreview(res)
}

func (c *cli) printPreview(res *switchResult) {
	line := func(format string, a ...any) { fmt.Fprintf(c.out, format+"\n", a...) }
	switch {
	case res.Resume && res.Back:
		line("The move from %s back to %s was cut short while agents came along.", res.FromName, res.Name)
	case res.Resume:
		line("The move from %s to %s was cut short. Still to make: %s.", res.FromName, res.Name, countOf(res.Groups, res.Tabs, res.Panes))
	case res.Back:
		line("Termote goes from %s to %s. Only the backend changes: the workspaces %s has are still there, and none are made.", res.FromName, res.Name, res.Name)
		if res.Stay > 0 {
			line("%s only in %s: you see them again when you move to it.", oneOrMany(res.Stay, "workspace stays", "workspaces stay"), res.FromName)
		}
	case res.Panes == 0:
		line("Termote moves from %s to %s. There is nothing new to make there.", res.FromName, res.Name)
	default:
		line("Termote moves from %s to %s and makes there: %s, with their names, folders and about the same splits.", res.FromName, res.Name, countOf(res.Groups, res.Tabs, res.Panes))
	}
	if !res.Resume && !res.Back {
		if res.Kept > 0 {
			line("%s made by the last move: not made again while still there.", oneOrMany(res.Kept, "workspace was", "workspaces were"))
		}
		if res.AsTabs > 0 {
			why := "Herdr cannot split panes on Windows"
			if c.goos != "windows" {
				why = fmt.Sprintf("%s cannot split panes, %s or later can", strings.TrimSpace("Herdr "+res.version), herdrPaneLayoutMin)
			}
			line("%s: %s in the same workspace.", why, oneOrMany(res.AsTabs, "pane becomes a tab", "panes become tabs"))
		}
		if res.Left > 0 {
			line("%s in no workspace: not made again.", oneOrMany(res.Left, "terminal is", "terminals are"))
		}
	}
	c.printSkipped(res)
	if !res.Resume {
		if res.taking {
			line("Stays in %s, which is not stopped: every program that runs, its output, and the agents that do not come along.", res.FromName)
		} else {
			line("Stays in %s, which is not stopped or changed: every program that runs, its output, the agents and their conversations.", res.FromName)
		}
		if len(res.Running) > 0 {
			line("Still running there, and not seen in Termote until you go back:")
			for _, r := range res.Running {
				s := r.Name
				if r.Status != "" {
					s += " (" + r.Status + ")"
				}
				line("  %s", runsIn(r.Workspace, r.Tab, s))
			}
		}
		switch {
		case !res.taking:
			line("Jobs and questions of those agents wait until you go back.")
		case slices.ContainsFunc(res.Running, func(r switchRunning) bool { return r.Agent }):
			line("Jobs and questions of the agents that stay wait until you go back.")
		}
		line("Every connected device drops for a moment.")
		if !res.Back {
			line("To go back later: termote backend switch %s", res.From)
		}
	}
	if len(res.Install) > 0 {
		line("%s is not here yet. It is installed first:", res.Name)
		for _, s := range res.Install {
			line("  %s", s)
		}
	}
}

// canSplitIn: the backend res moves to splits panes, by the version that will
// run: a Herdr server that runs already goes on, whatever is installed.
func (c *cli) canSplitIn(res *switchResult) bool {
	if res.Backend != "herdr" {
		return true
	}
	if c.herdrServerVersion != nil {
		if v := c.herdrServerVersion(); v != "" {
			res.version = v
		}
	}
	return herdrCanPaneLayout(res.version, c.goos)
}

// skipReasons are a folder's codes (resolveGroupCwd) in words.
var skipReasons = map[string]string{
	errCwdNotFound.code:     "the folder is gone",
	errCwdNotDirectory.code: "it is not a folder",
	errCwdNotAllowed.code:   "Termote opens nothing there",
}

func (c *cli) printSkipped(res *switchResult) {
	for _, s := range res.Skipped {
		why := skipReasons[s.Reason]
		if why == "" {
			why = "it cannot be opened"
		}
		fmt.Fprintf(c.out, "Skipped in %s: %s (%s)\n", plainText(s.Workspace), plainText(s.Folder), why)
	}
}

// skipped are the panes m does not make.
func (m *switchMove) skipped() []switchSkipped {
	out := []switchSkipped{}
	for _, g := range m.Groups {
		for _, t := range g.Tabs {
			for _, p := range t.Panes {
				if p.Skipped != "" && p.Target == "" {
					out = append(out, switchSkipped{Workspace: g.Name, Folder: p.Folder, Reason: p.Skipped})
				}
			}
		}
	}
	return out
}

// oneOrMany is "1 <one>" or "n <many>".
func oneOrMany(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func countOf(groups, tabs, panes int) string {
	return plural(groups, "workspace") + ", " + plural(tabs, "tab") + ", " + plural(panes, "pane")
}

// runBackend stops Termote, saves mux, changing no other option, and starts
// it. When mux does not come up healthy, the config is put back and Termote
// started with it again. Ctrl+C and a closed terminal wait until one of the
// two runs.
func (c *cli) runBackend(mux string) error {
	old, err := c.loadConfig()
	sup := c.installedSupervisor()
	if err != nil || old == nil || sup == nil {
		return backendErr(backendRefused, "%v", errNotSetUp)
	}
	next := *old
	next.Mux = mux
	if mux == "hc" {
		if next.HcBin, err = c.findHc(); err != nil {
			return backendErr(backendRefused, "%v", err)
		}
		next.HcEnv = c.shellHcEnv(next.HcEnv)
	}
	port := c.savedPort(old)
	held := make(chan os.Signal, 4)
	signal.Notify(held, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(held)

	wasUp := c.serviceRunning([]supervisor{sup})
	again := func(cause error) error {
		err := c.startAgain(sup, port, old, cause)
		if h, _ := c.fetchHealth(port); h.Status == "" {
			return backendErr(backendFailed, "%v", err)
		}
		return because(backendErr(backendRolledBack, "%v", err), cause.Error())
	}
	if err := sup.Stop(); err != nil {
		return again(err)
	}
	if wasUp {
		if err := c.waitStopped(port, old.webOff(), serverStopWait); err != nil {
			return again(err)
		}
	}
	if err := c.saveConfig(next); err != nil {
		return again(fmt.Errorf("the config could not be saved: %v", err))
	}
	mark := c.logMark()
	if err = sup.Start(); err == nil {
		err = c.waitBackend(port, mux)
	}
	if err == nil {
		return nil
	}
	cause, lines := c.startFailureParts(err, sup, mark)
	lines = "\nLast log lines:\n" + lines
	name, oldName := c.backendName(mux), c.backendName(old.Mux)
	c.warnf("%s did not start; going back to %s", name, oldName)
	if serr := sup.Stop(); serr != nil {
		c.warnf("Could not stop the server: %v", serr)
	} else if serr := c.waitStopped(port, old.webOff(), serverStopWait); serr != nil {
		c.warnf("%v", serr)
	}
	if serr := c.saveConfig(*old); serr != nil {
		return backendErr(backendFailed, "%s did not start (%s), and the config could not be put back (%v); run: termote restart --mux %s%s", name, cause, serr, old.Mux, lines)
	}
	c.auditToServerLog(auditLine("backend_switch_rolled_back", "from", old.Mux, "to", mux, "by", "cli"))
	if serr := sup.Start(); serr != nil {
		return backendErr(backendFailed, "%s did not start (%s), and starting Termote with %s again failed too (%v); run: termote start%s", name, cause, oldName, serr, lines)
	}
	if serr := c.waitStarted(port, "", serverStartWait, c.detachedExited); serr != nil {
		return backendErr(backendFailed, "%s did not start (%s); %s is saved again, but Termote does not answer (%v); run: termote start%s", name, cause, oldName, serr, lines)
	}
	return because(backendErr(backendRolledBack, "%s did not start, so Termote uses %s again, as before: %s%s", name, oldName, cause, lines), cause)
}

// waitBackend waits until the server answers, healthy, with mux.
func (c *cli) waitBackend(port int, mux string) error {
	if err := c.waitStarted(port, c.restartVersion(), serverStartWait, c.detachedExited); err != nil {
		return err
	}
	h, _ := c.fetchHealth(port)
	if h.Status != "ok" || h.Backend != mux {
		return fmt.Errorf("Termote answers, but %s does not", c.backendName(mux))
	}
	return nil
}
