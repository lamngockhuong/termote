package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// savedConfig is what start saves and serve, restart and update read. The
// native server's settings come first; the container keeps its own, its
// password included: only the username is shared by both.
type savedConfig struct {
	LAN    bool
	NoAuth bool
	// NoWeb turns the TCP port off (start --web=false): the server serves
	// its local sockets only. Saved as the negative, so a config written
	// before it existed keeps the port on.
	NoWeb bool
	Port  int
	// PortPinned: the user chose Port (--port), so it never moves to a free
	// one. portPinnedSaved says the config had the key; without it (a config
	// saved before it existed) loadConfig pins a port other than the default.
	PortPinned      bool
	portPinnedSaved bool
	Tailscale       string
	// Cloudflare is the hostname a Cloudflare Tunnel the user runs serves
	// this server on (--cloudflare); ProxyClientHeader the header set with
	// --proxy-client-header (see proxyClientHeader).
	Cloudflare        string
	ProxyClientHeader string
	Mux               string
	AllowHosts        []string // hosts added with --allow-host only
	AllowLocalUsers   []string // OS users added with --allow-local-user
	// AllowPaths are the folders added with --allow-path, offered as Places
	// in Files.
	AllowPaths       []string
	HerdrAllowNoAuth bool
	// HcAllowNoAuth lets --mux hc run without auth; HcBin is hc's absolute
	// path, found by start (--mux hc).
	HcAllowNoAuth bool
	HcBin         string
	// HcEnv is the herdr-core session the shell running start talks to
	// (HC_SESSION, HC_SOCKET), so the service reaches the same core: Windows
	// tasks take no environment of their own.
	HcEnv hcEnv
	// ClaudeConfigDir and CodexHome are the CLAUDE_CONFIG_DIR and CODEX_HOME
	// of the shell running start: the service has no shell environment, and
	// plan limits read the accounts of these directories by default.
	ClaudeConfigDir string
	CodexHome       string
	// User is the Basic auth username, shared by native and container; ""
	// (a config saved before it existed) means admin.
	User string
	// Password is the native server's, decrypted. The container never gets
	// it: code running there could sign in to the host with it.
	Password string
	// PasswordUnreadable is set when a saved password exists but cannot be
	// decrypted (the secret file is gone, or another user); start then sets
	// a new one.
	PasswordUnreadable bool
	// Container holds `termote container up`'s settings; nil until used.
	Container *containerConfig
}

// containerConfig is the container's part of the config.
type containerConfig struct {
	LAN    bool
	NoAuth bool
	Port   int
	// PortPinned and portPinnedSaved are as in savedConfig.
	PortPinned      bool
	portPinnedSaved bool
	Tailscale       string
	// Cloudflare and ProxyClientHeader are the container's own, as in
	// savedConfig.
	Cloudflare        string
	ProxyClientHeader string
	AllowHosts        []string
	AllowPaths        []string // host folders mounted as Places
	Workspace         string
	// Mux is the backend inside the container, apart from the native one;
	// "" until the first up picks one.
	Mux              string
	HerdrAllowNoAuth bool
	// Password is the container's own, decrypted, never the native
	// server's; "" in a config saved before it had one (container up then
	// sets a new one). PasswordUnreadable is as for the native one.
	Password           string
	PasswordUnreadable bool
}

// savedContainer keeps the container's settings when the native ones are
// saved.
func (c *cli) savedContainer(saved *savedConfig) *containerConfig {
	if saved == nil {
		return nil
	}
	return saved.Container
}

// authUser is the Basic auth username: the saved one, else admin.
func (s *savedConfig) authUser() string {
	if s == nil || s.User == "" {
		return adminUser
	}
	return s.User
}

// keptPassword is the password one side (native or container) saves: the
// new one, or with auth off (an empty one) its own saved one, kept for when
// auth is turned on again.
func keptPassword(pass, saved string) string {
	if pass == "" {
		return saved
	}
	return pass
}

