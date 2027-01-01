package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lamngockhuong/termote/server/webui"
)

// serveConfig holds configuration for the server
type serveConfig struct {
	Port string
	// PWADir serves the PWA from disk instead of the embedded build (PWA
	// development); empty uses the embedded build.
	PWADir string
	User   string
	// Pass is a password known in plain: TERMOTE_PASS, or a config saved
	// before hashes. PassHash is its argon2id hash: the saved config's, or
	// TERMOTE_PASS_HASH (the container). verifier picks one.
	Pass         string
	PassHash     string
	NoAuth       bool
	Bind         string
	AllowedHosts string
	MuxBackend   string
	// HerdrAllowNoAuth lets herdr run with auth disabled. herdr exposes every
	// workspace of the user, so NoAuth alone is refused.
	HerdrAllowNoAuth bool
	// HcAllowNoAuth is the same for hc (every herdr-core terminal). HcBin is
	// hc's absolute path; empty (no saved config) looks it up in PATH.
	HcAllowNoAuth bool
	HcBin         string
	// HcEnv is the core's session (HC_SESSION, HC_SOCKET): saved by start,
	// else (no saved config) the environment's.
	HcEnv hcEnv
	// ClaudeConfigDir and CodexHome are the default directories plan limits
	// read: saved by start, else (no saved config) the environment's; ""
	// is ~/.claude, ~/.codex.
	ClaudeConfigDir string
	CodexHome       string
	// PlanLimitsDir holds the plan limits' consent and the status line's
	// manifest (<stateDir>/plan-limits); empty: the consent cannot be
	// given. StatuslineExe and StatuslineInstall are the stable executable
	// and the install kind the status line wrapper runs (installKind).
	PlanLimitsDir     string
	StatuslineExe     string
	StatuslineInstall string
	// ClaudeHookDir holds the manifest of the hook entries Termote added to
	// Claude Code's settings.json (<stateDir>/claude-hook); empty: the hook
	// cannot be turned on.
	ClaudeHookDir string
	// AllowLocalAddr also accepts the address a request arrived on as its
	// Host (LAN access; see hostAllowlist).
	AllowLocalAddr bool
	// LANNetworksFile keeps the networks --lan is trusted on
	// (lan-networks.json); empty: they are not followed (the container,
	// tests). LANMonitor follows them, for the listener and the routes
	// alike; startServeMode makes it when LAN is on.
	LANNetworksFile string
	LANMonitor      *lanMonitor
	// Tailscale is "host[:port]" to publish over Tailscale HTTPS once
	// listening; empty publishes nothing.
	Tailscale string
	// Cloudflare is the hostname a Cloudflare Tunnel the user runs serves
	// this server on (--cloudflare); it is refused with NoAuth.
	Cloudflare string
	// ProxyClientHeader (canonical form) names the header a proxy in front
	// sets to the client's address, so failed sign-ins count per client
	// (rateKey); "" reads none. ProxyClientAnySource trusts it from any
	// source (the container), else only over loopback.
	ProxyClientHeader    string
	ProxyClientAnySource bool
	// CheckLocalUsers refuses a connection made from this machine by a
	// process of another OS user (see localPeerCheck); set only for a
	// server run from the saved config (native). AllowLocalUsers names the
	// users trusted besides the server's own and root/SYSTEM.
	CheckLocalUsers bool
	AllowLocalUsers []string
	// ViewHomeDirs count as the server user's home dir for a view-only
	// client of the files routes (filesAPI.homeDirs).
	ViewHomeDirs []string
	// FilesDenyDirs are never served by the files routes, even inside a
	// pane's root: the config and state dirs (the secret and the encrypted
	// password).
	FilesDenyDirs []string
	// Places are the folders offered in Files besides the pane's: the
	// saved --allow-path list (native), or TERMOTE_PLACES (the container).
	// PlaceEnv is what each is checked against again before it is served.
	Places   []placeSpec
	PlaceEnv allowPathEnv
	// FilesWriteDenyDirs are never written by a save from the Files view,
	// on top of FilesDenyDirs and UploadDir: the install's data dir.
	FilesWriteDenyDirs []string
	// UploadDir holds images uploaded from the PWA; empty disables uploads.
	UploadDir string
	// TrashDir holds what the Files view deleted, for its Undo; empty
	// disables deletes.
	TrashDir string
	// PushDir holds the Web Push key and the devices' subscriptions; empty
	// disables push.
	PushDir string
	// DevicesDir holds the paired devices; empty disables pairing. Never
	// read or written with NoAuth.
	DevicesDir string
	// TemplatesDir holds the prompt templates every device shares; empty
	// disables them.
	TemplatesDir string
	// RecentGroupsDir holds the groups created last with their directories,
	// shared by every full device; empty disables them.
	RecentGroupsDir string
	// TasksDir holds the tasks the user defined, shared by every device;
	// empty disables them.
	TasksDir string
	// JobsDir holds the job ledger of termote agents (job_store.go); empty
	// disables it.
	JobsDir string
	// WorktreeSetupDir holds each repository's worktree setup and the logs
	// of its runs (worktree_setup_store.go); empty disables it.
	WorktreeSetupDir string
	// AgentStartFlagsDir holds the extra flags each agent kind starts with
	// (agent_start_flags_store.go); empty disables them.
	AgentStartFlagsDir string
	// CLIStartModeDir holds the mode a CLI start that names none takes
	// (cli_start_mode_store.go); empty: such a start asks first.
	CLIStartModeDir string
	// InstanceDir keeps the server's instance id (the snapshot's
	// instanceId); empty gives one that lasts until the server stops.
	InstanceDir string
	// LocalSocketDir holds the local socket the CLI reaches a native
	// server on without the password (<stateDir>/run; Windows uses a named
	// pipe and ignores it); empty opens none (the container, tests).
	LocalSocketDir string
	// MachinesFile lists the machines reached over SSH (machines.json),
	// MachineSSHDir holds Termote's key and known_hosts for them and
	// MachineCtlDir their masters' sockets; empty: no machines (the
	// container, tests).
	MachinesFile  string
	MachineSSHDir string
	MachineCtlDir string
	// ContainerCLISocketDir is where the container's server opens its socket
	// for the host's CLI (container_socket.go); from
	// TERMOTE_CONTAINER_CLI_SOCKET_DIR, in a container only. LocalSocketDir
	// stays empty there.
	ContainerCLISocketDir string
	// MachineBridges (TERMOTE_E2E_MACHINE_BRIDGE, read only without a saved
	// config) joins bridge sockets of servers on this machine instead.
	MachineBridges string
	// NoWeb opens no TCP listener (start --web=false): the server serves
	// its local sockets only, and failing to open the CLI's or the desktop
	// app's is fatal. Native only, from the saved config; never read from
	// the environment.
	NoWeb bool
	// OnListen runs once the port is bound, or with NoWeb once the local
	// sockets are open (serve records its PID then, so a server that cannot
	// bind never replaces the running one's PID file).
	OnListen func()
	// GateWatch makes the watcher that measures the machine for `termote
	// gate` (gate_watch.go); nil (a test) runs none.
	GateWatch func(*systemSampler) *gateWatch
	// CheckGate gives the checks of jobs a slot of `termote gate`
	// (job_check_slot.go); nil (a test): they wait for none.
	CheckGate *checkGate
	// OnFatal runs before serve exits on an error (log.Fatal skips defers),
	// so its PID files do not outlive it.
	OnFatal func()
}

// newServeConfigFromEnv creates config from environment variables with defaults
func newServeConfigFromEnv() serveConfig {
	cfg := serveConfig{
		Port:   envOr("TERMOTE_PORT", "7680"),
		PWADir: os.Getenv("TERMOTE_PWA_DIR"),
		User:   envOr("TERMOTE_USER", "admin"),
		Pass:   os.Getenv("TERMOTE_PASS"),
		// What container up passes: the container never gets the password.
		PassHash: os.Getenv("TERMOTE_PASS_HASH"),
		NoAuth:   os.Getenv("TERMOTE_NO_AUTH") == "true",
		Bind:     envOr("TERMOTE_BIND", "0.0.0.0"),
		// Comma-separated extra hostnames; loopback is always allowed.
		AllowedHosts: os.Getenv("TERMOTE_ALLOWED_HOSTS"),
		MuxBackend:   envOr("TERMOTE_MUX", "tmux"),

		HerdrAllowNoAuth: os.Getenv("TERMOTE_HERDR_ALLOW_NO_AUTH") == "true",
		HcAllowNoAuth:    os.Getenv("TERMOTE_HC_ALLOW_NO_AUTH") == "true",
		HcEnv:            hcEnv{Session: os.Getenv("HC_SESSION"), Socket: os.Getenv("HC_SOCKET")},
		ClaudeConfigDir:  absEnv("CLAUDE_CONFIG_DIR"),
		CodexHome:        absEnv("CODEX_HOME"),
		Places:           parsePlacesEnv(os.Getenv("TERMOTE_PLACES")),
		// Set by container up only with the port published on loopback:
		// what reaches the container then comes from the host, so the
		// header is trusted from any source (the bridge gateway). A server
		// run by hand from the environment trusts it over loopback only.
		ProxyClientHeader:    canonicalProxyHeader(os.Getenv("TERMOTE_PROXY_CLIENT_HEADER")),
		ProxyClientAnySource: envInContainer(),
		MachineBridges:       os.Getenv("TERMOTE_E2E_MACHINE_BRIDGE"),
	}
	// The container's socket for the host's CLI; read in a container only.
	if envInContainer() {
		cfg.ContainerCLISocketDir = os.Getenv("TERMOTE_CONTAINER_CLI_SOCKET_DIR")
	}
	// Where the host user's home dir sits in the container's workspace, when
	// the workspace holds it ("." for the workspace itself).
	if rel := os.Getenv("TERMOTE_WORKSPACE_HOME"); rel != "" && filepath.IsLocal(rel) {
		cfg.ViewHomeDirs = []string{path.Join(containerWorkspace, filepath.ToSlash(rel))}
	}
	return cfg
}

