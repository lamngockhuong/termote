package core

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The app's Go side reads the server's event feed, GET
// /api/mux/desktop/events over the link with the app's cookie (the page
// never can: the proxy refuses it), and shows a native notification for each
// event, as the web build's service worker does for a Web Push
// (pwa/public/notify-sw.js): the same words, the names read from the
// snapshot after each event, a hidden workspace's name, its conversations'
// titles and its jobs' left out, finished turns as the page chose. An event
// for a pane shows nothing while the window is on screen and focused: the page
// shows its own banner then.

// Notification is one native notification. Link is the app's address to
// open when it is clicked (ValidLink).
type Notification struct {
	ID    string
	Title string
	Body  string
	Link  string
	// Category, Token and Actions: a blocked notification's buttons
	// (notify_answer.go), a done one's reply field or Reply button
	// (notify_reply.go); empty for every other.
	Category string
	Token    string
	Actions  []NotificationAction
	// answerable: a blocked notification of a pane whose workspace is not
	// hidden here, which may be given buttons; replyable: a done one, which
	// may be given a reply field. machine and pane name it.
	answerable, replyable bool
	machine, pane         string
}

// feedEvent is one line of the feed (desktopEvent in
// server/desktop_events.go).
type feedEvent struct {
	Seq       uint64 `json:"seq"`
	Kind      string `json:"kind"`
	GroupID   string `json:"groupId"`
	TabID     string `json:"tabId"`
	PaneID    string `json:"paneId"`
	MachineID string `json:"machineId"`
	JobID     string `json:"jobId"`
	WorkedMs  *int64 `json:"workedMs"`
}

// addressesKind is the event for new addresses of the server's computer
// (desktopAddressesKind in server/desktop_events.go): it notifies of nothing.
const addressesKind = "addresses"

const feedPath = "/api/mux/desktop/events"

// longTurn is a long turn (LONG_TURN_MS in pwa/src/utils/agent-notify.ts).
const longTurn = 60 * time.Second

// Feed reads the event feed of the proxy's backend and notifies.
type Feed struct {
	proxy  *Proxy
	notify func(Notification) error
	// quiet reports the window on screen and focused.
	quiet func() bool
	wake  chan struct{}
	// OnConnect, when set, runs each time the feed was read again (the
	// server may have restarted: an update).
	OnConnect func()
	// OnEvent, when set, runs with the kind of each event read, before its
	// notification.
	OnEvent func(kind string)
	// OnTargetEvent, when set, runs with the kind of each event of the
	// target's own server (no machine named), after OnEvent.
	OnTargetEvent func(kind string)
	// OnAddresses, when set, runs when the target's server says that its
	// computer's addresses changed (addressesKind); no other hook does then.
	// It runs too when the numbers show that events were lost, one of these
	// maybe among them.
	OnAddresses func()
	// Answers, when set, gives a blocked notification its buttons and ends
	// a pane's tokens on each of its events (notify_answer.go).
	Answers *Answers
	// work runs the reads and the notification of each event off the
	// feed's loop (notify_worker.go).
	work *workers
	// retry and retryMax bound the wait before connecting again.
	retry, retryMax time.Duration
}

// NewFeed returns the feed of p's backend, shown through notify.
func NewFeed(p *Proxy, notify func(Notification) error, quiet func() bool) *Feed {
	return &Feed{proxy: p, notify: notify, quiet: quiet, wake: make(chan struct{}, 1), work: newWorkers(),
		retry: 2 * time.Second, retryMax: time.Minute}
}

// Wake makes the feed connect again now: the app signed in, or switched to
// another target.
func (f *Feed) Wake() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// Run reads the feed until ctx ends, connecting again after each end.
func (f *Feed) Run(ctx context.Context) {
	wait := f.retry
	for ctx.Err() == nil {
		b := f.proxy.backend()
		var connected bool
		if b != nil {
			readCtx, cancel := context.WithCancel(ctx)
			go func() {
				select {
				case <-f.wake:
					cancel()
				case <-readCtx.Done():
				}
			}()
			var err error
			connected, err = f.read(readCtx, b)
			// Events are lost from here until the feed is read again: no
			// notification's buttons answer meanwhile.
			f.Answers.Reset()
			woken := readCtx.Err() != nil && ctx.Err() == nil
			cancel()
			if woken {
				wait = f.retry
				continue
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("feed: %v", ErrKind(err))
			}
		}
		if connected {
			wait = f.retry
		}
		select {
		case <-ctx.Done():
			return
		case <-f.wake:
			wait = f.retry
		case <-time.After(wait):
			wait = min(wait*2, f.retryMax)
		}
	}
}