// passwordFor is the saved password the CLI sends to the server on port: the
// container's on the container's saved port, else the native server's. The
// native password never goes to the container's port, not even when both are
// saved on one port: the container may be the one listening there.
func (s *savedConfig) passwordFor(port int) string {
	switch {
	case s == nil:
		return ""
	case s.Container != nil && s.Container.Port == port:
		return s.Container.Password
	}
	return s.Password
}

// loadConfig returns nil when no config was saved yet.
func (c *cli) loadConfig() (*savedConfig, error) {
	data, err := os.ReadFile(c.configFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg *savedConfig
	if c.goos == "windows" {
		cfg, err = parseWindowsConfig(data)
	} else {
		cfg, err = parseUnixConfig(data, c.readSecret)
	}
	if err != nil {
		return nil, err
	}
	// A config saved before ports could move: a port other than the default
	// was chosen with --port.
	if !cfg.portPinnedSaved {
		cfg.PortPinned = cfg.Port != 0 && cfg.Port != c.defaultPort()
	}
	if cc := cfg.Container; cc != nil && !cc.portPinnedSaved {
		cc.PortPinned = cc.Port != 0 && cc.Port != containerPort
	}
	return cfg, nil
}

func (c *cli) saveConfig(cfg savedConfig) error {
	if err := os.MkdirAll(c.configDir(), 0o700); err != nil {
		return err
	}
	var data []byte
	var err error
	if c.goos == "windows" {
		data, err = formatWindowsConfig(cfg, time.Now())
	} else {
		var key string
		if key, err = c.ensureSecret(); err != nil {
			return err
		}
		data, err = formatUnixConfig(cfg, key)
	}
	if err != nil {
		return err
	}
	// Write a temp file and rename it, so a crash never leaves a half
	// written config (and the saved password) behind.
	path := c.configFile()
	tmp := path + ".tmp"
	os.Remove(tmp)
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if c.goos == "windows" {
		if err := restrictToOwner(tmp); err != nil {
			c.warnf("Could not restrict config permissions: %v", err)
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// secretFile holds the key the saved password is encrypted with on Unix: 32
// random bytes, hex, readable by the owner only. The password is therefore
// protected by file permissions; the secret only keeps it out of plain text
// in the config (and out of backups that copy the config alone).
func (c *cli) secretFile() string { return filepath.Join(c.configDir(), "secret") }

// readSecret returns the key, or "" when there is none (decryption then
// fails and the password counts as unreadable).
func (c *cli) readSecret() string {
	b, err := os.ReadFile(c.secretFile())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ensureSecret returns the key, creating it on first use.
func (c *cli) ensureSecret() (string, error) {
	if k := c.readSecret(); len(k) == 64 {
		return k, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	k := hex.EncodeToString(b)
	if err := os.MkdirAll(c.configDir(), 0o700); err != nil {
		return "", err
	}
	tmp := c.secretFile() + ".tmp"
	os.Remove(tmp)
	if err := os.WriteFile(tmp, []byte(k+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, c.secretFile()); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return k, nil
}

// Unix format: KEY="value" lines, parsed without sourcing.
const (
	keyLAN          = "TERMOTE_LAN"
	keyNoAuth       = "TERMOTE_NO_AUTH"
	keyNoWeb        = "TERMOTE_NO_WEB" // written only when true
	keyPort         = "TERMOTE_PORT"
	keyPortPinned   = "TERMOTE_PORT_PINNED"
	keyTailscale    = "TERMOTE_TAILSCALE"
	keySavedPass    = "TERMOTE_SAVED_PASS"
	keySavedPassMAC = "TERMOTE_SAVED_PASS_MAC"
	// The container's own password, encrypted like the native one, with a
	// MAC of its own; present once container up saved one.
	keyContainerSavedPass    = "TERMOTE_CONTAINER_SAVED_PASS"
	keyContainerSavedPassMAC = "TERMOTE_CONTAINER_SAVED_PASS_MAC"
	keyMux                   = "TERMOTE_MUX"
	keyAllowedHosts          = "TERMOTE_ALLOWED_HOSTS"
	keyHerdrAllowNoAuth      = "TERMOTE_HERDR_ALLOW_NO_AUTH"
	keyHcAllowNoAuth         = "TERMOTE_HC_ALLOW_NO_AUTH"
	keyHcBin                 = "TERMOTE_HC_BIN"
	keyHcSession             = "TERMOTE_HC_SESSION"
	keyHcSocket              = "TERMOTE_HC_SOCKET"
	keyClaudeConfigDir       = "TERMOTE_CLAUDE_CONFIG_DIR"
	keyCodexHome             = "TERMOTE_CODEX_HOME"
	keyUser                  = "TERMOTE_USER"
	keyAllowLocalUsers       = "TERMOTE_ALLOWED_LOCAL_USERS"
	keyAllowPaths            = "TERMOTE_ALLOWED_PATHS" // ':'-separated
	keyCloudflare            = "TERMOTE_CLOUDFLARE"
	keyProxyHeader           = "TERMOTE_PROXY_CLIENT_HEADER"

	// The container's keys; present once `container up` ran.
	keyContainerLAN         = "TERMOTE_CONTAINER_LAN"
	keyContainerNoAuth      = "TERMOTE_CONTAINER_NO_AUTH"
	keyContainerPort        = "TERMOTE_CONTAINER_PORT"
	keyContainerPortPinned  = "TERMOTE_CONTAINER_PORT_PINNED"
	keyContainerTailscale   = "TERMOTE_CONTAINER_TAILSCALE"
	keyContainerHosts       = "TERMOTE_CONTAINER_ALLOWED_HOSTS"
	keyContainerPaths       = "TERMOTE_CONTAINER_ALLOWED_PATHS"
	keyContainerWorkspace   = "TERMOTE_CONTAINER_WORKSPACE"
	keyContainerMux         = "TERMOTE_CONTAINER_MUX"
	keyContainerHerdrNoAuth = "TERMOTE_CONTAINER_HERDR_ALLOW_NO_AUTH"
	keyContainerCloudflare  = "TERMOTE_CONTAINER_CLOUDFLARE"
	keyContainerProxyHeader = "TERMOTE_CONTAINER_PROXY_CLIENT_HEADER"
)

func parseUnixConfig(data []byte, key func() string) (*savedConfig, error) {
	kv := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		// Quotes are dropped, never interpreted.
		kv[k] = strings.ReplaceAll(v, `"`, "")
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	cfg := &savedConfig{
		LAN:               kv[keyLAN] == "true",
		NoAuth:            kv[keyNoAuth] == "true",
		NoWeb:             kv[keyNoWeb] == "true",
		Tailscale:         kv[keyTailscale],
		Cloudflare:        kv[keyCloudflare],
		ProxyClientHeader: kv[keyProxyHeader],
		Mux:               kv[keyMux],
		AllowHosts:        splitHosts(kv[keyAllowedHosts]),
		AllowLocalUsers:   splitHosts(kv[keyAllowLocalUsers]),
		AllowPaths:        splitPaths(kv[keyAllowPaths]),
		HerdrAllowNoAuth:  kv[keyHerdrAllowNoAuth] == "true",
		HcAllowNoAuth:     kv[keyHcAllowNoAuth] == "true",
		HcBin:             kv[keyHcBin],
		HcEnv:             hcEnv{Session: kv[keyHcSession], Socket: kv[keyHcSocket]},
		ClaudeConfigDir:   kv[keyClaudeConfigDir],
		CodexHome:         kv[keyCodexHome],
		User:              kv[keyUser],
	}
	cfg.Port, _ = strconv.Atoi(kv[keyPort])
	_, cfg.portPinnedSaved = kv[keyPortPinned]
	cfg.PortPinned = kv[keyPortPinned] == "true"
	if _, ok := kv[keyContainerPort]; ok {
		cc := &containerConfig{
			LAN:               kv[keyContainerLAN] == "true",
			NoAuth:            kv[keyContainerNoAuth] == "true",
			Tailscale:         kv[keyContainerTailscale],
			Cloudflare:        kv[keyContainerCloudflare],
			ProxyClientHeader: kv[keyContainerProxyHeader],
			AllowHosts:        splitHosts(kv[keyContainerHosts]),
			AllowPaths:        splitPaths(kv[keyContainerPaths]),
			Workspace:         kv[keyContainerWorkspace],
			Mux:               kv[keyContainerMux],
			HerdrAllowNoAuth:  kv[keyContainerHerdrNoAuth] == "true",
		}
		cc.Port, _ = strconv.Atoi(kv[keyContainerPort])
		_, cc.portPinnedSaved = kv[keyContainerPortPinned]
		cc.PortPinned = kv[keyContainerPortPinned] == "true"
		if enc := kv[keyContainerSavedPass]; enc != "" {
			pass, err := decryptPassword(enc, kv[keyContainerSavedPassMAC], key(), containerPasswordMAC)
			cc.Password, cc.PasswordUnreadable = pass, err != nil
		}
		cfg.Container = cc
	}
	if enc := kv[keySavedPass]; enc != "" {
		pass, err := decryptSavedPassword(enc, kv[keySavedPassMAC], key())
		cfg.Password, cfg.PasswordUnreadable = pass, err != nil
	}
	return cfg, nil
}

// encryptPassword is pass in the openssl format with its MAC (macOf), or two
// empty strings for no password.
func encryptPassword(pass, key string, macOf func(enc, key string) string) (enc, mac string, err error) {
	if pass == "" {
		return "", "", nil
	}
	if enc, err = encryptOpenSSL(pass, key); err != nil {
		return "", "", err
	}
	return enc, macOf(enc, key), nil
}

func formatUnixConfig(cfg savedConfig, key string) ([]byte, error) {
	enc, mac, err := encryptPassword(cfg.Password, key, passwordMAC)
	if err != nil {
		return nil, err
	}
	ccEnc, ccMAC := "", ""
	if cc := cfg.Container; cc != nil {
		if ccEnc, ccMAC, err = encryptPassword(cc.Password, key, containerPasswordMAC); err != nil {
			return nil, err
		}
	}
	values := []string{cfg.Tailscale, cfg.Cloudflare, cfg.ProxyClientHeader, cfg.Mux, strings.Join(cfg.AllowHosts, ","), strings.Join(cfg.AllowLocalUsers, ","), cfg.User, cfg.HcBin, cfg.HcEnv.Session, cfg.HcEnv.Socket, cfg.ClaudeConfigDir, cfg.CodexHome}
	paths := slices.Clone(cfg.AllowPaths)
	if cc := cfg.Container; cc != nil {
		values = append(values, cc.Tailscale, cc.Cloudflare, cc.ProxyClientHeader, strings.Join(cc.AllowHosts, ","), cc.Workspace, cc.Mux)
		paths = append(paths, cc.AllowPaths...)
	}
	// The path lists are ':'-separated.
	for _, p := range paths {
		if strings.Contains(p, ":") {
			return nil, fmt.Errorf("--allow-path %s: ':' cannot be saved in the config on this system", p)
		}
	}
	for _, v := range append(values, paths...) {
		if strings.ContainsAny(v, "\"\n\r") {
			return nil, fmt.Errorf("invalid config value %q", v)
		}
	}
	var b strings.Builder
	w := func(k, v string) { fmt.Fprintf(&b, "%s=\"%s\"\n", k, v) }
	b.WriteString("# Termote config (written by termote start)\n")
	w(keyLAN, strconv.FormatBool(cfg.LAN))
	w(keyNoAuth, strconv.FormatBool(cfg.NoAuth))
	if cfg.NoWeb {
		w(keyNoWeb, "true")
	}
	w(keyPort, strconv.Itoa(cfg.Port))
	w(keyPortPinned, strconv.FormatBool(cfg.PortPinned))
	w(keyTailscale, cfg.Tailscale)
	w(keySavedPass, enc)
	w(keySavedPassMAC, mac)
	w(keyMux, cfg.Mux)
	w(keyAllowedHosts, strings.Join(cfg.AllowHosts, ","))
	w(keyHerdrAllowNoAuth, strconv.FormatBool(cfg.HerdrAllowNoAuth))
	if cfg.Mux == "hc" || cfg.HcAllowNoAuth {
		w(keyHcAllowNoAuth, strconv.FormatBool(cfg.HcAllowNoAuth))
		w(keyHcBin, cfg.HcBin)
		w(keyHcSession, cfg.HcEnv.Session)
		w(keyHcSocket, cfg.HcEnv.Socket)
	}
	w(keyUser, cfg.User)
	if cfg.ClaudeConfigDir != "" {
		w(keyClaudeConfigDir, cfg.ClaudeConfigDir)
	}
	if cfg.CodexHome != "" {
		w(keyCodexHome, cfg.CodexHome)
	}
	if len(cfg.AllowLocalUsers) > 0 {
		w(keyAllowLocalUsers, strings.Join(cfg.AllowLocalUsers, ","))
	}
	if len(cfg.AllowPaths) > 0 {
		w(keyAllowPaths, strings.Join(cfg.AllowPaths, ":"))
	}
	if cfg.Cloudflare != "" {
		w(keyCloudflare, cfg.Cloudflare)
	}
	if cfg.ProxyClientHeader != "" {
		w(keyProxyHeader, cfg.ProxyClientHeader)
	}
	if cc := cfg.Container; cc != nil {
		w(keyContainerLAN, strconv.FormatBool(cc.LAN))
		w(keyContainerNoAuth, strconv.FormatBool(cc.NoAuth))
		w(keyContainerPort, strconv.Itoa(cc.Port))
		w(keyContainerPortPinned, strconv.FormatBool(cc.PortPinned))
		w(keyContainerTailscale, cc.Tailscale)
		w(keyContainerHosts, strings.Join(cc.AllowHosts, ","))
		if len(cc.AllowPaths) > 0 {
			w(keyContainerPaths, strings.Join(cc.AllowPaths, ":"))
		}
		w(keyContainerWorkspace, cc.Workspace)
		w(keyContainerMux, cc.Mux)
		w(keyContainerHerdrNoAuth, strconv.FormatBool(cc.HerdrAllowNoAuth))
		if cc.Cloudflare != "" {
			w(keyContainerCloudflare, cc.Cloudflare)
		}
		if cc.ProxyClientHeader != "" {
			w(keyContainerProxyHeader, cc.ProxyClientHeader)
		}
		if ccEnc != "" {
			w(keyContainerSavedPass, ccEnc)
			w(keyContainerSavedPassMAC, ccMAC)
		}
	}
	return []byte(b.String()), nil
}

// windowsConfigFile is the JSON config on Windows; the passwords (the native
// server's here, the container's in Container) are DPAPI encrypted for the
// current user.
type windowsConfigFile struct {
	Lan              bool                 `json:"Lan"`
	NoAuth           bool                 `json:"NoAuth"`
	NoWeb            bool                 `json:"NoWeb,omitempty"`
	Port             int                  `json:"Port"`
	PortPinned       *bool                `json:"PortPinned"`
	Tailscale        string               `json:"Tailscale"`
	Cloudflare       string               `json:"Cloudflare,omitempty"`
	ProxyHeader      string               `json:"ProxyClientHeader,omitempty"`
	EncryptedPass    string               `json:"EncryptedPass"`
	Mux              string               `json:"Mux,omitempty"`
	AllowHost        []string             `json:"AllowHost,omitempty"`
	AllowLocalUser   []string             `json:"AllowLocalUser,omitempty"`
	AllowPath        []string             `json:"AllowPath,omitempty"`
	HerdrAllowNoAuth bool                 `json:"HerdrAllowNoAuth,omitempty"`
	HcAllowNoAuth    bool                 `json:"HcAllowNoAuth,omitempty"`
	HcBin            string               `json:"HcBin,omitempty"`
	HcSession        string               `json:"HcSession,omitempty"`
	HcSocket         string               `json:"HcSocket,omitempty"`
	ClaudeConfigDir  string               `json:"ClaudeConfigDir,omitempty"`
	CodexHome        string               `json:"CodexHome,omitempty"`
	User             string               `json:"User,omitempty"`
	Container        *windowsContainerCfg `json:"Container,omitempty"`
	SavedAt          string               `json:"SavedAt"`
}

type windowsContainerCfg struct {
	Lan              bool     `json:"Lan"`
	NoAuth           bool     `json:"NoAuth"`
	Port             int      `json:"Port"`
	PortPinned       *bool    `json:"PortPinned"`
	Tailscale        string   `json:"Tailscale,omitempty"`
	Cloudflare       string   `json:"Cloudflare,omitempty"`
	ProxyHeader      string   `json:"ProxyClientHeader,omitempty"`
	AllowHost        []string `json:"AllowHost,omitempty"`
	AllowPath        []string `json:"AllowPath,omitempty"`
	Workspace        string   `json:"Workspace,omitempty"`
	Mux              string   `json:"Mux,omitempty"`
	HerdrAllowNoAuth bool     `json:"HerdrAllowNoAuth,omitempty"`
	EncryptedPass    string   `json:"EncryptedPass,omitempty"`
}

// dpapiProtect and dpapiUnprotect encrypt for the current Windows user; they
// are variables so tests on any OS can exercise the Windows format.
var (
	dpapiProtect   = protectCurrentUser
	dpapiUnprotect = unprotectCurrentUser
)

func parseWindowsConfig(data []byte) (*savedConfig, error) {
	// Windows PowerShell 5.1 writes UTF-8 with a BOM.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var f windowsConfigFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	cfg := &savedConfig{
		LAN:               f.Lan,
		NoAuth:            f.NoAuth,
		NoWeb:             f.NoWeb,
		Port:              f.Port,
		Tailscale:         f.Tailscale,
		Cloudflare:        f.Cloudflare,
		ProxyClientHeader: f.ProxyHeader,
		Mux:               f.Mux,
		AllowHosts:        f.AllowHost,
		AllowLocalUsers:   f.AllowLocalUser,
		AllowPaths:        f.AllowPath,
		HerdrAllowNoAuth:  f.HerdrAllowNoAuth,
		HcAllowNoAuth:     f.HcAllowNoAuth,
		HcBin:             f.HcBin,
		HcEnv:             hcEnv{Session: f.HcSession, Socket: f.HcSocket},
		ClaudeConfigDir:   f.ClaudeConfigDir,
		CodexHome:         f.CodexHome,
		User:              f.User,
	}
	if f.PortPinned != nil {
		cfg.PortPinned, cfg.portPinnedSaved = *f.PortPinned, true
	}
	if cc := f.Container; cc != nil {
		cfg.Container = &containerConfig{LAN: cc.Lan, NoAuth: cc.NoAuth, Port: cc.Port, Tailscale: cc.Tailscale, Cloudflare: cc.Cloudflare, ProxyClientHeader: cc.ProxyHeader,
			AllowHosts: cc.AllowHost, AllowPaths: cc.AllowPath,
			Workspace: cc.Workspace, Mux: cc.Mux, HerdrAllowNoAuth: cc.HerdrAllowNoAuth}
		if cc.PortPinned != nil {
			cfg.Container.PortPinned, cfg.Container.portPinnedSaved = *cc.PortPinned, true
		}
		cfg.Container.Password, cfg.Container.PasswordUnreadable = dpapiDecryptPassword(cc.EncryptedPass)
	}
	cfg.Password, cfg.PasswordUnreadable = dpapiDecryptPassword(f.EncryptedPass)
	return cfg, nil
}

// dpapiDecryptPassword reads an EncryptedPass field: "" is no password; one
// that does not decrypt is unreadable.
func dpapiDecryptPassword(enc string) (pass string, unreadable bool) {
	if enc == "" {
		return "", false
	}
	blob, err := base64.StdEncoding.DecodeString(enc)
	var plain []byte
	if err == nil {
		plain, err = dpapiUnprotect(blob)
	}
	if err != nil {
		return "", true
	}
	return string(plain), false
}

// dpapiEncryptPassword is the EncryptedPass field of pass ("" for none).
func dpapiEncryptPassword(pass string) (string, error) {
	if pass == "" {
		return "", nil
	}
	blob, err := dpapiProtect([]byte(pass))
	if err != nil {
		return "", fmt.Errorf("encrypt password: %w", err)
	}
	return base64.StdEncoding.EncodeToString(blob), nil
}

func formatWindowsConfig(cfg savedConfig, now time.Time) ([]byte, error) {
	f := windowsConfigFile{
		Lan:              cfg.LAN,
		NoAuth:           cfg.NoAuth,
		NoWeb:            cfg.NoWeb,
		Port:             cfg.Port,
		PortPinned:       &cfg.PortPinned,
		Tailscale:        cfg.Tailscale,
		Cloudflare:       cfg.Cloudflare,
		ProxyHeader:      cfg.ProxyClientHeader,
		Mux:              cfg.Mux,
		AllowHost:        cfg.AllowHosts,
		AllowLocalUser:   cfg.AllowLocalUsers,
		AllowPath:        cfg.AllowPaths,
		HerdrAllowNoAuth: cfg.HerdrAllowNoAuth,
		HcAllowNoAuth:    cfg.HcAllowNoAuth,
		HcBin:            cfg.HcBin,
		HcSession:        cfg.HcEnv.Session,
		HcSocket:         cfg.HcEnv.Socket,
		ClaudeConfigDir:  cfg.ClaudeConfigDir,
		CodexHome:        cfg.CodexHome,
		User:             cfg.User,
		SavedAt:          now.Format(time.RFC3339),
	}
	if cc := cfg.Container; cc != nil {
		f.Container = &windowsContainerCfg{Lan: cc.LAN, NoAuth: cc.NoAuth, Port: cc.Port, PortPinned: &cc.PortPinned, Tailscale: cc.Tailscale, Cloudflare: cc.Cloudflare, ProxyHeader: cc.ProxyClientHeader,
			AllowHost: cc.AllowHosts, AllowPath: cc.AllowPaths,
			Workspace: cc.Workspace, Mux: cc.Mux, HerdrAllowNoAuth: cc.HerdrAllowNoAuth}
		var err error
		if f.Container.EncryptedPass, err = dpapiEncryptPassword(cc.Password); err != nil {
			return nil, err
		}
	}
	var err error
	if f.EncryptedPass, err = dpapiEncryptPassword(cfg.Password); err != nil {
		return nil, err
	}
	return json.MarshalIndent(f, "", "    ")
}

// commandLine returns the first output line of a command, or "".
func (c *cli) commandLine(name string, args ...string) string {
	out, err := c.run.Output("", nil, name, args...)
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(out), "\n")
	return strings.TrimSpace(line)
}

// OpenSSL `enc -aes-256-cbc -a -A -salt -pbkdf2` format: base64 of
// "Salted__" + 8-byte salt + ciphertext; key and IV are PBKDF2-HMAC-SHA256
// with 10000 iterations.
const (
	opensslMagic = "Salted__"
	opensslIter  = 10000
)

func opensslKeyIV(pass string, salt []byte) (key, iv []byte, err error) {
	dk, err := pbkdf2.Key(sha256.New, pass, salt, opensslIter, 32+aes.BlockSize)
	if err != nil {
		return nil, nil, err
	}
	return dk[:32], dk[32:], nil
}

func encryptOpenSSL(plain, pass string) (string, error) {
	salt := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, iv, err := opensslKeyIV(pass, salt)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	buf := append([]byte(plain), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, buf)
	out := append(append([]byte(opensslMagic), salt...), buf...)
	return base64.StdEncoding.EncodeToString(out), nil
}

var errBadCiphertext = errors.New("cannot decrypt saved password")

func decryptOpenSSL(data []byte, pass string) (string, error) {
	if len(data) < 16+aes.BlockSize || string(data[:8]) != opensslMagic || (len(data)-16)%aes.BlockSize != 0 {
		return "", errBadCiphertext
	}
	key, iv, err := opensslKeyIV(pass, data[8:16])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	buf := append([]byte(nil), data[16:]...)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(buf, buf)
	pad := int(buf[len(buf)-1])
	if pad < 1 || pad > aes.BlockSize || !bytes.Equal(buf[len(buf)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return "", errBadCiphertext
	}
	return string(buf[:len(buf)-pad]), nil
}

// passwordMAC authenticates the encrypted password with the key: CBC alone
// only checks padding, so a wrong or missing key would "decrypt" to garbage
// about once in 200 tries instead of failing.
func passwordMAC(enc, key string) string { return labelledMAC("termote-saved-pass", enc, key) }

// containerPasswordMAC is passwordMAC for the container's password, under a
// label of its own: the native password's value and MAC copied into the
// container's keys do not verify.
func containerPasswordMAC(enc, key string) string {
	return labelledMAC("termote-container-saved-pass", enc, key)
}

func labelledMAC(label, enc, key string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(label + "\x00" + enc))
	return hex.EncodeToString(m.Sum(nil))
}

// decryptSavedPassword reads TERMOTE_SAVED_PASS (the openssl format) after
// checking its MAC. Without a key, or with a MAC that does not match, the
// password is unreadable.
func decryptSavedPassword(enc, mac, key string) (string, error) {
	return decryptPassword(enc, mac, key, passwordMAC)
}

// decryptPassword is decryptSavedPassword with the MAC macOf.
func decryptPassword(enc, mac, key string, macOf func(enc, key string) string) (string, error) {
	if key == "" {
		return "", errBadCiphertext
	}
	if !hmac.Equal([]byte(strings.ToLower(mac)), []byte(macOf(enc, key))) {
		return "", errBadCiphertext
	}
	data, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", errBadCiphertext
	}
	return decryptOpenSSL(data, key)
}

// generatePassword returns 12 random alphanumerics.
func generatePassword() (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		// 256 % 62 bias is negligible for a 12-char password.
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}

// hostNameRe accepts DNS names and IPv4/IPv6 literals, nothing that could
// break the config line or the comma-separated env var.
var hostNameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.\-:]*[A-Za-z0-9])?$`)

func validateHostName(h string) error {
	if h == "*" {
		return errors.New("--allow-host does not accept *: the Host check cannot be switched off, add each name instead")
	}
	if !hostNameRe.MatchString(h) {
		return fmt.Errorf("invalid host name %q", h)
	}
	return nil
}

// localUserNameRe is an OS user name --allow-local-user accepts: a Unix
// name or uid, or a Windows one with its domain (DOMAIN\\user); nothing that
// could break the config line or its comma-separated list.
var localUserNameRe = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}._@\\ $-]{0,255}$`)

// validateLocalUserName checks a --allow-local-user name and that the user
// exists, so a typo is refused instead of saved.
func validateLocalUserName(u string) error {
	if !localUserNameRe.MatchString(u) || strings.TrimSpace(u) != u {
		return fmt.Errorf("invalid local user name %q", u)
	}
	if _, err := lookupLocalUserFunc(u); err != nil {
		return fmt.Errorf("no local user %q on this machine", u)
	}
	return nil
}

// userNameRe is a Basic auth username --user accepts: no ":" (it separates
// the name from the password), nothing that could break the config line or
// an environment variable.
var userNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

func validateUserName(u string) error {
	if !userNameRe.MatchString(u) {
		return fmt.Errorf("invalid --user %q: use 1 to 64 letters, digits, '.', '_', '-' or '@', starting with a letter or digit", u)
	}
	return nil
}

func splitHosts(s string) []string {
	var out []string
	for _, h := range strings.Split(s, ",") {
		if h = strings.TrimSpace(h); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// removeFile deletes path, ignoring a missing file.
func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ensureDir creates dir and its parents.
func ensureDir(dir string) error { return os.MkdirAll(filepath.Clean(dir), 0o755) }

// ensureStateDir creates the state dir only its owner can enter: the server
// log is opened by systemd or launchd, which may create it 0644, and records
// the clients' IP addresses. A dir an older version created 0755 is
// tightened too. Windows: the default ACL of %LOCALAPPDATA% applies.
func (c *cli) ensureStateDir() error {
	dir := filepath.Clean(c.stateDir())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if c.goos == "windows" {
		return nil
	}
	return os.Chmod(dir, 0o700)
}