// No TERMOTE_* variable may reach a terminal: any tmux command may start the
// tmux server, which hands the environment it started with to every shell, so
// `env` in a pane would print the password (TERMOTE_PASS) or settings that
// would then configure a server started from that pane.
var termoteEnvKeys = []string{
	"TERMOTE_PASS", "TERMOTE_PASS_HASH", "TERMOTE_USER", "TERMOTE_PORT", "TERMOTE_BIND", "TERMOTE_NO_AUTH",
	"TERMOTE_PWA_DIR", "TERMOTE_ALLOWED_HOSTS", "TERMOTE_MUX", "TERMOTE_HERDR_ALLOW_NO_AUTH",
	"TERMOTE_PROJECT_DIR", "TERMOTE_WORKSPACE_HOME", "TERMOTE_PLACES", "TERMOTE_PROXY_CLIENT_HEADER",
	"TERMOTE_E2E_MACHINE_BRIDGE", "TERMOTE_CONTAINER_CLI_SOCKET_DIR",
}

// scrubTermoteEnv removes every TERMOTE_* variable from the process
// environment once the config is read.
func scrubTermoteEnv() {
	for _, kv := range os.Environ() {
		if isTermoteEnv(kv) {
			k, _, _ := strings.Cut(kv, "=")
			os.Unsetenv(k)
		}
	}
}

// isTermoteEnv reports whether a KEY=value entry is a TERMOTE_* variable.
// Windows keys are case-insensitive, so the match is too.
func isTermoteEnv(kv string) bool {
	k, _, _ := strings.Cut(kv, "=")
	return len(k) > len("TERMOTE_") && strings.EqualFold(k[:len("TERMOTE_")], "TERMOTE_")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// tokenStore manages time-limited tokens with configurable behavior.
type tokenStore struct {
	mu        sync.RWMutex
	tokens    map[string]tokenInfo
	ttl       time.Duration
	singleUse bool
	max       int      // live tokens kept; 0 = unlimited
	order     []string // issue order, used only when max > 0
	// perDevice caps the live tokens of one view-only device (0 = no cap):
	// past it, that device's oldest goes.
	perDevice int
}

// tokenInfo is what a token was issued to.
type tokenInfo struct {
	exp      time.Time
	role     role
	deviceID string
	// sessionID: the password session a stream token was issued to.
	sessionID string
	// session: what a session token's sign-in list shows (session store
	// only).
	session *sessionMeta
	// noPush: a stream token asked for with Basic credentials alone, which
	// a browser attaches to a page of any site's request where it sends no
	// Sec-Fetch-Site (plain HTTP to a LAN address): it never pushes another
	// token out of a full store.
	noPush bool
}

// errTokensBusy: the store is full of tokens a view-only client may not push
// out.
var errTokensBusy = &codedError{code: "busy", msg: "too many open stream requests", status: http.StatusTooManyRequests}

func newTokenStore(ttl time.Duration, singleUse bool) *tokenStore {
	return &tokenStore{
		tokens:    make(map[string]tokenInfo),
		ttl:       ttl,
		singleUse: singleUse,
	}
}

// generate creates a full client's token valid for the configured TTL.
func (s *tokenStore) generate() (string, error) {
	return s.generateFor(roleFull, "")
}

// generateFor creates a token for a client of role r (deviceID: its paired
// device, if any).
func (s *tokenStore) generateFor(r role, deviceID string) (string, error) {
	return s.generateGrant(tokenInfo{role: r, deviceID: deviceID})
}

// generateGrant is generateFor for ti: its role, its paired device, the
// password session it is issued to (sessionID, "" for none) and noPush.
// Sweeps expired tokens to prevent unbounded map growth. In a capped store a
// view-only client's token never pushes out a full client's: it takes the
// oldest view-only one, or errTokensBusy; a full client's takes the oldest
// view-only one first; a noPush one takes none and gets errTokensBusy.
func (s *tokenStore) generateGrant(ti tokenInfo) (string, error) {
	token, err := newRandomToken()
	if err != nil {
		return "", err
	}
	_, err = s.put(token, tokenInfo{role: ti.role, deviceID: ti.deviceID, sessionID: ti.sessionID, noPush: ti.noPush})
	return token, err
}

// newRandomToken returns 16 random bytes as hex.
func newRandomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// droppedToken is a token put removed: expired, or pushed out by the cap.
type droppedToken struct {
	tokenInfo
	expired bool
}

// put stores token with ti (its exp, when zero, the store's ttl from now)
// under the sweep and the caps generateGrant describes, and returns the
// tokens it removed, taken under the same lock as the insert.
//
// exp holds no monotonic reading, so every check compares it with the wall
// clock: the monotonic clock stops while the host sleeps, and a token would
// otherwise outlive its expiry by the time the machine was suspended.
func (s *tokenStore) put(token string, ti tokenInfo) ([]droppedToken, error) {
	now := time.Now()
	if ti.exp.IsZero() {
		ti.exp = now.Add(s.ttl)
	}
	ti.exp = ti.exp.Round(0)
	var dropped []droppedToken
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range s.tokens {
		if now.After(old.exp) {
			delete(s.tokens, k)
			dropped = append(dropped, droppedToken{old, true})
		}
	}
	if s.max > 0 {
		// Forget used and expired tokens, then drop what the caps require.
		// Issue order, not expiry: timestamps can tie on coarse clocks.
		live := s.order[:0]
		for _, k := range s.order {
			if _, ok := s.tokens[k]; ok {
				live = append(live, k)
			}
		}
		drop := func(i int) {
			dropped = append(dropped, droppedToken{s.tokens[live[i]], false})
			delete(s.tokens, live[i])
			live = append(live[:i], live[i+1:]...)
		}
		if ti.role == roleView && ti.deviceID != "" && s.perDevice > 0 {
			var mine []int
			for i, k := range live {
				if s.tokens[k].deviceID == ti.deviceID {
					mine = append(mine, i)
				}
			}
			if len(mine) >= s.perDevice {
				drop(mine[0])
			}
		}
		// A session Basic auth made pushes nobody out: a page of another
		// site can load this server in frames, each sent the saved Basic
		// credentials, and a browser keeps no cookie set in such a frame.
		basic := ti.noPush || ti.session != nil && ti.session.via == sessionViaBasic
		for len(live) >= s.max {
			if basic {
				s.order = live
				return dropped, errTokensBusy
			}
			i := slices.IndexFunc(live, func(k string) bool { return s.tokens[k].role == roleView })
			if i < 0 {
				if ti.role == roleView {
					s.order = live
					return dropped, errTokensBusy
				}
				i = 0
			}
			drop(i)
		}
		s.order = append(live, token)
	}
	s.tokens[token] = ti
	return dropped, nil
}

// validate checks a token. If singleUse is true, consumes the token.
func (s *tokenStore) validate(token string) bool {
	_, ok := s.check(token)
	return ok
}

// consume is validate for a single-use store, returning who the token was
// issued to.
func (s *tokenStore) consume(token string) (tokenInfo, bool) {
	return s.check(token)
}

func (s *tokenStore) check(token string) (tokenInfo, bool) {
	now := time.Now()
	// A capped store of reusable tokens (sessions) keeps the most recently
	// used ones: a token in use moves to the end of the eviction order, so
	// new browser logins drop idle sessions first, not the phone that uses
	// its session all day.
	if !s.singleUse && s.max > 0 {
		s.mu.Lock()
		defer s.mu.Unlock()
		ti, ok := s.tokens[token]
		if !ok || now.After(ti.exp) {
			return tokenInfo{}, false
		}
		if i := slices.Index(s.order, token); i >= 0 {
			s.order = append(append(s.order[:i:i], s.order[i+1:]...), token)
		}
		return ti, true
	}
	// Fast path: read-only check for reusable tokens
	if !s.singleUse {
		s.mu.RLock()
		ti, ok := s.tokens[token]
		s.mu.RUnlock()
		if !ok || now.After(ti.exp) {
			return tokenInfo{}, false
		}
		return ti, true
	}
	// Single-use: need write lock to delete
	s.mu.Lock()
	defer s.mu.Unlock()
	ti, ok := s.tokens[token]
	if !ok || now.After(ti.exp) {
		return tokenInfo{}, false
	}
	delete(s.tokens, token)
	return ti, true
}

// revokeDevice ends every token issued to deviceID.
func (s *tokenStore) revokeDevice(deviceID string) {
	if deviceID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, ti := range s.tokens {
		if ti.deviceID == deviceID {
			delete(s.tokens, k)
		}
	}
}

// revokeSession ends every token issued to the password session sessionID.
func (s *tokenStore) revokeSession(sessionID string) {
	if sessionID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, ti := range s.tokens {
		if ti.sessionID == sessionID {
			delete(s.tokens, k)
		}
	}
}

// revoke ends token before it expires.
func (s *tokenStore) revoke(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, token)
}

// maxStreamTokens caps unused stream tokens an authenticated client can pile
// up; maxViewStreamTokens those of one view-only device.
const (
	maxStreamTokens     = 32
	maxViewStreamTokens = 4
)

// newStreamTokenStore holds the single-use, 30s tokens that open
// /api/mux/stream.
func newStreamTokenStore() *tokenStore {
	s := newTokenStore(30*time.Second, true)
	s.max = maxStreamTokens
	s.perDevice = maxViewStreamTokens
	return s
}

// newMux returns the backend cfg selects (MuxBackend). Background work of the
// backend (herdr's event subscription) runs until ctx ends.
func newMux(ctx context.Context, cfg serveConfig) (Mux, error) {
	backend := cfg.MuxBackend
	switch backend {
	case "hc":
		// herdr-core has no auth of its own: only this machine's user may
		// reach it, never a container's server.
		if runningInContainer() {
			return nil, errors.New("TERMOTE_MUX=hc is not supported in a container; run termote start --mux hc natively")
		}
		bin := cfg.HcBin
		if bin == "" {
			var err error
			if bin, err = exec.LookPath("hc"); err != nil {
				return nil, fmt.Errorf("hc not found in PATH: %w", err)
			}
		}
		if !filepath.IsAbs(bin) {
			return nil, fmt.Errorf("hc at %q is not an absolute path", bin)
		}
		return newHcMux(ctx, bin, hcChildEnv(cfg.HcEnv)), nil
	case "tmux":
		return tmuxMux{}, nil
	case "herdr":
		return newHerdrMux(ctx, herdrSocketPath())
	case "zellij":
		if runtime.GOOS == "windows" {
			return nil, errZellijWindows
		}
		return newZellijMux(ctx)
	}
	return nil, fmt.Errorf("unsupported TERMOTE_MUX %q (supported: tmux, herdr, zellij, hc)", backend)
}