// read follows the feed until it ends; connected reports that it was read.
func (f *Feed) read(ctx context.Context, b *Backend) (connected bool, err error) {
	req, err := b.request(ctx, http.MethodGet, feedPath, nil)
	if err != nil {
		return false, err
	}
	res, err := b.do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("the server answered %d", res.StatusCode)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	// last is the number of the last event read.
	var last uint64
	for sc.Scan() {
		var ev feedEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if !connected {
			// Events may have been lost while the feed was not read: no
			// notification's buttons answer any more.
			f.Answers.Reset()
			if f.OnConnect != nil {
				f.OnConnect()
			}
		}
		// hello carries the last number published, and OnConnect catches up
		// with what came before it. A gap after it lost events: the addresses
		// may have changed, and nothing else needs the lost ones, as each
		// event reads the snapshot anew.
		lost := connected && ev.Seq > last+1
		connected, last = true, ev.Seq
		if f.OnAddresses != nil && (lost || ev.Kind == addressesKind && ev.MachineID == "") {
			f.OnAddresses()
		}
		if ev.Kind == addressesKind {
			continue
		}
		if ev.Kind != "hello" {
			if f.OnEvent != nil {
				f.OnEvent(ev.Kind)
			}
			if f.OnTargetEvent != nil && ev.MachineID == "" {
				f.OnTargetEvent(ev.Kind)
			}
			f.handle(ctx, b, ev)
		}
	}
	return connected, sc.Err()
}

// handle ends the tokens of ev's pane, whether ev shows a notification or
// not, then hands the notification to ev's worker: the loop never waits on
// its reads.
func (f *Feed) handle(ctx context.Context, b *Backend, ev feedEvent) {
	key := "kind/" + ev.Kind + "/" + ev.JobID
	if (ev.Kind == "blocked" || ev.Kind == "done") && ev.PaneID != "" {
		machine := eventMachine(ev)
		f.Answers.Invalidate(machine, ev.PaneID)
		key = "pane/" + paneKey(machine, ev.PaneID)
	}
	// The worker's reads have their own timeouts; a new read of the feed
	// does not cancel a notification on its way.
	ctx = context.WithoutCancel(ctx)
	f.work.post(key, func() { f.show(ctx, b, ev) })
}

// show shows the notification of ev, if it has one, with its buttons.
func (f *Feed) show(ctx context.Context, b *Backend, ev feedEvent) {
	n, ok := f.compose(ctx, b, ev)
	if !ok {
		return
	}
	switch {
	case n.answerable:
		n = f.Answers.Attach(ctx, b, b.Target.ID, n.machine, n.pane, n)
	case n.replyable:
		n = f.Answers.AttachReply(ctx, b, b.Target.ID, n.machine, n.pane, n)
	}
	if err := f.notify(n); err != nil {
		log.Printf("feed: notify: %v", ErrKind(err))
	}
}

// eventMachine is ev's machine, "" for this server (or an id that is not
// one).
func eventMachine(ev feedEvent) string {
	if machineIDRe.MatchString(ev.MachineID) {
		return ev.MachineID
	}
	return ""
}

