package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The alert webhook sends the push watcher's agent and job alerts to one
// outside destination too (ntfy, Slack, Discord, Telegram or JSON to any
// URL). Unlike Web Push, its messages carry names: the machine, workspace,
// tab and pane, and a job's title, as plain text. The user picks the
// destination in Settings, which warns of that.
const (
	alertWebhookFile = "alert-webhook.json"
	// webhookMaxURL bytes is the longest destination URL accepted.
	webhookMaxURL = 2048
	// webhookBody bytes is the largest request body the routes read.
	webhookBody = 8 << 10
)

// The destination presets.
const (
	presetNtfy     = "ntfy"
	presetSlack    = "slack"
	presetDiscord  = "discord"
	presetTelegram = "telegram"
	presetJSON     = "json"
)

var webhookPresets = map[string]bool{presetNtfy: true, presetSlack: true, presetDiscord: true, presetTelegram: true, presetJSON: true}

var (
	// webhookPartRe matches the file's temporary copies a crash left.
	webhookPartRe       = regexp.MustCompile(`^\.alert-webhook-[0-9a-f]{16}\.part$`)
	telegramTokenRe     = regexp.MustCompile(`^\d{3,20}:[A-Za-z0-9_-]{20,100}$`)
	telegramChatRe      = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z0-9_]{4,64})$`)
	discordWebhookHosts = map[string]bool{"discord.com": true, "discordapp.com": true, "ptb.discord.com": true, "canary.discord.com": true}
)

var (
	errAlertsUnavailable    = &codedError{"alerts_unavailable", "alert destinations are not available on this server", http.StatusServiceUnavailable}
	errInvalidWebhook       = &codedError{"invalid_webhook", "the destination is not valid for this kind", http.StatusBadRequest}
	errWebhookNotConfigured = &codedError{"webhook_not_configured", "no alert destination is set", http.StatusNotFound}
)

// webhookEvents are the alerts that go to the destination.
type webhookEvents struct {
	Blocked bool `json:"blocked"`
	// Done: "off", "long" or "always" (doneAllowed).
	Done        string `json:"done"`
	JobReview   bool   `json:"jobReview"`
	JobCIFailed bool   `json:"jobCiFailed"`
	JobMerged   bool   `json:"jobMerged"`
	JobPRReview bool   `json:"jobPrReview"`
	// JobDispatchFailed: Termote stopped starting an approved job after
	// failed starts in a row (not when the user closed its dialog).
	JobDispatchFailed bool `json:"jobDispatchFailed"`
	// ScheduleMissed: a schedule's run did not start (schedule_missed).
	ScheduleMissed bool `json:"scheduleMissed"`
}

// defaultWebhookEvents are a new destination's alerts.
var defaultWebhookEvents = webhookEvents{Blocked: true, Done: "long", JobReview: true, JobCIFailed: true, JobMerged: true, JobPRReview: true, JobDispatchFailed: true, ScheduleMissed: true}

// any reports whether at least one alert is on.
func (e webhookEvents) any() bool {
	return e.Blocked || (e.Done != "" && e.Done != "off") || e.JobReview || e.JobCIFailed || e.JobMerged || e.JobPRReview || e.JobDispatchFailed || e.ScheduleMissed
}

// wants reports whether e goes to the destination.
func (e webhookEvents) wants(ev pushEvent) bool {
	switch ev.Kind {
	case "blocked":
		return e.Blocked
	case "done":
		return e.Done != "" && doneAllowed(e.Done, ev.Worked)
	case "job_review", "job_check":
		// Both say a job waits for the user's look.
		return e.JobReview
	case "job_ci_failed":
		return e.JobCIFailed
	case "job_merged":
		return e.JobMerged
	case "job_pr_review":
		return e.JobPRReview
	case "job_dispatch_failed":
		return e.JobDispatchFailed
	case scheduleMissedKind:
		return e.ScheduleMissed
	}
	// settings, worktree-setup, a skipped run and a proposed schedule or
	// trigger never leave the server.
	return false
}

// webhookConfig is alert-webhook.json. Secret is the URL, or Telegram's bot
// token; it never goes back to a client, into a log or an audit line.
type webhookConfig struct {
	Preset string        `json:"preset"`
	Secret string        `json:"secret"`
	ChatID string        `json:"chatId,omitempty"`
	Events webhookEvents `json:"events"`
	NoLink bool          `json:"noLink,omitempty"`
	// LinkBase is the origin the links in a message start with: the page's
	// that saved the destination.
	LinkBase string `json:"linkBase,omitempty"`
	// Lang is the messages' language: en or vi.
	Lang string `json:"lang"`
	// Owner is the paired device that set the destination, "" for the
	// password; the destination ends with that device.
	Owner string `json:"owner,omitempty"`
	// Gen ties the destination to the user and password (pushStore.gen):
	// a new password removes it.
	Gen string `json:"gen"`
}

// webhookInput is what PUT /api/mux/alerts/webhook takes. An empty URL or
// token keeps the saved one when the preset stays.
type webhookInput struct {
	Preset string         `json:"preset"`
	URL    string         `json:"url"`
	Token  string         `json:"token"`
	ChatID string         `json:"chatId"`
	Events *webhookEvents `json:"events"`
	Link   *bool          `json:"link"`
	Lang   string         `json:"lang"`
}

// webhookView is what a client sees of the destination: never its secret.
type webhookView struct {
	Configured bool          `json:"configured"`
	Preset     string        `json:"preset,omitempty"`
	Target     string        `json:"target,omitempty"`
	ChatID     string        `json:"chatId,omitempty"`
	Events     webhookEvents `json:"events"`
	Link       bool          `json:"link"`
	// ReachableLink: the links start with an address other devices can
	// open (not loopback).
	ReachableLink bool `json:"reachableLink"`
	// HasLink: the messages carry a link at all: none with the link switch
	// off, or with no usable base (saved only from the desktop app).
	HasLink       bool   `json:"hasLink"`
	Lang          string `json:"lang,omitempty"`
	LastSuccessAt string `json:"lastSuccessAt,omitempty"`
	LastFailureAt string `json:"lastFailureAt,omitempty"`
	LastError     string `json:"lastError,omitempty"`
}

// checkWebhookURL accepts raw for preset: at most webhookMaxURL bytes, an
// absolute http(s) URL without userinfo; Slack and Discord only on their
// own https hosts. It returns the URL without its fragment.
func checkWebhookURL(preset, raw string) (string, error) {
	if raw == "" || len(raw) > webhookMaxURL {
		return "", errInvalidWebhook
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" || u.User != nil || u.Hostname() == "" {
		return "", errInvalidWebhook
	}
	u.Fragment, u.RawFragment = "", ""
	host := strings.ToLower(u.Hostname())
	switch preset {
	case presetSlack:
		if u.Scheme != "https" || host != "hooks.slack.com" || !strings.HasPrefix(u.Path, "/services/") || !defaultHTTPSPort(u) {
			return "", errInvalidWebhook
		}
	case presetDiscord:
		if u.Scheme != "https" || !discordWebhookHosts[host] || !strings.HasPrefix(u.Path, "/api/webhooks/") || !defaultHTTPSPort(u) {
			return "", errInvalidWebhook
		}
	case presetNtfy, presetJSON:
		if u.Scheme != "http" && u.Scheme != "https" {
			return "", errInvalidWebhook
		}
	default:
		return "", errInvalidWebhook
	}
	return u.String(), nil
}

func defaultHTTPSPort(u *url.URL) bool {
	p := u.Port()
	return p == "" || p == "443"
}

// isLoopbackHost reports whether host (a name or an address, bracketed or
// not) is this machine only: localhost or a loopback address.
func isLoopbackHost(host string) bool {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// originBase is the scheme and host of an Origin header, "" when it is not
// an http(s) origin.
func originBase(origin string) string {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// linkBaseLoopback reports whether a link starting with base opens on no
// other device: a loopback one, or the desktop app's own origin.
func linkBaseLoopback(base string) bool {
	u, err := url.Parse(base)
	return err != nil || isLoopbackHost(u.Hostname()) || linkBaseDesktop(base)
}

// linkBaseDesktop reports whether base is the desktop app's origin
// (desktopSocketHost), a name only the app resolves: a link there opens
// nowhere, this machine included.
func linkBaseDesktop(base string) bool {
	u, err := url.Parse(base)
	return err == nil && strings.EqualFold(u.Hostname(), desktopSocketHost)
}

// webhookTarget is what a client is shown of a secret: the host only, and
// nothing of a Telegram token.
func webhookTarget(cfg *webhookConfig) string {
	if cfg.Preset == presetTelegram {
		return "…"
	}
	u, err := url.Parse(cfg.Secret)
	if err != nil {
		return "…"
	}
	return u.Host + "/…"
}

// loadWebhookConfig reads alert-webhook.json from dir: nil when there is
// none, or it belongs to another password. A corrupt file is moved aside.
func loadWebhookConfig(dir, gen string) (*webhookConfig, error) {
	path := filepath.Join(dir, alertWebhookFile)
	data, err := readStateFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", alertWebhookFile, err)
	}
	var cfg webhookConfig
	if err := json.Unmarshal(data, &cfg); err != nil || !webhookPresets[cfg.Preset] || cfg.Secret == "" {
		log.Printf("alert webhook: %s is corrupt, starting without a destination", alertWebhookFile)
		if err := os.Rename(path, path+".bad"); err != nil {
			return nil, fmt.Errorf("move %s aside: %w", alertWebhookFile, err)
		}
		return nil, nil
	}
	if cfg.Gen != gen {
		log.Printf("alert webhook: removing the destination set with another password")
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("remove %s: %w", alertWebhookFile, err)
		}
		_ = os.Remove(path + ".bad")
		return nil, nil
	}
	return &cfg, nil
}

func saveWebhookConfig(dir string, cfg *webhookConfig) error {
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return writeStateFile("alert webhook", dir, "alert-webhook", filepath.Join(dir, alertWebhookFile), data, true)
}

// alertWebhook owns the destination and its sender.
type alertWebhook struct {
	dir string
	gen string
	now func() time.Time
	// wait sleeps d or until ctx ends or wake fires; tests replace it.
	wait func(ctx context.Context, d time.Duration, wake <-chan struct{}) waitResult
	// do sends one request; tests replace it.
	do func(preset string, req *http.Request) (*http.Response, error)
	// ownerAlive reports whether the paired device that set the
	// destination is still alive (nil: no devices, always true).
	ownerAlive func(id string) bool
	// hostname names this server's own panes in a message; label a
	// machine's, jobTitle a job, scheduleTitle a schedule (may be nil).
	hostname      string
	label         func(machineID string) string
	jobTitle      func(id string) string
	scheduleTitle func(id string) string

	mu         sync.Mutex
	cfg        *webhookConfig
	generation uint64
	pending    *webhookMessage
	wake       chan struct{}
	lastOK     time.Time
	lastFail   time.Time
	lastError  string
	logged     map[string]time.Time
	testing    *webhookTestCall
}

// newAlertWebhook opens the destination saved in dir (the push store's,
// already 0700), bound to gen.
func newAlertWebhook(dir, gen string) (*alertWebhook, error) {
	removeStateParts(dir, webhookPartRe)
	cfg, err := loadWebhookConfig(dir, gen)
	if err != nil {
		return nil, err
	}
	host, _ := os.Hostname()
	a := &alertWebhook{
		dir:      dir,
		gen:      gen,
		now:      time.Now,
		wait:     waitOrWake,
		hostname: cleanLabel(host),
		cfg:      cfg,
		wake:     make(chan struct{}, 1),
		logged:   map[string]time.Time{},
	}
	a.do = a.defaultDo()
	return a, nil
}

// configured reports whether a destination is set.
func (a *alertWebhook) configured() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg != nil
}

// active reports whether a destination is set with at least one alert on:
// the push watcher reads the panes and polls the machines for it then.
func (a *alertWebhook) active() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg != nil && a.cfg.Events.any()
}

// view is the destination as a client sees it.
func (a *alertWebhook) view() webhookView {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := webhookView{Events: defaultWebhookEvents, Link: true}
	if a.cfg == nil {
		return v
	}
	c := a.cfg
	v.Configured, v.Preset, v.Target, v.Events, v.Link, v.Lang = true, c.Preset, webhookTarget(c), c.Events, !c.NoLink, c.Lang
	if c.Preset == presetTelegram {
		v.ChatID = c.ChatID
	}
	v.ReachableLink = c.LinkBase != "" && !linkBaseLoopback(c.LinkBase)
	v.HasLink = !c.NoLink && c.LinkBase != "" && !linkBaseDesktop(c.LinkBase)
	if !a.lastOK.IsZero() {
		v.LastSuccessAt = a.lastOK.UTC().Format(time.RFC3339)
	}
	if !a.lastFail.IsZero() {
		v.LastFailureAt = a.lastFail.UTC().Format(time.RFC3339)
		v.LastError = a.lastError
	}
	return v
}

// save sets the destination from in, made by owner ("" for the password)
// on a page at origin. The owner and the binding change only when the
// destination does: a switch flipped by another device keeps them. Its
// errors are invalid_webhook, or a failed write.
func (a *alertWebhook) save(in webhookInput, owner, origin string) (webhookView, error) {
	if !webhookPresets[in.Preset] {
		return webhookView{}, errInvalidWebhook
	}
	a.mu.Lock()
	old := a.cfg
	same := old != nil && old.Preset == in.Preset
	next := webhookConfig{Preset: in.Preset, Events: defaultWebhookEvents, Lang: "en"}
	if old != nil {
		next.Events, next.NoLink, next.LinkBase, next.Lang = old.Events, old.NoLink, old.LinkBase, old.Lang
	}
	secret := in.URL
	if in.Preset == presetTelegram {
		secret = in.Token
	}
	secret = strings.TrimSpace(secret)
	chat := strings.TrimSpace(in.ChatID)
	switch {
	case secret == "" && same:
		next.Secret = old.Secret
	case in.Preset == presetTelegram:
		if !telegramTokenRe.MatchString(secret) {
			a.mu.Unlock()
			return webhookView{}, errInvalidWebhook
		}
		next.Secret = secret
	default:
		u, err := checkWebhookURL(in.Preset, secret)
		if err != nil {
			a.mu.Unlock()
			return webhookView{}, err
		}
		next.Secret = u
	}
	if in.Preset == presetTelegram {
		if chat == "" && same {
			chat = old.ChatID
		}
		if !telegramChatRe.MatchString(chat) {
			a.mu.Unlock()
			return webhookView{}, errInvalidWebhook
		}
		next.ChatID = chat
	}
	if in.Events != nil {
		if in.Events.Done == "" {
			in.Events.Done = "off"
		}
		if !pushDoneModes[in.Events.Done] {
			a.mu.Unlock()
			return webhookView{}, errInvalidWebhook
		}
		next.Events = *in.Events
	}
	if in.Link != nil {
		next.NoLink = !*in.Link
	}
	switch in.Lang {
	case "en", "vi":
		next.Lang = in.Lang
	case "":
	default:
		next.Lang = "en"
	}
	if linkBaseDesktop(next.LinkBase) {
		next.LinkBase = ""
	}
	// A link to 127.0.0.1 opens on this machine alone: it never replaces
	// one other devices can open. One to the desktop app's origin opens
	// nowhere, so it is never kept.
	if base := originBase(origin); base != "" && !linkBaseDesktop(base) && (!linkBaseLoopback(base) || next.LinkBase == "" || linkBaseLoopback(next.LinkBase)) {
		next.LinkBase = base
	}
	changed := old == nil || old.Preset != next.Preset || old.Secret != next.Secret || old.ChatID != next.ChatID
	if changed {
		next.Owner, next.Gen = owner, a.gen
	} else {
		next.Owner, next.Gen = old.Owner, old.Gen
	}
	if err := saveWebhookConfig(a.dir, &next); err != nil {
		a.mu.Unlock()
		return webhookView{}, err
	}
	a.cfg = &next
	// A corrupt copy kept aside held the secret before this one.
	_ = os.Remove(filepath.Join(a.dir, alertWebhookFile+".bad"))
	if changed {
		a.resetLocked()
	}
	a.mu.Unlock()
	return a.view(), nil
}

// resetLocked forgets what was sent to the previous destination: a send
// still running for it records nothing and is not tried again.
func (a *alertWebhook) resetLocked() {
	a.generation++
	a.pending = nil
	a.lastOK, a.lastFail, a.lastError = time.Time{}, time.Time{}, ""
}

// remove deletes the destination; none is not an error.
func (a *alertWebhook) remove() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.removeLocked()
}

func (a *alertWebhook) removeLocked() error {
	path := filepath.Join(a.dir, alertWebhookFile)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A corrupt copy kept aside still holds a secret.
	if err := os.Remove(path + ".bad"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	a.cfg = nil
	a.resetLocked()
	return nil
}

// removeDevices deletes the destination of a paired device keep does not
// keep (revoked, expired).
func (a *alertWebhook) removeDevices(keep func(id string) bool) error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	owner := ""
	if a.cfg != nil {
		owner = a.cfg.Owner
	}
	a.mu.Unlock()
	// keep may take the device store's lock: never under a.mu.
	if owner == "" || keep(owner) {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg == nil || a.cfg.Owner != owner {
		return nil
	}
	auditf("alert-webhook-removed", "preset", a.cfg.Preset, "reason", "device ended", "device", owner)
	return a.removeLocked()
}