// newServeHandler builds the full handler chain: PWA static files,
// /api/mux/*, auth, Host allowlist and cross-site write protection.
func newServeHandler(cfg serveConfig, m Mux) (http.Handler, error) {
	h, _, _, err := buildServer(cfg, m)
	return h, err
}

// buildServer is newServeHandler plus the hub that owns open terminal streams,
// which the caller must shut down, and the Web Push store (nil without one),
// whose watcher the caller starts.
func buildServer(cfg serveConfig, m Mux) (http.Handler, *streamHub, *pushStore, error) {
	h, hub, push, _, err := buildServerWith(cfg, m)
	return h, hub, push, err
}

// buildServerWith is buildServer that also returns the agent API, whose
// activity tracker the push watcher feeds and whose host stats sampler the
// caller starts.
func buildServerWith(cfg serveConfig, m Mux) (http.Handler, *streamHub, *pushStore, *agentAPI, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, nil, nil, nil, err
	}
	mux := http.NewServeMux()
	tokenStore := newStreamTokenStore()
	allowed := parseAllowedHosts(cfg.AllowedHosts, cfg.AllowLocalAddr)
	hub := newStreamHub(maxStreamsFor(m))
	var sessions *sessionAuth
	if !cfg.NoAuth {
		sessions = newSessionAuth(tokenStore, hub)
	}

	// Prompts a stopped server left for its last starts.
	if dir := startPromptDir(); dir != "" {
		sweepStartPrompts(dir, time.Now())
	}
	var uploads *uploadStore
	if cfg.UploadDir != "" {
		var err error
		if uploads, err = newUploadStore(cfg.UploadDir); err != nil {
			log.Printf("uploads disabled: %v", err)
		}
	}
	var push *pushStore
	if cfg.PushDir != "" {
		var err error
		if push, err = newPushStore(cfg.PushDir, cfg.User, cfg.verifier().genSecret(), cfg.NoAuth); err != nil {
			log.Printf("push notifications disabled: %v", err)
		}
	}
	// The alert destination lives beside the push key, bound to the same
	// password.
	var webhook *alertWebhook
	if push != nil {
		var err error
		if webhook, err = newAlertWebhook(push.dir, push.gen); err != nil {
			log.Printf("alert destinations disabled: %v", err)
		}
	}
	var devices *deviceAuth
	if cfg.DevicesDir != "" && !cfg.NoAuth {
		if store, err := newDeviceStore(cfg.DevicesDir, cfg.User, cfg.verifier().genSecret()); err != nil {
			log.Printf("device pairing disabled: %v", err)
		} else {
			devices = newDeviceAuth(store, tokenStore, hub)
			hub.alive = store.alive
			hub.onShutdown = store.flush
			if push != nil {
				devices.push = push
				push.deviceAlive = store.alive
				// A device revoked or expired while the server was down.
				if err := push.removeDevices(store.alive); err != nil {
					log.Printf("push subscriptions of gone devices: %v", err)
				}
			}
			if webhook != nil {
				devices.webhook = webhook
				webhook.ownerAlive = store.alive
				if err := webhook.removeDevices(store.alive); err != nil {
					log.Printf("alert destination of a gone device: %v", err)
				}
			}
		}
	}
	if sessions != nil {
		var ends []func(id string)
		if devices != nil {
			// A revoked or signed out session's waiting codes pair nothing.
			devices.store.sessionAlive = sessions.alive
			ends = append(ends, func(id string) { devices.codes.dropCreator(sessionCreator(id)) })
		}
		if push != nil {
			push.sessionAlive = sessions.alive
			// Sessions live in memory: none made before this start is alive,
			// so a subscription of one goes, as it goes when its session ends.
			if err := push.removeSessions(sessions.alive); err != nil {
				log.Printf("push subscriptions of ended sessions: %v", err)
			}
			ends = append(ends, func(id string) {
				if err := push.removeSessions(func(s string) bool { return s != id }); err != nil {
					log.Printf("push subscriptions of ended sessions: %v", err)
				}
			})
		}
		sessions.onEnd = func(id string) {
			for _, end := range ends {
				end(id)
			}
		}
	}
	agent := registerMuxRoutes(mux, m, tokenStore, uploads, push)
	agent.webhook = webhook
	// While a device is subscribed to Web Push, and its sign-in has not ended,
	// or an outside destination takes the alerts, every machine is polled for
	// its agents, so their masters stay up.
	agent.machines = newServeMachines(cfg, func() bool { return push != nil && push.anySendable() || webhook.active() })
	if agent.machines != nil {
		agent.machinePoll = newMachinePoller(agent.machines)
	}
	agent.instanceID = loadInstanceID(cfg.InstanceDir)
	agent.devices = devices != nil
	agent.signins = sessions != nil
	registerDeviceRoutes(mux, devices, allowed)
	registerSigninRoutes(mux, sessions, devices, allowed)
	registerLoginLinkRoutes(mux, sessions)
	registerPushRoutes(mux, push)
	registerAlertWebhookRoutes(mux, webhook, allowed)
	clientDebug := newClientDebugLog(cfg.InstanceDir, runningInContainer())
	registerClientDebugRoute(mux, clientDebug)
	agent.clientDebug = clientDebug != nil
	if webhook != nil {
		// A message names a machine's pane by its label, a job by its title.
		webhook.label = func(id string) string {
			label, _ := agent.machines.label(id)
			return label
		}
		webhook.jobTitle = func(id string) string {
			if agent.jobs == nil {
				return ""
			}
			j, _ := agent.jobs.job(id)
			return j.Title
		}
		webhook.scheduleTitle = func(id string) string {
			if agent.schedules == nil {
				return ""
			}
			sc, _ := agent.schedules.get(id)
			return sc.Title
		}
	}
	var templates *templateStore
	if cfg.TemplatesDir != "" {
		var err error
		if templates, err = newTemplateStore(cfg.TemplatesDir); err != nil {
			log.Printf("prompt templates disabled: %v", err)
		}
	}
	agent.templates = templates != nil
	registerTemplateRoutes(mux, templates, allowed)
	agent.planLimits = newServePlanLimits(cfg)
	agent.registerPlanLimitsRoutes(mux)
	if cfg.LocalSocketDir != "" && cfg.ClaudeHookDir != "" {
		agent.claudeHookInst = newClaudeHookInstaller(cfg.ClaudeHookDir, cfg.StatuslineExe, cfg.StatuslineInstall)
	}
	agent.registerClaudeHookRoutes(mux)
	registerDebugProfileRoute(mux)
	registerBackendStartRoute(mux, m)
	registerHcRestoreScreenRoute(mux, m)
	registerHcLayoutSourceRoute(mux, m)
	agent.settings = newSettingsProposals()
	registerSettingsProposalRoutes(mux, agent.settings, allowed)
	var userTasks *taskStore
	if cfg.TasksDir != "" {
		var err error
		if userTasks, err = newTaskStore(cfg.TasksDir); err != nil {
			log.Printf("tasks disabled: %v", err)
		}
	}
	agent.userTasks = userTasks != nil
	registerUserTaskRoutes(mux, userTasks, allowed)
	if cfg.JobsDir != "" {
		jobs, err := newJobStore(cfg.JobsDir)
		if err != nil {
			log.Printf("job ledger disabled: %v", err)
		} else {
			agent.jobs = jobs
		}
	}
	agent.system = newSystemSampler(systemScope(), collectSystem)
	registerSystemRoute(mux, agent.system, allowed)
	if cfg.GateWatch != nil {
		agent.gateWatch = cfg.GateWatch(agent.system)
		registerGateRoute(mux, agent.gateWatch, allowed)
	}
	registerStreamRoutes(mux, m, tokenStore, allowed, hub, agent.activity)
	if z, ok := m.(*zellijMux); ok {
		// A Zellij group's ids change with its session's name.
		z.onRename = func(from, to string) {
			agent.activity.renameGroup(from, to)
			if agent.jobs != nil {
				agent.jobs.renameGroup(from, to)
			}
		}
	}
	// The upload store and the trash are never read through the Files view
	// either: with a pane in the home dir, a deleted .env would otherwise
	// be served under its random name, and the records name other repos.
	files := registerFilesRoutes(mux, m, allowed, append(slices.Clone(cfg.FilesDenyDirs), cfg.UploadDir, cfg.TrashDir))
	files.writeDeny = filesDenyDirs(append(cfg.FilesWriteDenyDirs, cfg.UploadDir, cfg.TrashDir)...)
	files.homeDirs = cfg.ViewHomeDirs
	files.mentions = agent.transcriptMentions
	files.setPlaces(buildPlaces(cfg.Places, cfg.PlaceEnv))
	if h, ok := m.(*hcMux); ok {
		// herdr-core's repository tops resolve as Files does, with the same
		// Places (a Place on a share is refused otherwise on Windows). No
		// snapshot runs before the routes serve, so nothing reads it yet.
		h.roots = files.roots
	}
	scope := systemScope()
	files.wsl = detectWSLWindows(scope)
	files.desktopOpen = scope == scopeHost
	if cfg.TrashDir != "" {
		var err error
		if files.trash, err = newTrashStore(cfg.TrashDir); err != nil {
			log.Printf("trash disabled: %v", err)
		}
	}
	agent.registerCommandsRoute(mux, files, allowed)
	if agent.jobs != nil && files != nil && !runningInContainer() {
		agent.ci = newCIPoller(agent, files, cfg.JobsDir)
	}
	// The dispatcher starts agents on the host's own tools: never in a
	// container, whose agents the user starts.
	if agent.jobs != nil && !runningInContainer() {
		agent.dispatch, agent.checkGate = newDispatcher(cfg.JobsDir), cfg.CheckGate
		// Schedules make jobs for the dispatcher only.
		if sched, err := newScheduleStore(cfg.JobsDir); err != nil {
			log.Printf("schedules disabled: %v", err)
		} else {
			agent.schedules = sched
			agent.runSources = map[string]runTemplateSource{scheduleSource: sched, prTriggerSource: prTriggerTemplates{s: sched}}
			if agent.ci != nil {
				agent.prTriggers = newPRTriggerRunner()
				agent.prLooks = newPRLooks()
				if agent.prProposals, err = newPRProposalStore(cfg.JobsDir); err != nil {
					log.Printf("proposed pull request triggers disabled: %v", err)
				}
				agent.baseFetch = newBaseFetcher(files.git, ghPathOf(agent.ci.gh))
			}
		}
	}
	tasks := registerTaskRoutes(mux, files, userTasks, agent.input)
	agent.tasks = runsTasks(m)
	agent.muxUpdate = tasks.muxUpdate != nil
	var recent *recentGroupStore
	if cfg.RecentGroupsDir != "" {
		var err error
		if recent, err = newRecentGroupStore(cfg.RecentGroupsDir); err != nil {
			log.Printf("recent groups disabled: %v", err)
		}
	}
	agent.recentGroups = recent != nil
	// The same deny list: a group never starts in a denied dir, and none is
	// suggested.
	registerGroupRoutes(mux, m, files.deny, recent, agent.closingGroup)
	registerRecentGroupRoutes(mux, recent, files.deny, allowed)
	registerPaneLayoutRoutes(mux, m, files.deny)
	registerBackendLayoutRoute(mux, m, files.deny, agent)
	// Agents that go along with a switch: what holds them while it runs, and
	// the backend it left, opened as this server would run it.
	agent.holdDir = cfg.InstanceDir
	agent.openLeft = func(ctx context.Context, backend string) (Mux, error) { return openLeftMux(ctx, cfg, backend) }
	registerSwitchAgentRoute(mux, agent)
	registerReorderRoutes(mux, m)
	// tmux, Zellij and herdr-core get worktrees and their nesting from git,
	// on the files routes' runner and resolver.
	nester := newGitNester(files.roots)
	agent.nester = nester
	if hc, ok := m.(*hcMux); ok {
		hc.nester = nester
	}
	agent.wm = worktreeMuxFor(m, files, nester)
	agent.worktreeSlot = newWorktreeSlot()
	agent.setup = newServeWorktreeSetup(cfg.WorktreeSetupDir, m)
	agent.setupProposals = newWorktreeSetupProposals()
	if agent.setup != nil && agent.jobs != nil {
		agent.setup.runs.setOnChange(agent.setupRunChanged)
	}
	registerWorktreeRoutes(mux, m, agent.wm, files.roots, allowed, agent.worktreeSlot, agent.setup)
	registerWorktreeSetupRoutes(mux, &worktreeSetupAPI{m: m, wm: agent.wm, git: files.git, allowed: allowed,
		slot: agent.worktreeSlot, setup: agent.setup, proposals: agent.setupProposals})
	// Streams forwarded to machines have a hub of their own (they never push
	// this server's out), closed with the main one and asking the same
	// device and session stores.
	fwd := newStreamHub(maxForwardedStreams)
	fwd.alive, fwd.sessionAlive = hub.alive, hub.sessionAlive
	hub.linked = append(hub.linked, fwd)
	agent.lan = &lanNetworkAPI{m: cfg.LANMonitor, allowed: allowed, proxyHeader: cfg.ProxyClientHeader}
	registerLANNetworkRoutes(mux, agent.lan)
	registerMachineRoutes(mux, agent, agent.machinePoll, fwd, allowed, cfg.ProxyClientHeader)
	// The extra flags agents start with, changed from the desktop app only.
	if cfg.AgentStartFlagsDir != "" {
		var err error
		if agent.startFlags, err = newAgentStartFlagsStore(cfg.AgentStartFlagsDir); err != nil {
			log.Printf("agent start flags disabled: %v", err)
		}
	}
	mux.HandleFunc(agentStartFlagsRoute, agent.handleStartFlags)
	// The mode a CLI start that names none takes, the user's setting.
	if cfg.CLIStartModeDir != "" {
		var err error
		if agent.cliStartMode, err = newCLIStartModeStore(cfg.CLIStartModeDir); err != nil {
			log.Printf("CLI start mode disabled, CLI starts ask first: %v", err)
		}
	}
	mux.HandleFunc(cliStartModeRoute, agent.handleCLIStartMode)
	// The desktop app's notifications, on the desktop socket only.
	agent.desktopFeed = newDesktopFeed()
	mux.HandleFunc(desktopEventsRoute, agent.desktopFeed.serveHTTP)
	// Unknown /api/ paths get JSON 404 instead of the SPA fallback.
	mux.HandleFunc("/api/", apiNotFound)

	// The 0.x terminal route. A 0.x bundle still cached by a service worker
	// gets a clear JSON error instead of the SPA's HTML.
	mux.HandleFunc("/terminal/", func(w http.ResponseWriter, r *http.Request) {
		jsonError(w, "the /terminal/ endpoint was removed in 1.0; reload the app", http.StatusGone)
	})

	// PWA static files (fallback to index.html for SPA routing)
	pwa := webui.FS(cfg.PWADir)
	mux.Handle("/", spaHandler(pwa))

	handler := agent.holdForSwitch(mux)
	if !cfg.NoAuth {
		handler = newBasicAuth(cfg.User, cfg.verifier(), devices, sessions, authOpts{
			Tailnet:        cfg.Tailscale != "",
			ProxyHeader:    cfg.ProxyClientHeader,
			ProxyAnySource: cfg.ProxyClientAnySource,
		}, handler)
	}
	// Outside basicAuth, so another Termote over the machine bridge signs in
	// as authMachine with --no-auth too.
	handler = bridgeAuth(mux, handler)
	handler = writeGuard(allowed, handler)
	// Inside hostGuard: the policy names the request's Host, so only an
	// allowed one.
	handler = securityHeaders(pwa, handler)
	handler = hostGuard(allowed, handler)
	handler = isolationHeaders(handler)
	return readDeadline(noCacheMiddleware(handler)), hub, push, agent, nil
}