// texts are the words of notify-sw.js, in each language of the app.
var texts = map[string]map[string]string{
	"en": {
		"blocked":           "Agent needs you",
		"done":              "Agent finished",
		"agent":             "Agent",
		"settings":          "An agent proposes settings changes",
		"worktreeSetup":     "An agent proposes a worktree setup",
		"jobReview":         "Ready for review",
		"jobFallback":       "A job is ready for you to review",
		"jobCIFailed":       "Checks failed",
		"jobMerged":         "Pull requests merged",
		"jobPRReview":       "New review on a pull request",
		"jobDispatch":       "Termote could not start a job's agent",
		"jobCheck":          "A job's check did not pass, or it stopped",
		"jobOther":          "A job of the plan needs a look",
		"scheduleMissed":    "A scheduled run did not start",
		"scheduleSkipped":   "A scheduled run was skipped: the one before is not done",
		"scheduleProposed":  "An agent proposes a schedule",
		"prTriggerProposed": "An agent proposes a pull request trigger",
	},
	"vi": {
		"blocked":           "Agent cần bạn",
		"done":              "Agent đã xong",
		"agent":             "Agent",
		"settings":          "Agent đề xuất thay đổi cài đặt",
		"worktreeSetup":     "Agent đề xuất thiết lập worktree",
		"jobReview":         "Có việc chờ bạn xem lại",
		"jobFallback":       "Có một việc đang chờ bạn xem lại",
		"jobCIFailed":       "Có check không đạt",
		"jobMerged":         "Đã merge mọi pull request",
		"jobPRReview":       "Pull request có review mới",
		"jobDispatch":       "Termote không khởi động được agent của một việc",
		"jobCheck":          "Một việc chưa qua kiểm tra hoặc đã dừng",
		"jobOther":          "Một việc trong kế hoạch cần bạn xem",
		"scheduleMissed":    "Một lượt theo lịch chưa chạy",
		"scheduleSkipped":   "Đã bỏ qua một lượt theo lịch vì lượt trước chưa xong",
		"scheduleProposed":  "Agent đề xuất một lịch",
		"prTriggerProposed": "Agent đề xuất một trigger pull request",
	},
}

var (
	machineIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)
	jobHeads    = map[string]string{
		"job_review":          "jobReview",
		"job_ci_failed":       "jobCIFailed",
		"job_merged":          "jobMerged",
		"job_pr_review":       "jobPRReview",
		"job_dispatch_failed": "jobDispatch",
		"job_check":           "jobCheck",
	}
	scheduleHeads = map[string]string{
		"schedule_missed":     "scheduleMissed",
		"schedule_skipped":    "scheduleSkipped",
		"schedule_proposed":   "scheduleProposed",
		"pr_trigger_proposed": "prTriggerProposed",
	}
)

// planLink opens the overview's Plan (OVERVIEW_PLAN_HASH in
// pwa/src/utils/deep-link.ts).
const planLink = "/#/overview?plan=1"

// jobLink opens the Plan on job id (formatOverviewJobLink there). A
// machine's job is not in this server's Plan, which opens alone.
func jobLink(machine, id string) string {
	if machine != "" {
		return planLink
	}
	return planLink + "&job=" + id
}