// requestReadTimeout bounds reading one request, its body included:
// ReadHeaderTimeout covers only the headers, and a client that announces a
// body then sends it a byte at a time would otherwise hold its connection
// (and a file descriptor) forever. Bodies are at most 64 KB, but for an
// uploaded image (10 MB) and a saved file (6 MiB + 64 KiB of JSON): their
// handlers extend the deadline to uploadReadTimeout once the request is
// authenticated and holds a slot, a file sent to files/upload (100 MiB)
// gets 2 minutes from each read that brought bytes and 30 at most, and a
// Chat view message with images its own time budget once its body is read. Past
// the deadline, net/http's background read also cancels the request's
// context, so no other handler but the stream may run longer (mux calls
// take at most muxTimeout, git gitTimeout).
var requestReadTimeout = 60 * time.Second

// readDeadline sets requestReadTimeout on every request, the terminal
// stream's included, so a body sent a byte at a time to the stream path is
// cut off like on any other route. A stream that passed every check reads
// for as long as it is open: hijacking the connection for the WebSocket
// clears the deadline. The server clears it too before it reads the
// connection's next request.
func readDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Fails only on a writer without a connection (tests).
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(requestReadTimeout))
		next.ServeHTTP(w, r)
	})
}

// shutdownTimeout bounds how long SIGTERM/SIGINT waits for requests and
// terminal processes before the server exits anyway; it leaves room for a
// stream to escalate to a kill after processKillWait.
const shutdownTimeout = processKillWait + 2*time.Second

// startServeMode starts the server (PWA static files + terminal stream + mux API + basic auth)
func startServeMode(cfg serveConfig) {
	fatal := func(err error) {
		if cfg.OnFatal != nil {
			cfg.OnFatal()
		}
		log.Fatal(err)
	}
	if err := validateConfig(cfg); err != nil {
		fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if !runningInContainer() {
		addBackendToPath(cfg.MuxBackend, hostBackendSearch())
	}
	m, err := newMux(ctx, cfg)
	if err != nil {
		fatal(err)
	}
	switch m.Name() {
	case "tmux":
		reapOrphanTerminals(isTmuxAttachCmdline)
		scrubTmuxSecrets(ctx)
	case "herdr":
		reapOrphanTerminals(isHerdrStreamCmdline)
		// The container's entrypoint starts herdr with a config dir of its
		// own, which serve does not know: serve never starts it there.
		if h, ok := m.(*herdrMux); ok && cfg.InstanceDir != "" {
			h.setAutostart(filepath.Join(cfg.InstanceDir, "herdr-autostart.log"), !runningInContainer())
		}
	case "zellij":
		reapOrphanTerminals(isZellijStreamCmdline)
		warnZellijTermoteEnv()
	}
	// With web off there is no listener: runServer calls OnListen once the
	// local sockets are open, the live CLI socket being what keeps a second
	// server from starting in place of the port.
	var ln net.Listener
	if !cfg.NoWeb {
		if ln, err = net.Listen("tcp", net.JoinHostPort(cfg.Bind, cfg.Port)); err != nil {
			fatal(err)
		}
		ln = guardListener(ln, &cfg)
		if cfg.OnListen != nil {
			cfg.OnListen()
		}
	}
	// After the first signal, a second one kills the process as usual.
	go func() { <-ctx.Done(); stop() }()
	if err := serveAndPublish(ctx, cfg, m, ln); err != nil {
		fatal(err)
	}
}

// serveAndPublish runs the server on ln and, with cfg.Tailscale, publishes
// it over Tailscale while it runs: applied once the port answers, removed
// once the server stopped. With web off (ln nil) nothing is published:
// validateConfig refuses Tailscale then.
func serveAndPublish(ctx context.Context, cfg serveConfig, m Mux, ln net.Listener) error {
	if cfg.Tailscale == "" || ln == nil {
		return runServer(ctx, cfg, m, ln)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	applied := make(chan struct{})
	go func() {
		defer close(applied)
		applyTailscale(ctx, cfg.Tailscale, port)
	}()
	err := runServer(ctx, cfg, m, ln)
	// Not before the apply is over (its commands fail once ctx is done), or
	// it could add the mapping back after it was removed.
	<-applied
	releaseTailscale(cfg.Tailscale, port)
	return err
}

// guardListener wraps the TCP listener in the checks of who connects that cfg
// asks for: other local users, and with LAN access the networks trusted (it
// sets cfg.LANMonitor, which the routes use too).
func guardListener(ln net.Listener, cfg *serveConfig) net.Listener {
	addrs := newMachineAddrs()
	if cfg.CheckLocalUsers {
		if check := newLocalPeerCheck(cfg.AllowLocalUsers); check != nil {
			check.machineAddrs = addrs
			ln = check.listener(ln)
		} else {
			log.Printf("connections from other local users are not checked on this OS")
		}
	}
	if cfg.LANNetworksFile != "" && cfg.AllowLocalAddr {
		cfg.LANMonitor = newLANMonitor(cfg.LANNetworksFile, platformLAN(), addrs, cfg.NoAuth)
		ln = cfg.LANMonitor.listener(ln)
	}
	return ln
}

// runServer serves on ln until ctx is cancelled, then stops accepting
// requests, closes every terminal stream and waits for their processes.
// With ln nil (web off) it serves the local sockets only, and ends when
// every one of them stops serving.
func runServer(ctx context.Context, cfg serveConfig, m Mux, ln net.Listener) error {
	handler, hub, push, agent, err := buildServerWith(cfg, m)
	if err != nil {
		if ln != nil {
			ln.Close()
		}
		return err
	}
	// Here, not in buildServer: a handler built for a test sends nothing
	// and reads no host stats in the background.
	defer agent.machines.stop()
	// No setup or teardown command outlives the server.
	if agent.setup != nil {
		defer agent.setup.runs.stopAll()
	}
	if agent.machinePoll != nil {
		go agent.machinePoll.run(ctx)
	}
	if cfg.LANMonitor != nil {
		cfg.LANMonitor.onAddresses = agent.desktopFeed.publishAddresses
		go cfg.LANMonitor.run(ctx)
	}
	go agent.webhook.run(ctx)
	if w := startPushWatcher(ctx, m, push, agent.desktopFeed, agent.activity, agent.machinePoll, agent.webhook); w != nil {
		agent.settings.setNotify(w.notifySettings)
		agent.setupProposals.setNotify(w.notifyWorktreeSetup)
		if agent.jobs != nil {
			agent.jobs.setOnReview(func(id string) {
				if j, ok := agent.jobs.job(id); ok && j.Check != nil && (j.Check.State == checkFailed || j.Check.State == checkStopped) {
					w.notifyJobCheck(id)
					return
				}
				w.notifyJobReview(id)
			})
		}
		if agent.jobs != nil {
			agent.jobs.setOnUnapproved(w.notifyJobCheck)
		}
		agent.checkNeedsUser = w.notifyJobCheck
		agent.dispatchFailed = w.notifyJobDispatchFailed
		agent.scheduleRun.notify = w.notifySchedule
		if agent.ci != nil {
			agent.ci.onFailed, agent.ci.onMerged, agent.ci.onReviewed = w.notifyJobCIFailed, w.notifyJobMerged, w.notifyJobPRReview
		}
	}
	// After the push hooks: a read that finds something new pushes it.
	if agent.ci != nil {
		go agent.ci.run(ctx)
	}
	// Answers and dismissals the routes could not type at once
	if agent.jobs != nil {
		go agent.runAskDeliverer(ctx)
	}
	// The jobs whose run the user approved, while the user turned it on
	if agent.dispatch != nil {
		go agent.runDispatcher(ctx)
	}
	// Runs due make jobs for it; a run recorded and not made is made first
	if agent.schedules != nil {
		go agent.runSchedules(ctx)
	}
	// New pull requests and new heads of the triggers' repositories
	if agent.prTriggers != nil {
		go agent.runPRTriggers(ctx)
	}
	stopSystem := startSystemSampler(ctx, agent.system)
	if agent.gateWatch != nil {
		// On macOS its samples start programs too.
		stopSampler, stopGate := stopSystem, startGateWatch(ctx, agent.gateWatch)
		stopSystem = func() { stopGate(); stopSampler() }
	}
	defer stopSystem()
	pwa := "embedded"
	if cfg.PWADir != "" {
		pwa, _ = filepath.Abs(cfg.PWADir)
	} else if !webui.Built() {
		pwa = "not built (placeholder page)"
	}
	addr := "its local sockets only (web off)"
	if ln != nil {
		addr = ln.Addr().String()
	}
	log.Printf("Termote server listening on %s (PWA: %s, backend: %s)", addr, pwa, m.Name())
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		ConnContext:       localSocketConnContext,
	}
	// A feed reader's request never ends by itself: ended when shutdown
	// starts, it does not hold Shutdown for its whole budget.
	srv.RegisterOnShutdown(agent.desktopFeed.close)
	// A wait held for the CLI likewise: it polls until a server answers.
	srv.RegisterOnShutdown(agent.holds.close)
	// A question held for the hook is let go: Claude Code's own dialog stays.
	srv.RegisterOnShutdown(agent.claudeHook.closeAll)
	errCh := make(chan error, 1)
	port := cfg.Port
	if ln != nil {
		go func() { errCh <- srv.Serve(ln) }()
		if a, ok := ln.Addr().(*net.TCPAddr); ok {
			port = strconv.Itoa(a.Port)
		}
	}
	// With web off the server is listening once its sockets are open.
	var onOpen func()
	if ln == nil {
		onOpen = cfg.OnListen
	}
	socks, err := serveSockets(srv, cfg, port, onOpen)
	if err != nil {
		srv.Close()
		stopSystem()
		return err
	}
	cleanupSocket := socks.cleanup
	if ln == nil {
		// The only writer to errCh: Shutdown below closes the sockets too,
		// and then nothing reads it any more.
		go func() {
			<-socks.done
			errCh <- errors.New("no local socket is serving any more")
		}()
	}
	select {
	case err := <-errCh:
		srv.Close()
		stopSystem()
		cleanupSocket()
		return err
	case <-ctx.Done():
	}
	log.Printf("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	// Shutdown ignores hijacked connections, so streams are closed by the hub.
	if err := srv.Shutdown(sctx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
	// Shutdown has closed the socket's listener: the CLI finds no socket
	// rather than one nothing answers on.
	stopSystem()
	cleanupSocket()
	if err := hub.shutdown(sctx); err != nil {
		log.Printf("terminal streams still open at exit: %v", err)
	}
	return nil
}

// serveLocalSocket serves srv on the local socket, the machine bridge and
// the desktop socket of port when cfg names a socket dir, and returns what
// removes them once srv is shut down (see serveSockets).
func serveLocalSocket(srv *http.Server, cfg serveConfig, port string) func() {
	socks, _ := serveSockets(srv, cfg, port, nil)
	return socks.cleanup
}

// serverSockets are the local sockets serveSockets opened.
type serverSockets struct {
	// cleanup closes and removes them once srv is shut down.
	cleanup func()
	// done closes once every one of them has stopped serving (at once
	// when none was opened).
	done <-chan struct{}
}

// localSocketSpec is one local socket of the server.
type localSocketSpec struct {
	name, what string
	// without says what is lost when it does not open; required: with web
	// off the server cannot run without it.
	without  string
	required bool
	wrap     func(net.Listener) net.Listener
}

// openedSocket is a local socket open and not served yet.
type openedSocket struct {
	spec    localSocketSpec
	ln      net.Listener
	cleanup func()
}

// serveSockets serves srv on the local socket, the machine bridge and the
// desktop socket of port when cfg names a socket dir. The CLI's is required
// with sign-in on: the CLI sends no password anywhere, so without it no
// command reaches the server. The others, with the port on, are logged when
// they do not open and the server runs all the same: without the bridge, no
// other Termote reaches this one; without the desktop socket, the desktop
// app cannot connect. With web off (cfg.NoWeb) the CLI's and the desktop
// app's are the only way in, so either failing is an error. A required one
// failing closes the sockets already opened again: a second server on the
// port finds the CLI socket live and stops there. The container (cfg.
// ContainerCLISocketDir) opens its CLI socket alone (container_socket.go).
// onOpen (may be nil) runs once every socket is open and before any is
// served, so what it records exists before a client gets an answer (a
// connection made meanwhile waits in the backlog).
func serveSockets(srv *http.Server, cfg serveConfig, port string, onOpen func()) (serverSockets, error) {
	none := make(chan struct{})
	close(none)
	dir := cfg.LocalSocketDir
	specs := []localSocketSpec{
		{port, "local socket for the CLI", "no command of the CLI reaches the server", cfg.NoWeb || !cfg.NoAuth,
			func(l net.Listener) net.Listener { return localSocketListener{l} }},
		{bridgeSocketName(port), "machine bridge", "no other Termote can reach this one", false,
			func(l net.Listener) net.Listener { return bridgeListener{l} }},
		{desktopSocketName(port), "desktop socket", "the desktop app cannot connect", cfg.NoWeb,
			func(l net.Listener) net.Listener { return desktopListener{l} }},
	}
	switch {
	case dir == "" && cfg.ContainerCLISocketDir != "":
		dir, specs = cfg.ContainerCLISocketDir, []localSocketSpec{containerCLISocketSpec(cfg)}
	case dir == "":
		if cfg.NoWeb {
			return serverSockets{cleanup: func() {}, done: none}, errors.New("web is off and no local socket dir is set: nothing could reach the server")
		}
		if onOpen != nil {
			onOpen()
		}
		return serverSockets{cleanup: func() {}, done: none}, nil
	}
	var opened []openedSocket
	// Closed here too: srv.Close may run before Serve has taken the
	// listener, and the cleanup leaves a socket something answers on.
	cleanupAll := func() {
		for _, o := range opened {
			o.ln.Close()
			o.cleanup()
		}
	}
	for _, sp := range specs {
		ln, cleanup, err := openLocalSocket(dir, sp.name)
		if err != nil {
			if sp.required {
				cleanupAll()
				return serverSockets{cleanup: func() {}, done: none}, fmt.Errorf("%s not opened, and %s: %w%s", sp.what, sp.without, err, socketPathHint(err))
			}
			log.Printf("%s not opened (%s): %v", sp.what, sp.without, err)
			continue
		}
		log.Printf("%s: %s", sp.what, ln.Addr())
		opened = append(opened, openedSocket{sp, ln, cleanup})
	}
	if onOpen != nil {
		onOpen()
	}
	var wg sync.WaitGroup
	for _, o := range opened {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.Serve(o.spec.wrap(o.ln)); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("%s: %v", o.spec.what, err)
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	return serverSockets{cleanup: cleanupAll, done: done}, nil
}

// authRateLimiter tracks failed auth attempts per IP, and per /64 for IPv6, to
// prevent brute force attacks.
type authRateLimiter struct {
	mu        sync.Mutex
	failures  map[string][]time.Time // IP or IPv6 /64 → timestamps of recent failures
	lastSweep time.Time              // when addLocked last dropped expired entries
}

// authSweepEvery spaces sweeps of the failures map: sweeping on every failure
// once it holds many keys costs a full scan under the lock each time.
const authSweepEvery = 10 * time.Second

func newAuthRateLimiter() *authRateLimiter {
	return &authRateLimiter{failures: make(map[string][]time.Time)}
}

// authMaxFailures failed attempts per IP within a minute block further ones.
const authMaxFailures = 5

// authMaxPrefixFailures failed attempts within a minute from one IPv6 /64
// block further ones from all of it: a host usually holds a whole /64 and
// could take a new address for each try. It is above authMaxFailures so one
// device's typos do not lock out the other devices of its LAN or tailnet.
const authMaxPrefixFailures = 20

// authMaxProxiedFailures failed attempts within a minute through a proxy, by
// every key together, block further ones through it. tailscale serve proxies
// every tailnet user over loopback, each counted under its own login, and a
// proxy named by --proxy-client-header (cloudflared, ngrok) every Internet
// client, each counted under the address it reports (rateKey). A local
// process (or, in the container, anything reaching its port) can set those
// headers itself: this cap keeps it from guessing faster by changing them,
// while one client's typos still leave the others room to sign in. Attempts
// over loopback without such a key (the CLI, a local browser) have a cap of
// the same size of their own (authLoopbackKey): any 127.x address is a new
// key, and clients through a proxy filling theirs do not lock them out.
const authMaxProxiedFailures = 30

// authProxiedKey counts every failure under a ts: or px: key.
const authProxiedKey = "proxied"

// authLoopbackKey counts every failure over loopback under its address.
const authLoopbackKey = "loopback"

// authTailscalePrefix starts the key of a tailnet user's attempts.
const authTailscalePrefix = "ts:"

// authProxyPrefix starts the key of a client a proxy reported in the
// proxy client header.
const authProxyPrefix = "px:"

// cloudflareClientHeader is the header cloudflared sets to the client's
// address (Cloudflare replaces one the client sent).
const cloudflareClientHeader = "CF-Connecting-IP"

// authOpts says which proxy headers name the client of a sign-in attempt.
type authOpts struct {
	// Tailnet: the server publishes itself over Tailscale (--tailscale), the
	// only case where Tailscale-User-Login is read.
	Tailnet bool
	// ProxyHeader is the header (canonical form) a proxy sets to the
	// client's address: CF-Connecting-IP for cloudflared; "" reads none.
	ProxyHeader string
	// ProxyAnySource trusts ProxyHeader whatever the request came from (the
	// container, which a proxy on the host reaches from the bridge gateway
	// and whose port the CLI then publishes on loopback only); otherwise
	// only over loopback.
	ProxyAnySource bool
	// gate, when set (tests), bounds the argon2 work instead of a new one.
	gate *verifyGate
}

// envInContainer is runningInContainer, for newServeConfigFromEnv (a test
// sets it).
var envInContainer = runningInContainer

// rateKey is the key a sign-in attempt from r counts under: with a proxy
// client header that names an address (proxyClientIP), px:<that address>;
// else, when the server publishes itself over Tailscale (Tailnet) and r came
// over loopback with the Tailscale-User-Login header tailscale serve sets
// for a tailnet user (it removes one the client sent), ts:<login>; else its
// address (requestIP). The proxy's address comes first: cloudflared passes
// on what an Internet client sent, a login included, and always sets its
// header. Off loopback or without --tailscale (another proxy on this machine
// would pass a client's header through), Tailscale-User-Login is ignored.
func rateKey(r *http.Request, o authOpts) string {
	ip := requestIP(r)
	// The desktop app is one client: no header it sends names another.
	if isDesktopSocket(r.Context()) {
		return ip
	}
	if client := proxyClientIP(r, o); client != "" {
		return authProxyPrefix + client
	}
	if a, err := netip.ParseAddr(ip); o.Tailnet && err == nil && a.IsLoopback() {
		if login := capBytes(stripUnsafeRunes(r.Header.Get("Tailscale-User-Login")), 256); login != "" {
			return authTailscalePrefix + login
		}
	}
	return ip
}

// proxyClientIP is the client address the proxy put in o.ProxyHeader, or ""
// when none is configured, r did not come from where the proxy does (over
// loopback, or anywhere with ProxyAnySource), or the value is no IP address.
// Of X-Forwarded-For only the last entry counts: a proxy appends the address
// it saw to what the client sent.
func proxyClientIP(r *http.Request, o authOpts) string {
	if o.ProxyHeader == "" {
		return ""
	}
	if !o.ProxyAnySource {
		a, err := netip.ParseAddr(requestIP(r))
		if err != nil || !a.IsLoopback() {
			return ""
		}
	}
	values := r.Header.Values(o.ProxyHeader)
	if len(values) == 0 {
		return ""
	}
	v := values[len(values)-1]
	if o.ProxyHeader == "X-Forwarded-For" {
		if i := strings.LastIndexByte(v, ','); i >= 0 {
			v = v[i+1:]
		}
	}
	a, err := netip.ParseAddr(strings.TrimSpace(v))
	if err != nil {
		return ""
	}
	return a.WithZone("").Unmap().String()
}

// maxProxyHeaderLen bounds the name of a proxy client header.
const maxProxyHeaderLen = 64

// canonicalProxyHeader is name in canonical form (CF-Connecting-IP is kept
// as Cloudflare spells it), or "" for an empty one.
func canonicalProxyHeader(name string) string {
	name = strings.TrimSpace(name)
	if strings.EqualFold(name, cloudflareClientHeader) {
		return cloudflareClientHeader
	}
	return http.CanonicalHeaderKey(name)
}

// validProxyClientHeader checks a proxy client header's name: an HTTP token
// of at most maxProxyHeaderLen bytes, and none of the headers that carry the
// request's target or credentials.
func validProxyClientHeader(name string) error {
	if name == "" || len(name) > maxProxyHeaderLen {
		return fmt.Errorf("a proxy client header name has 1 to %d characters", maxProxyHeaderLen)
	}
	for _, c := range []byte(name) {
		if !isTokenByte(c) {
			return fmt.Errorf("%q is not a header name", name)
		}
	}
	switch http.CanonicalHeaderKey(name) {
	case "Host", "Cookie", "Authorization", "Proxy-Authorization":
		return fmt.Errorf("%s cannot be the proxy client header", name)
	}
	return nil
}

// isTokenByte reports whether c may appear in an HTTP token (RFC 9110).
func isTokenByte(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

// sharedKey is the key whose cap (authMaxProxiedFailures) an attempt counted
// under key also counts toward: authProxiedKey through a proxy,
// authLoopbackKey over loopback, "" for any other address.
func sharedKey(key string) string {
	if strings.HasPrefix(key, authTailscalePrefix) || strings.HasPrefix(key, authProxyPrefix) {
		return authProxiedKey
	}
	if a, err := netip.ParseAddr(key); err == nil && a.IsLoopback() {
		return authLoopbackKey
	}
	return ""
}

// authPrefix is the /64 of an IPv6 address (zone dropped), or "" for IPv4,
// IPv4-mapped IPv6 and anything that does not parse. A px: key's /64 keeps
// the prefix, apart from the /64 of direct clients.
func authPrefix(ip string) string {
	addr, proxied := strings.CutPrefix(ip, authProxyPrefix)
	a, err := netip.ParseAddr(addr)
	if err != nil || a.Unmap().Is4() {
		return ""
	}
	p, err := a.WithZone("").Prefix(64)
	if err != nil {
		return ""
	}
	if proxied {
		return authProxyPrefix + p.String()
	}
	return p.String()
}

// rateKeyLog names the client of key for a log line: ip, or, for a px: key,
// the address the proxy reported and the proxy's own (that address is only
// what the proxy says).
func rateKeyLog(ip, key string) string {
	if client, ok := strings.CutPrefix(key, authProxyPrefix); ok {
		return client + " via " + ip
	}
	return ip
}

// recentLocked returns ip's failures of the last minute, dropping older
// ones (and the entry once empty). rl.mu must be held.
func (rl *authRateLimiter) recentLocked(ip string, now time.Time) []time.Time {
	cutoff := now.Add(-1 * time.Minute)
	recent := rl.failures[ip]
	filtered := recent[:0]
	for _, t := range recent {
		if t.After(cutoff) {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) == 0 {
		delete(rl.failures, ip)
		return nil
	}
	rl.failures[ip] = filtered
	return filtered
}

// isBlocked returns true if the IP has exceeded 5 failed attempts in the last minute.
func (rl *authRateLimiter) isBlocked(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return len(rl.recentLocked(ip, time.Now())) >= authMaxFailures
}

// reserve checks the limits and counts the attempt as failed in one step,
// before its credentials are compared: a burst of concurrent requests cannot
// all pass the check before any failure is recorded. It returns "" when the
// attempt may go on, else the key that is blocked: ip (a rateKey), its IPv6
// /64, or its sharedKey.
func (rl *authRateLimiter) reserve(ip string) string {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	prefix := authPrefix(ip)
	shared := sharedKey(ip)
	if len(rl.recentLocked(ip, now)) >= authMaxFailures {
		return ip
	}
	if prefix != "" && len(rl.recentLocked(prefix, now)) >= authMaxPrefixFailures {
		return prefix
	}
	if shared != "" && len(rl.recentLocked(shared, now)) >= authMaxProxiedFailures {
		return shared
	}
	rl.addLocked(ip, now)
	if prefix != "" {
		rl.addLocked(prefix, now)
	}
	if shared != "" {
		rl.addLocked(shared, now)
	}
	return ""
}

// refund takes back one reservation of ip: its credentials were right, or
// it sent none.
func (rl *authRateLimiter) refund(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.dropLastLocked(ip)
	if prefix := authPrefix(ip); prefix != "" {
		rl.dropLastLocked(prefix)
	}
	if shared := sharedKey(ip); shared != "" {
		rl.dropLastLocked(shared)
	}
}

// dropLastLocked removes key's newest failure. rl.mu must be held.
func (rl *authRateLimiter) dropLastLocked(key string) {
	f := rl.failures[key]
	switch {
	case len(f) > 1:
		rl.failures[key] = f[:len(f)-1]
	case len(f) == 1:
		delete(rl.failures, key)
	}
}

// record adds a failed attempt for the given IP.
func (rl *authRateLimiter) record(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.addLocked(ip, time.Now())
}

// addLocked adds a failure of ip at now. It sweeps all expired entries when
// the map exceeds 1000 IPs to prevent unbounded growth, at most once per
// authSweepEvery. rl.mu must be held.
func (rl *authRateLimiter) addLocked(ip string, now time.Time) {
	rl.failures[ip] = append(rl.failures[ip], now)
	if len(rl.failures) > 1000 && now.Sub(rl.lastSweep) >= authSweepEvery {
		rl.lastSweep = now
		cutoff := now.Add(-1 * time.Minute)
		for k, times := range rl.failures {
			filtered := times[:0]
			for _, t := range times {
				if t.After(cutoff) {
					filtered = append(filtered, t)
				}
			}
			if len(filtered) == 0 {
				delete(rl.failures, k)
			} else {
				rl.failures[k] = filtered
			}
		}
	}
}

// pwaPublicPaths are paths that must be accessible without authentication.
// Service workers and manifest fetches don't include credentials by default,
// nor does every system that reads the app's icons to add it to a home screen
// (iOS draws the name's first letter when it gets none). The icons are exact
// names of brand images, the same in every install.
var pwaPublicPaths = []string{
	"/manifest.webmanifest",
	"/sw.js",
	"/apple-touch-icon.png",
	"/favicon.ico",
	"/favicon.svg",
	"/pwa-192x192.png",
	"/pwa-512x512.png",
	"/pwa-maskable-512x512.png",
	"/pwa-monochrome-512x512.png",
}

// isPWAPublicPath checks if a path should bypass authentication. The path is
// the decoded r.URL.Path, which the static handler cleans before serving: a
// path that is not already clean (e.g. /workbox-%2f..%2fassets%2fx.js) would
// resolve to a different file, so it is never public.
func isPWAPublicPath(p string) bool {
	if p != path.Clean(p) {
		return false
	}
	if slices.Contains(pwaPublicPaths, p) {
		return true
	}
	// Workbox scripts at the root (e.g., /workbox-*.js), never in a subdirectory
	name, ok := strings.CutPrefix(p, "/workbox-")
	return ok && strings.HasSuffix(name, ".js") && !strings.Contains(name, "/")
}

const (
	sessionCookieName = "termote_session"
	sessionTTL        = 24 * time.Hour
	// maxSessions caps live sessions: each browser login without a valid
	// cookie makes one, and past the cap the least recently used is dropped
	// (its browser signs in again).
	maxSessions = 256
)

// basicAuth wraps a handler with HTTP basic authentication.
// After successful basic auth, sets a session cookie to avoid re-prompting
// (fixes mobile browsers not persisting basic auth across page loads).
// Note: uses r.RemoteAddr for rate limiting. Behind a reverse proxy, all clients
// may share one IP — consider the proxy's own rate limiting in that setup.
func basicAuth(user, pass string, next http.Handler) http.Handler {
	return newBasicAuth(user, plainVerifier(pass), nil, nil, authOpts{}, next)
}

// newBasicAuth is basicAuth that also signs paired devices in (dev, nil
// without a usable device store): their cookie, the /pair form, and Log out
// revoking the device. sessions holds the password sessions (nil: a store of
// its own, which ends no stream). opts names the proxy headers rateKey reads.
func newBasicAuth(user string, pass passwordVerifier, dev *deviceAuth, sessions *sessionAuth, opts authOpts, next http.Handler) http.Handler {
	limiter := newAuthRateLimiter()
	gate := opts.gate
	if gate == nil {
		gate = newVerifyGate(nil)
	}
	// Pairing codes count per client too, but never per tailnet login.
	pairOpts := opts
	pairOpts.Tailnet = false
	if sessions == nil {
		sessions = newSessionAuth(nil, nil)
	}
	// Bounded like hostGuard's rejects, so a password guesser cannot flood
	// the log. The credentials sent are never logged.
	failedLogins := &rateLimitedLog{every: rejectLogEvery}
	blockedLogins := &rateLimitedLog{every: rejectLogEvery}
	failedPairs := &rateLimitedLog{every: rejectLogEvery}
	blockedPairs := &rateLimitedLog{every: rejectLogEvery}

	// credsMatch checks the password first and the username after, both
	// whatever the other gave, in time that does not tell how much of a
	// guess was right, nor whether the username was. A hash is verified in
	// one of gate's slots; busy (the slots and their queue are full) says it
	// was not checked at all.
	credsMatch := func(u, p string) (ok, busy bool) {
		var passOK bool
		if pass.slow() {
			if passOK, busy = gate.verify(pass, p); busy {
				return false, true
			}
		} else {
			passOK = pass.verify(p)
		}
		userOK := subtle.ConstantTimeCompare([]byte(u), []byte(user)) == 1
		return passOK && userOK, false
	}
	// Set session cookie to avoid re-prompting on mobile reloads
	startSession := func(w http.ResponseWriter, r *http.Request, via string) {
		sessionToken, err := sessions.start(r, via)
		if errors.Is(err, errTokensBusy) {
			return // Basic auth keeps signing this browser in
		}
		if err != nil {
			log.Printf("session token generation failed: %v", err)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    sessionToken,
			Path:     "/",
			MaxAge:   int(sessionTTL.Seconds()),
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			Secure:   requestIsHTTPS(r),
		})
	}
	// session returns the id of the request's session, or ok false. Every
	// cookie of the name is tried, not only the first: a sibling subdomain
	// can set one for the parent domain with a longer path, which the
	// browser sends first, and must not hide this host's own.
	session := func(r *http.Request) (string, bool) {
		for _, c := range r.CookiesNamed(sessionCookieName) {
			if id, ok := sessions.lookup(c.Value); ok {
				return id, true
			}
		}
		return "", false
	}
	hasSession := func(r *http.Request) bool {
		_, ok := session(r)
		return ok
	}
	// challenge asks for credentials. A browser gets the sign-in form on a
	// page load and no Basic auth challenge: its prompt would sit on top of
	// the form (two logins at once), and an iOS home-screen app never shows
	// it. Its other requests get none either (fromBrowser). Other clients
	// (curl --anyauth, wget) still get the challenge.
	challenge := func(w http.ResponseWriter, r *http.Request) {
		if isNavigation(r) {
			writeLoginPage(w, http.StatusUnauthorized, loginForm{Next: safeNext(r.URL.RequestURI()), Pairing: dev != nil})
			return
		}
		if !fromBrowser(r) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Terminal Access"`)
		}
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	}
	// login serves the sign-in form (GET) and checks what it posts, under
	// the same rate limit as Basic auth.
	login := func(w http.ResponseWriter, r *http.Request, ip string) {
		switch r.Method {
		case http.MethodGet:
			next := safeNext(r.URL.Query().Get("next"))
			if hasSession(r) {
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
			// A page from before /pair was kept off the service worker's
			// app shell gets the app at /pair, whose first read sends it
			// here with next=/pair?code=…: the pairing form is shown, with
			// the code, instead of a sign-in it has no password for.
			if code, ok := pairNext(r.URL.Query().Get("next")); ok && dev != nil {
				writePairPage(w, http.StatusOK, pairForm{Code: pairPrefill(code)})
				return
			}
			writeLoginPage(w, http.StatusOK, loginForm{Next: next, Pairing: dev != nil})
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if isCrossSiteLogin(r) {
			http.Error(w, "cross-site request rejected", http.StatusForbidden)
			return
		}
		if !isFormPost(r) {
			http.Error(w, "Unsupported Media Type", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		next := safeNext(r.PostForm.Get("next"))
		// A phone's keyboard suggestion ends the username with a space.
		username := strings.TrimSpace(r.PostForm.Get("username"))
		if unknownFormPage(r) {
			writeLoginPage(w, http.StatusForbidden, loginForm{next, unknownPageMsg, username, dev != nil})
			return
		}
		key := rateKey(r, opts)
		if blocked := limiter.reserve(key); blocked != "" {
			blockedLogins.printf("auth: %s blocked after too many failed logins from %s", rateKeyLog(ip, key), blocked)
			writeLoginPage(w, http.StatusTooManyRequests, loginForm{next, "Too many failed attempts. Wait a minute and try again.", username, dev != nil})
			return
		}
		match, busy := credsMatch(username, r.PostForm.Get("password"))
		if busy {
			// Not an attempt: the password was not checked.
			limiter.refund(key)
			w.Header().Set("Retry-After", "5")
			writeLoginPage(w, http.StatusServiceUnavailable, loginForm{next, "The server is busy. Try again in a moment.", username, dev != nil})
			return
		}
		if !match {
			failedLogins.printf("auth: failed login from %s", rateKeyLog(ip, key))
			writeLoginPage(w, http.StatusUnauthorized, loginForm{next, "Wrong username or password.", username, dev != nil})
			return
		}
		limiter.refund(key)
		startSession(w, r, sessionViaForm)
		// Basic auth is not logged: the CLI and its health polls sign in
		// on every request.
		auditf("login", "via", "form", "user", username, "ip", ip)
		http.Redirect(w, r, next, http.StatusSeeOther)
	}

	// loginLink redeems a sign-in link token the CLI's file POSTs (see
	// login_link.go). A wrong or expired token is not counted against the
	// password: every local and tailnet client shares one address, and a
	// few slow browsers would lock the sign-in of all of them; a token is
	// 128 random bits.
	loginLink := func(w http.ResponseWriter, r *http.Request, ip string) {
		switch r.Method {
		case http.MethodGet:
			// Back from the app to this address, or a stray load: the app
			// when signed in, else the sign-in form.
			if hasSession(r) {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			writeLoginPage(w, http.StatusUnauthorized, loginForm{Next: "/", Error: linkExpiredMsg, Pairing: dev != nil})
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if linkCrossSiteRejected(r) {
			http.Error(w, "cross-site request rejected", http.StatusForbidden)
			return
		}
		if !isFormPost(r) {
			http.Error(w, "Unsupported Media Type", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		if _, ok := sessions.links.consume(r.PostForm.Get("t")); !ok {
			writeLoginPage(w, http.StatusUnauthorized, loginForm{Next: "/", Error: linkExpiredMsg, Pairing: dev != nil})
			return
		}
		// A session this browser already has is not seen (its Strict cookie
		// does not come with a cross-site POST): the new cookie replaces it,
		// and the old session stays listed until it expires or is revoked.
		startSession(w, r, sessionViaLink)
		auditf("login", "via", "link", "user", user, "ip", ip)
		writeLinkDonePage(w, safeLinkHash(r.PostForm.Get("hash")))
	}

	// pair serves the pairing form (GET) and redeems the code it posts, under
	// a rate limit of its own. A browser already signed in with full rights
	// is never paired: that would trade its rights for the code's. One that
	// is a view-only device is paired again and its old device revoked.
	pair := func(w http.ResponseWriter, r *http.Request, ip string) {
		if dev == nil {
			writePairPage(w, http.StatusNotImplemented, pairForm{Error: "Pairing is not available on this server.", Closed: true})
			return
		}
		switch r.Method {
		case http.MethodGet:
			writePairPage(w, http.StatusOK, pairForm{Code: pairPrefill(r.URL.Query().Get("code"))})
			return
		case http.MethodPost:
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if isCrossSiteLogin(r) {
			http.Error(w, "cross-site request rejected", http.StatusForbidden)
			return
		}
		if !isFormPost(r) {
			http.Error(w, "Unsupported Media Type", http.StatusUnsupportedMediaType)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		code, name := r.PostForm.Get("code"), r.PostForm.Get("name")
		form := pairForm{Code: pairPrefill(code), Name: cleanDeviceName(name)}
		if unknownFormPage(r) {
			form.Error = unknownPageMsg
			writePairPage(w, http.StatusForbidden, form)
			return
		}
		// A browser whose cookies name a full device, or more than one live
		// device (a sibling subdomain may have planted one), is signed in:
		// pairing it again would replace its own cookie.
		prev, prevOK, _ := dev.deviceCookie(r)
		if hasSession(r) || prevOK && prev.Role == roleFull || !prevOK && len(dev.liveDevices(r)) > 0 {
			writePairPage(w, http.StatusConflict, pairForm{Error: "This browser is already signed in. Log out first to pair it as another device.", Closed: true})
			return
		}
		// No code waiting: nothing can match, so nothing is counted.
		if !dev.codes.waiting() {
			form.Error = "Wrong or expired code."
			writePairPage(w, http.StatusUnauthorized, form)
			return
		}
		pairKey := rateKey(r, pairOpts)
		if blocked := dev.limiter.reserve(pairKey); blocked != "" {
			blockedPairs.printf("auth: %s blocked after too many wrong pairing codes from %s", rateKeyLog(ip, pairKey), blocked)
			form.Error = "Too many wrong codes. Wait a minute and try again."
			writePairPage(w, http.StatusTooManyRequests, form)
			return
		}
		p, ok := dev.codes.redeem(code)
		if !ok {
			failedPairs.printf("auth: wrong pairing code from %s", rateKeyLog(ip, pairKey))
			form.Error = "Wrong or expired code."
			writePairPage(w, http.StatusUnauthorized, form)
			return
		}
		dev.limiter.refund(pairKey)
		token, rec, err := dev.store.add(pairName(p, name, r), p.role, deviceAddOpts{PairedBy: p.creator, ValidFor: p.validFor})
		if err != nil {
			msg := "Pairing failed. Ask for a new code."
			switch {
			case errors.Is(err, errTooManyDevices):
				msg = "Too many paired devices. Revoke one, then ask for a new code."
			case errors.Is(err, errCreatorGone):
				// The device or session that made the code was revoked (or
				// the device expired): not a wrong code, so not counted.
				msg = "This code is no longer valid. Ask for a new code."
			default:
				log.Printf("auth: pairing failed: %v", err)
			}
			writePairPage(w, http.StatusConflict, pairForm{Error: msg, Closed: true})
			return
		}
		auditf("pair", "id", rec.ID, "name", rec.Name, "role", rec.Role, "validUntil", auditUntil(rec.ValidUntil), "pairedBy", rec.PairedBy, "ip", ip)
		if prevOK {
			if err := dev.revoke(prev.ID); err != nil {
				log.Printf("auth: revoke the device paired again: %v", err)
			} else {
				auditf("revoke", "id", prev.ID, "by", "device:"+prev.ID, "via", "repair", "cascade", []string{})
			}
		}
		dev.setCookie(w, r, token)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}

	// logout ends the cookie's session, if any, and expires the cookie. It
	// needs no credentials and counts as no failed login: without a valid
	// session it ends nothing. A paired device's cookie revokes the device.
	logout := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// The session's streams close with it.
		for _, c := range r.CookiesNamed(sessionCookieName) {
			sessions.revokeToken(c.Value)
		}
		if dev != nil {
			if dev.hasDeviceCookie(r) {
				for _, rec := range dev.liveDevices(r) {
					// Revoked meanwhile: logged out all the same.
					err := dev.revoke(rec.ID)
					if err != nil && !errors.Is(err, errUnknownDevice) {
						log.Printf("auth: revoke on log out: %v", err)
						jsonError(w, "internal error", http.StatusInternalServerError)
						return
					}
					if err == nil {
						auditf("revoke", "id", rec.ID, "by", "device:"+rec.ID, "via", "logout", "cascade", []string{})
					}
				}
				dev.clearCookie(w, r)
			}
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
			Secure:   requestIsHTTPS(r),
		})
		w.WriteHeader(http.StatusNoContent)
	}
	serveSignedIn := func(w http.ResponseWriter, r *http.Request, a authInfo) {
		serveAs(next, w, r, a)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip auth for PWA public paths (manifest, service worker, icons)
		if isPWAPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		ip := requestIP(r)
		if r.URL.Path == loginPath {
			login(w, r, ip)
			return
		}
		if r.URL.Path == pairPath {
			pair(w, r, ip)
			return
		}
		if r.URL.Path == loginLinkPath {
			loginLink(w, r, ip)
			return
		}
		if r.URL.Path == logoutPath {
			logout(w, r)
			return
		}

		// The CLI over the local socket, which only the server's own OS
		// user can open: no password needed.
		if isLocalSocket(r.Context()) {
			serveSignedIn(w, r, authInfo{Kind: authLocal, Role: roleFull})
			return
		}
		// The host's CLI in the container (container_socket.go): signed in
		// as the password over TCP signed it in before, never as authLocal.
		if isContainerCLI(r.Context()) {
			serveSignedIn(w, r, authInfo{Kind: authBasic, Role: roleFull})
			return
		}

		// Check session cookie first (mobile browsers drop basic auth)
		if id, ok := session(r); ok {
			serveSignedIn(w, r, authInfo{Kind: authSession, Role: roleFull, SessionID: id})
			return
		}
		if dev != nil {
			// A cookie that names no device (revoked) is cleared; Basic auth
			// may still sign the request in.
			if rec, ok, unknown := dev.deviceCookie(r); ok {
				serveSignedIn(w, r, authInfo{Kind: authDevice, Role: rec.Role, DeviceID: rec.ID})
				return
			} else if unknown {
				dev.clearCookie(w, r)
			}
		}

		// Counted as a failure until the credentials prove right.
		key := rateKey(r, opts)
		if blocked := limiter.reserve(key); blocked != "" {
			blockedLogins.printf("auth: %s blocked after too many failed logins from %s", rateKeyLog(ip, key), blocked)
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok {
			// No credentials provided — prompt browser, don't count as failure
			limiter.refund(key)
			challenge(w, r)
			return
		}
		match, busy := credsMatch(u, p)
		if busy {
			// Not an attempt: the password was not checked.
			limiter.refund(key)
			w.Header().Set("Retry-After", "5")
			http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
			return
		}
		if !match {
			// Wrong credentials — the reservation stays as a failed attempt
			failedLogins.printf("auth: failed login from %s", rateKeyLog(ip, key))
			challenge(w, r)
			return
		}
		limiter.refund(key)
		// Only a browser keeps the cookie: a session made for every request
		// of the CLI or curl would push the real ones out of maxSessions.
		if isBrowser(r) {
			startSession(w, r, sessionViaBasic)
		}
		serveSignedIn(w, r, authInfo{Kind: authBasic, Role: roleFull})
	})
}

// The PWA manifest; Go's table does not know the extension.
func init() { mime.AddExtensionType(".webmanifest", "application/manifest+json") }

// spaHandler serves static files with SPA fallback to index.html
func spaHandler(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Try serving the file directly
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		st, err := fs.Stat(files, name)
		if err == nil && (!st.IsDir() || name == ".") {
			fileServer.ServeHTTP(w, r)
			return
		}
		// A missing asset is a 404, not the app: a stale bundle must fail
		// loudly instead of parsing HTML as JavaScript.
		if name == "assets" || strings.HasPrefix(name, "assets/") {
			http.NotFound(w, r)
			return
		}
		// SPA fallback: serve index.html for unmatched routes (and
		// directories, which are never listed)
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})
}

// isBrowser reports whether r comes from a browser: one that sends
// Sec-Fetch-Mode, a page load, or one that holds a session cookie, even a
// dead one (the CLI and curl never keep it). Over plain HTTP to a LAN
// address a browser sends no Sec-Fetch-* header; its page load still asks
// for text/html, and once its session ends, its app (served by the service
// worker) sends only API reads, with the cookie and the saved Basic auth.
func isBrowser(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Mode") != "" || isNavigation(r) {
		return true
	}
	_, err := r.Cookie(sessionCookieName)
	return err == nil
}

func isWebSocket(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// allowNonNavigationOnly blocks direct browser navigation (Sec-Fetch-Dest: document).
// Allows requests without the header (mobile browsers via LAN/Tailscale may omit it).
// Returns true if the request is allowed.
func allowNonNavigationOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Dest") == "document" {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

// handleTerminalToken returns a handler that generates single-use tokens for
// /api/mux/stream. Direct browser navigation is refused.
func handleTerminalToken(tokens *tokenStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		if !allowNonNavigationOnly(w, r) {
			return
		}
		// A foreign page cannot read the token, but could keep minting them to
		// push the PWA's own out of the bounded store.
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
			jsonError(w, "cross-site request rejected", http.StatusForbidden)
			return
		}
		a, _ := authFrom(r.Context())
		// Basic credentials alone may come from another site's page (see
		// tokenInfo.noPush); a session or a device cookie never does.
		token, err := tokens.generateGrant(tokenInfo{role: requestRole(r.Context()), deviceID: a.DeviceID,
			sessionID: a.SessionID, noPush: a.Kind == authBasic})
		if errors.Is(err, errTokensBusy) {
			jsonErrorCode(w, errTokensBusy.code, errTokensBusy.msg, errTokensBusy.status)
			return
		}
		if err != nil {
			log.Printf("stream token generation failed: %v", err)
			jsonError(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"token": token})
	}
}

// noCacheMiddleware adds no-cache headers to all responses but the hashed
// Vite assets, which never change under the same name. The embedded files
// have no mtime (no Last-Modified, no 304), so assets are marked immutable.
func noCacheMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
			w.Header().Set("Pragma", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