// compose is the notification of ev; ok false when it shows none.
func (f *Feed) compose(ctx context.Context, b *Backend, ev feedEvent) (Notification, bool) {
	prefs := f.proxy.Prefs
	text := texts[prefs.Locale()]
	if text == nil {
		text = texts["en"]
	}
	switch ev.Kind {
	case "settings":
		return Notification{ID: "termote-settings", Title: text["settings"], Link: "/"}, true
	case "worktree-setup":
		return Notification{ID: "termote-worktree-setup", Title: text["worktreeSetup"], Link: "/"}, true
	}
	// A schedule's event, or a proposed trigger's, names none: the Plan shows
	// them.
	if head, ok := scheduleHeads[ev.Kind]; ok {
		return Notification{ID: "termote-" + strings.ReplaceAll(ev.Kind, "_", "-"), Title: text[head], Link: planLink}, true
	}
	if head, ok := jobHeads[ev.Kind]; ok {
		if !machineIDRe.MatchString(ev.JobID) {
			return Notification{}, false
		}
		machine := ""
		if machineIDRe.MatchString(ev.MachineID) {
			machine = ev.MachineID
		}
		body, workspace := f.readJob(ctx, b, machine, ev.JobID)
		// A hidden workspace's job is not named: its title may name the
		// project.
		if body != "" && workspace != "" && f.workspaceHidden(ctx, b, machine, workspace) {
			body = ""
		}
		if body == "" {
			body = text["jobOther"]
			if ev.Kind == "job_review" {
				body = text["jobFallback"]
			}
		}
		return Notification{ID: "termote-job-" + ev.JobID, Title: text[head], Body: body, Link: jobLink(machine, ev.JobID)}, true
	}
	if ev.Kind != "blocked" && ev.Kind != "done" || ev.GroupID == "" || ev.TabID == "" || ev.PaneID == "" {
		return Notification{}, false
	}
	if ev.Kind == "done" && !doneAllowed(prefs.NotifyDone(), ev.WorkedMs) {
		return Notification{}, false
	}
	if f.quiet != nil && f.quiet() {
		return Notification{}, false
	}
	machine := eventMachine(ev)
	n := Notification{ID: ev.PaneID, Title: text[ev.Kind], Link: paneLink(machine, ev), machine: machine, pane: ev.PaneID}
	if machine != "" {
		n.ID = machine + "/" + ev.PaneID
	}
	if names, ok := f.paneNames(ctx, b, machine, ev); ok {
		// A hidden workspace's pane shows no question: it may name the
		// project.
		n.answerable = ev.Kind == "blocked" && !names.hidden
		n.replyable = ev.Kind == "done" && !names.hidden
		agent := cleanName(names.pane)
		if agent == "" {
			agent = cleanName(names.agent)
		}
		if agent == "" {
			agent = text["agent"]
		}
		var place []string
		for _, s := range []string{cleanName(names.group), names.tab} {
			if s != "" {
				place = append(place, s)
			}
		}
		n.Body = agent
		if len(place) > 0 {
			n.Body += " · " + strings.Join(place, " / ")
		}
	}
	return n, true
}

// doneAllowed is doneAllowed of pwa/src/utils/agent-notify.ts: whether a
// finished turn that worked this long notifies in mode; an unknown length
// does.
func doneAllowed(mode string, workedMs *int64) bool {
	switch mode {
	case "off":
		return false
	case "long":
		return workedMs == nil || time.Duration(*workedMs)*time.Millisecond >= longTurn
	}
	return true
}

// paneLink is the app's address of the event's pane (deepLink in
// notify-sw.js), on machine when set.
func paneLink(machine string, ev feedEvent) string {
	link := "/"
	if machine != "" {
		link += "?machine=" + machine
	}
	return link + "#/s/" + encodeURIComponent(ev.GroupID) + "/" + encodeURIComponent(ev.TabID) + "/" + encodeURIComponent(ev.PaneID)
}

// encodeURIComponent escapes s as JavaScript's encodeURIComponent does.
func encodeURIComponent(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// linkSeg is one encoded id of a pane's link.
const linkSeg = `[A-Za-z0-9%\-_.!~*'()]+`

var (
	// linkSegRe is one encoded id of a pane's link.
	linkSegRe = regexp.MustCompile(`^` + linkSeg + `$`)
	// linkRe: the start; a machine's; a pane's, its Chat view too (a
	// notification's); a tab's or a pane's of a deep link, with one of
	// LinkViews and local=1 in this order (DeepLink.AppLink); the plan, on a
	// job of it too.
	linkRe = regexp.MustCompile(`^/((\?machine=[0-9a-f]{16})?(#/s/` + linkSeg + `/` + linkSeg + `/` + linkSeg + `(\?view=chat)?` +
		`|#/overview\?plan=1(&job=[0-9a-f]{16})?)?` +
		`|#/s/` + linkSeg + `/` + linkSeg + `(/` + linkSeg + `)?\?(view=(` + strings.Join(LinkViews, "|") + `)&)?local=1)$`)
)

// ValidLink reports a link the app may open: a notification's (compose), a
// pane's in its Chat view (ChatLinkSuffix), a waiting agent's in the menu,
// and a deep link's (DeepLink.AppLink), which never names a machine.
func ValidLink(link string) bool { return linkRe.MatchString(link) }

type paneNames struct {
	group, pane, agent string
	// tab is shown as it is (shownTabName).
	tab string
	// hidden: the pane's workspace is hidden here (or its checkout's).
	hidden bool
}

// snapshot is the part of the snapshot the names come from.
type snapshot struct {
	Groups []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Worktree *struct {
			Parent string `json:"parent"`
		} `json:"worktree"`
		Tabs []snapshotTab `json:"tabs"`
	} `json:"groups"`
}

type snapshotTab struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// AutoNamed: nobody named the tab (autoTabName).
	AutoNamed bool           `json:"autoNamed"`
	Panes     []snapshotPane `json:"panes"`
}

type snapshotPane struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
	// Title and Process.Cwd are only read by autoTabName.
	Title   string `json:"title"`
	Process struct {
		Cwd string `json:"cwd"`
	} `json:"process"`
	Agent *struct {
		Name string `json:"name"`
		// Status: working, blocked, done or idle (keeping the
		// computer awake counts the working ones).
		Status string `json:"status"`
	} `json:"agent"`
}

// snapshotTimeout bounds the read of the names (SNAPSHOT_TIMEOUT_MS).
const snapshotTimeout = 3 * time.Second

// muxBase is the API base of machine's server ("" for this one).
func muxBase(machine string) string {
	if machine != "" {
		return "/api/machines/" + machine + "/mux"
	}
	return "/api/mux"
}

// readSnapshot reads machine's snapshot (peek: nothing is created for the
// read); ok false when it cannot be read.
func readSnapshot(ctx context.Context, b *Backend, machine string) (snap snapshot, ok bool) {
	ctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
	defer cancel()
	if code, err := b.GetJSON(ctx, muxBase(machine)+"/snapshot?peek=1", &snap); err != nil || code != http.StatusOK {
		return snapshot{}, false
	}
	return snap, true
}

// snapFlight is a read of the target's snapshot in flight
// (readTargetSnapshot), the callers that joined it waiting on done.
type snapFlight struct {
	started time.Time
	done    chan struct{}
	snap    snapshot
	ok      bool
}

// snapshotRead is readSnapshot; a test replaces it.
var snapshotRead = readSnapshot

// readTargetSnapshot reads the snapshot of b's own server, never a
// machine's: keeping the computer awake and the waiting agents menu share
// it. A read in flight that started at or after after is joined, so the two
// reading in the same beat make one request; one that started before it (an
// event came since) is not, and a new read starts. Nothing is kept once a
// read ended: the next call reads again.
func readTargetSnapshot(ctx context.Context, b *Backend, after time.Time) (snapshot, bool) {
	b.snapMu.Lock()
	c := b.snapCall
	if c == nil || c.started.Before(after) {
		c = &snapFlight{started: time.Now(), done: make(chan struct{})}
		b.snapCall = c
		// Not bound to one caller's ctx: another may wait on it.
		// readSnapshot bounds it with snapshotTimeout.
		go func() {
			c.snap, c.ok = snapshotRead(context.Background(), b, "")
			b.snapMu.Lock()
			if b.snapCall == c {
				b.snapCall = nil
			}
			b.snapMu.Unlock()
			close(c.done)
		}()
	}
	b.snapMu.Unlock()
	select {
	case <-c.done:
		return c.snap, c.ok
	case <-ctx.Done():
		return snapshot{}, false
	}
}

// groupHidden reports group id of snap hidden on this device: by its name,
// or its checkout's for a linked worktree. A group no longer listed is not.
func (f *Feed) groupHidden(snap snapshot, machine, id string) bool {
	return groupHidden(f.proxy.Prefs, snap, machine, id)
}

// groupHidden reports group id of machine's snap hidden in prefs, by its
// name or its checkout's for a linked worktree; a group no longer listed is
// not. The notifications and the waiting agents menu share it.
func groupHidden(prefs *Prefs, snap snapshot, machine, id string) bool {
	for _, g := range snap.Groups {
		if g.ID != id {
			continue
		}
		if prefs.Hidden(hiddenKey(machine, g.Name)) {
			return true
		}
		if g.Worktree != nil {
			for _, p := range snap.Groups {
				if p.ID == g.Worktree.Parent && prefs.Hidden(hiddenKey(machine, p.Name)) {
					return true
				}
			}
		}
	}
	return false
}

// paneNames reads the names of ev's pane from the snapshot; a hidden
// workspace's name is left out, with a linked worktree's when its checkout
// is hidden. A tab nobody named goes by its conversation's title, which may
// name the project: never in a hidden workspace, nor while the page has not
// told which ones are hidden.
func (f *Feed) paneNames(ctx context.Context, b *Backend, machine string, ev feedEvent) (paneNames, bool) {
	snap, ok := readSnapshot(ctx, b, machine)
	if !ok {
		return paneNames{}, false
	}
	var out paneNames
	// Asked before groupHidden, so the list it reads is never older.
	known := f.proxy.Prefs.HiddenKnown()
	for _, g := range snap.Groups {
		if g.ID != ev.GroupID {
			continue
		}
		out.hidden = f.groupHidden(snap, machine, g.ID)
		if !out.hidden {
			out.group = g.Name
		}
		for _, t := range g.Tabs {
			if t.ID != ev.TabID {
				continue
			}
			out.tab = shownTabName(t, known && !out.hidden)
			for _, p := range t.Panes {
				if p.ID == ev.PaneID {
					out.pane = p.Name
					if p.Agent != nil {
						out.agent = p.Agent.Name
					}
				}
			}
		}
	}
	return out, true
}

// workspaceHidden reports machine's workspace id hidden on this device, as
// workspaceHidden of notify-sw.js: nothing is read while nothing is hidden,
// and a snapshot that cannot be read counts as hidden.
func (f *Feed) workspaceHidden(ctx context.Context, b *Backend, machine, id string) bool {
	if !f.proxy.Prefs.AnyHidden() {
		return false
	}
	snap, ok := readSnapshot(ctx, b, machine)
	return !ok || f.groupHidden(snap, machine, id)
}

// hiddenKey is hiddenKey of pwa/src/utils/hidden-workspaces.ts.
func hiddenKey(machine, name string) string {
	return machine + "\x00" + strings.TrimSpace(name)
}

// readJob reads job id of machine's server: its title, cleaned as a name,
// and its workspace (the group it is shown under now, as jobWorkspace in
// pwa/src/utils/jobs.ts); "" for what cannot be read.
func (f *Feed) readJob(ctx context.Context, b *Backend, machine, id string) (title, workspace string) {
	ctx, cancel := context.WithTimeout(ctx, snapshotTimeout)
	defer cancel()
	var body struct {
		Jobs []struct {
			ID           string `json:"id"`
			Title        string `json:"title"`
			Workspace    string `json:"workspace"`
			WorkspaceNow string `json:"workspaceNow"`
		} `json:"jobs"`
	}
	if code, err := b.GetJSON(ctx, muxBase(machine)+"/jobs?all=1", &body); err != nil || code != http.StatusOK {
		return "", ""
	}
	for _, j := range body.Jobs {
		if j.ID == id {
			workspace = j.WorkspaceNow
			if workspace == "" {
				workspace = j.Workspace
			}
			return cleanName(j.Title), workspace
		}
	}
	return "", ""
}

// nameMax is NAME_MAX of notify-sw.js, in characters.
const nameMax = 64

// cleanName is cleanName of notify-sw.js: without control, format and
// invisible characters, trimmed, at most nameMax characters.
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unsafeRune(r) {
			return -1
		}
		return r
	}, name)
	runes := []rune(strings.TrimSpace(name))
	if len(runes) > nameMax {
		runes = runes[:nameMax]
	}
	return string(runes)
}

// unsafeRune is a character of UNSAFE_CHARS in notify-sw.js.
func unsafeRune(r rune) bool {
	switch {
	case r <= 0x1f, r >= 0x7f && r <= 0x9f:
		return true
	case r >= 0x2028 && r <= 0x202e, r >= 0x2060 && r <= 0x2064, r >= 0x2066 && r <= 0x2069,
		r >= 0xfff9 && r <= 0xfffb, r >= 0xe0000 && r <= 0xe007f:
		return true
	}
	switch r {
	case 0xad, 0x61c, 0x115f, 0x1160, 0x180e, 0x200b, 0x200e, 0x200f, 0x3164, 0xfeff, 0xffa0:
		return true
	}
	return false
}
