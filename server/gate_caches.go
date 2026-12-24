package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The caches of build tools and package managers. Termote measures them and, one
// by one after a question (cli_gate_caches.go), has each cleaned by its own
// tool; it deletes no file itself.
//
// A tool is asked where its cache is, and later cleans it, from the home
// directory and with a few variables only (cacheEnv). What a project sets in
// its shell, GOMODCACHE or DOCKER_HOST, then cannot turn the cleaning to
// another place than the one shown.

// gateCacheWait is the time one cache gets for its tool's answers and its
// measurement. A variable for tests, as cacheLooks.
var gateCacheWait = 10 * time.Second

// cacheLooks bounds what does not end with that time: a disk that gives no
// answer, or a program that waits for one and cannot be ended.
var cacheLooks = newGateLooks(gateCacheWait + 2*time.Second)

// Why the size of a cache is not known.
var (
	errCacheNotAsked = errors.New("its size was not asked for")
	errCacheUnread   = errors.New("its size could not be read")
)

// gateCache is one kind of cache.
type gateCache struct {
	name  string
	tools []string // names of its program, the first found is used
	clean []string // what the program is given to clean it
	note  string   // what the cleaning does, where the name does not say it
	// movers are the variables that put the cache elsewhere. settings are those
	// that name a file or folder of settings: a project's could have the tool
	// run a program of its own, so it is not asked with one.
	movers, settings []string
	// opaque: with a mover set its place cannot be asked for without
	// reaching a remote engine, or changing more than its place.
	opaque bool
	// whole: its command deletes the folder itself, not only what is in it.
	whole bool
	ask   func(q cacheQuery) (cacheTarget, error)
	// where finds the folders of a cache Termote only measures.
	where func(c *cli) []string
}

// cacheTarget is what a cleaning would empty.
type cacheTarget struct {
	dirs   []string // folders, links resolved
	also   []string // folders it empties a part of: they count in what was freed
	link   bool     // the tool knows the folder by a link
	engine string   // the address of a container engine, instead of folders
	vars   []string // variables that keep the tool to this target
	size   func(q cacheQuery) (cacheSize, error)
	// manual says why Termote does not clean it here; clean is then what the
	// user runs, when it is not the usual command.
	manual string
	clean  []string
}

func (t cacheTarget) same(o cacheTarget) bool {
	return slices.Equal(t.dirs, o.dirs) && slices.Equal(t.also, o.also) && t.link == o.link && t.engine == o.engine && t.manual == o.manual && slices.Equal(t.vars, o.vars)
}

// cacheSize is how much disk a cache takes. sole leaves out the files that
// another folder holds too (hard links): deleting them here frees nothing.
type cacheSize struct {
	bytes, sole uint64
	atLeast     bool // not all was seen
}

var gateCaches = []gateCache{
	{name: "go-build", tools: []string{"go"}, clean: []string{"clean", "-cache"}, movers: []string{"GOCACHE"}, settings: []string{"GOENV"},
		ask: askCacheDir("env", "GOCACHE")},
	{name: "go-mod", tools: []string{"go"}, clean: []string{"clean", "-modcache"}, movers: []string{"GOMODCACHE", "GOPATH"}, settings: []string{"GOENV"}, whole: true,
		ask: askCacheDir("env", "GOMODCACHE")},
	{name: "pnpm", tools: []string{"pnpm"}, clean: []string{"store", "prune"}, note: "removes only the packages no project uses",
		movers: append(npmStyle("store_dir", "npm_config_", "pnpm_config_"), "PNPM_HOME"), settings: npmSettings,
		ask: askCacheDir("store", "path")},
	{name: "npm", tools: []string{"npm"}, clean: []string{"cache", "clean", "--force"},
		movers: npmStyle("cache", "npm_config_"), settings: npmSettings, whole: true, ask: askNpmCache},
	{name: "yarn", tools: []string{"yarn"}, clean: []string{"cache", "clean"},
		movers: append(npmStyle("cache_folder", "yarn_", "npm_config_"), "YARN_GLOBAL_FOLDER"), settings: append(npmStyle("use_yarnrc", "yarn_", "npm_config_"), npmSettings...), whole: true, ask: askYarnCache},
	{name: "pip", tools: []string{"pip", "pip3"}, clean: []string{"cache", "purge"}, movers: []string{"PIP_CACHE_DIR", "PIP_NO_CACHE_DIR"}, settings: []string{"PIP_CONFIG_FILE"},
		ask: askCacheDir("cache", "dir")},
	{name: "uv", tools: []string{"uv"}, clean: []string{"cache", "prune"}, note: "removes only what uv no longer uses",
		movers: []string{"UV_CACHE_DIR"}, settings: []string{"UV_CONFIG_FILE"}, ask: askCacheDir("cache", "dir")},
	{name: "homebrew", tools: []string{"brew"}, clean: []string{"cleanup"}, note: "also uninstalls old versions of formulae and deletes old logs; keeps recent downloads",
		movers: []string{"HOMEBREW_CACHE", "HOMEBREW_LOGS", "HOMEBREW_CLEANUP_MAX_AGE_DAYS"}, opaque: true, ask: askBrewCache},
	{name: "docker", tools: []string{"docker"}, clean: []string{"builder", "prune", "--force"}, note: "removes the build cache no image needs",
		movers: []string{"DOCKER_HOST", "DOCKER_CONTEXT"}, settings: []string{"DOCKER_CONFIG"}, ask: askDocker},
	{name: "podman", tools: []string{"podman"}, clean: []string{"builder", "prune", "--force"}, note: "removes every dangling image, which Podman keeps its build cache in",
		movers: []string{"CONTAINER_HOST", "CONTAINER_CONNECTION", "CONTAINERS_CONF", "CONTAINERS_CONF_OVERRIDE", "CONTAINERS_STORAGE_CONF"}, opaque: true, ask: askPodman},
	{name: "cargo", where: func(c *cli) []string {
		home := cacheHome(c, "CARGO_HOME", ".cargo")
		return []string{filepath.Join(home, "registry"), filepath.Join(home, "git")}
	}},
	{name: "gradle", where: func(c *cli) []string {
		return []string{filepath.Join(cacheHome(c, "GRADLE_USER_HOME", ".gradle"), "caches")}
	}},
	{name: "playwright", where: func(c *cli) []string {
		if v := c.getenv("PLAYWRIGHT_BROWSERS_PATH"); filepath.IsAbs(v) {
			return []string{v}
		}
		base := c.getenv("XDG_CACHE_HOME")
		switch {
		case c.goos == "darwin":
			base = filepath.Join(c.home, "Library", "Caches")
		case c.goos == "windows":
			base = c.getenv("LOCALAPPDATA")
		case !filepath.IsAbs(base):
			base = filepath.Join(c.home, ".cache")
		}
		return []string{filepath.Join(base, "ms-playwright")}
	}},
}

var npmSettings = npmStyle("userconfig", "npm_config_", "globalconfig", "npm_config_", "prefix", "npm_config_")

// npmStyle lists the variables npm and its like read a setting from, in both
// spellings: pairs of a setting and the prefixes that follow it.
func npmStyle(words ...string) []string {
	var out []string
	key := ""
	for _, w := range words {
		if !strings.HasSuffix(w, "_") {
			key = w
			continue
		}
		out = append(out, w+key, strings.ToUpper(w+key))
	}
	return out
}

// cacheSlotLabel names a cleaning to the commands that wait for it.
const cacheSlotLabel = "cache cleanup"

func gateCacheNamed(name string) (gateCache, bool) {
	for _, g := range gateCaches {
		if g.name == name {
			return g, true
		}
	}
	return gateCache{}, false
}

// cacheHome is a tool's own folder: where its variable says, else name in the
// home directory.
func cacheHome(c *cli, variable, name string) string {
	if v := c.getenv(variable); filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(c.home, name)
}

// cacheVars are the variables a tool gets, besides HOME and PATH.
var cacheVars = []string{
	"USER", "LOGNAME", "TMPDIR", "TERM",
	"LANG", "LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES",
	"SystemRoot", "SystemDrive", "windir", "ComSpec", "PATHEXT", "TEMP", "TMP", "USERNAME", "HOMEDRIVE", "HOMEPATH",
	"HOMEBREW_NO_CLEANUP_FORMULAE", // what the user keeps
	"ProgramData", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE", "OS",
}

// cacheDirVars are the variables that move the folders every tool keeps its
// caches and settings in, with where these are without them. A project's shell
// can set them too, so they count as settings of each cache.
func (c *cli) cacheDirVars() [][2]string {
	if c.goos == "windows" {
		return [][2]string{{"LOCALAPPDATA", filepath.Join(c.home, "AppData", "Local")}, {"APPDATA", filepath.Join(c.home, "AppData", "Roaming")}}
	}
	return [][2]string{{"XDG_CACHE_HOME", filepath.Join(c.home, ".cache")}, {"XDG_CONFIG_HOME", filepath.Join(c.home, ".config")}, {"XDG_DATA_HOME", filepath.Join(c.home, ".local", "share")}}
}

// cacheMovers lists the variables of this shell that may put g elsewhere. ask
// is false when its tool is not to be asked with them.
func (c *cli) cacheMovers(g gateCache) (set []string, ask bool) {
	add := func(k string) {
		// Windows has one variable for both spellings.
		if !slices.ContainsFunc(set, func(s string) bool { return c.goos == "windows" && strings.EqualFold(s, k) }) {
			set = append(set, k)
		}
	}
	for _, k := range g.movers {
		if c.getenv(k) != "" {
			add(k)
		}
	}
	folders := len(set)
	for _, k := range g.settings {
		if c.getenv(k) != "" {
			add(k)
		}
	}
	for _, v := range c.cacheDirVars() {
		if dir := c.getenv(v[0]); filepath.IsAbs(dir) && filepath.Clean(dir) != v[1] {
			add(v[0])
		}
	}
	return set, len(set) == folders && (folders == 0 || !g.opaque)
}

// cacheEnv is the environment of a cache's tool, with the variables named in
// more taken from this shell too. The last ones keep a tool from fetching a
// newer version of itself or reporting its use, and Homebrew from uninstalling
// what no other package needs.
func (c *cli) cacheEnv(more []string) []string {
	home := "HOME"
	if c.goos == "windows" {
		home = "USERPROFILE"
	}
	env := []string{home + "=" + c.home, "PATH=" + c.cachePath()}
	if c.goos == "windows" { // its programs do not work these out themselves
		for _, v := range c.cacheDirVars() {
			env = append(env, v[0]+"="+v[1])
		}
	}
	// The last value of a variable counts.
	for _, k := range append(slices.Clone(cacheVars), more...) {
		if v := c.getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	// Set to the usual folder one still counts on macOS, where many a tool
	// uses another without it.
	for _, v := range c.cacheDirVars() {
		if dir := c.getenv(v[0]); dir != "" && filepath.Clean(dir) == v[1] {
			env = append(env, v[0]+"="+v[1])
		}
	}
	if v := c.getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(v) { // where a container engine listens
		env = append(env, "XDG_RUNTIME_DIR="+v)
	}
	return append(env, "GOTOOLCHAIN=local", "COREPACK_ENABLE_NETWORK=0", "HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ANALYTICS=1", "HOMEBREW_NO_AUTOREMOVE=1", "npm_config_update_notifier=false")
}

// cachePath is PATH without the folders of projects: a tool started from it
// starts others by name (npm runs node).
func (c *cli) cachePath() string {
	var keep []string
	for _, dir := range filepath.SplitList(c.getenv("PATH")) {
		real, err := filepath.EvalSymlinks(dir)
		if err == nil && filepath.IsAbs(dir) && c.projectProgram(filepath.Join(dir, "x")) == "" && c.projectProgram(filepath.Join(real, "x")) == "" {
			keep = append(keep, dir)
		}
	}
	return strings.Join(keep, string(os.PathListSeparator))
}

// errNoCacheTool means the program is not installed.
var errNoCacheTool = errors.New("not installed")

// cacheTool finds the first of names in PATH, by its absolute path. Where the
// shell would run a project's own program, it is refused, not passed over: the
// user would not expect another one to be used. The stamp tells whether the
// program, or one it runs, was replaced since.
func (c *cli) cacheTool(ctx context.Context, names []string) (path, stamp string, err error) {
	for _, name := range names {
		for _, dir := range filepath.SplitList(c.getenv("PATH")) {
			if !filepath.IsAbs(dir) {
				continue
			}
			path, err := exec.LookPath(filepath.Join(dir, name))
			real := ""
			if err == nil {
				real, err = filepath.EvalSymlinks(path)
			}
			if err != nil {
				continue
			}
			if why := cmp.Or(c.projectProgram(path), c.projectProgram(real)); why != "" {
				return path, "", errors.New("its program is " + why)
			}
			if plainText(path) != path {
				return path, "", errors.New("the path of its program holds hidden characters")
			}
			stamp, err := c.programRuns(ctx, path)
			return path, stamp, err
		}
	}
	return "", "", errNoCacheTool
}

// windowsDrive matches a file of Windows as WSL sees it.
var windowsDrive = regexp.MustCompile(`^/mnt/[a-z]/`)

// projectProgram says which project the program at path belongs to, "" for an
// installed one. Package managers that are git clones themselves are not
// projects, nor is a home directory kept in git.
func (c *cli) projectProgram(path string) string {
	if windowsDrive.MatchString(path) && onWSL(c.goos) {
		return "one of Windows, on " + path[:6]
	}
	if strings.Contains(filepath.ToSlash(path), "/node_modules/.bin/") {
		return "in a project's node_modules"
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if fileExists(filepath.Join(dir, "pyvenv.cfg")) {
			return "in the virtual environment " + dir
		}
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && !c.managerClone(dir) {
			return "in the repository " + dir
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

func (c *cli) managerClone(dir string) bool {
	known := []string{"/opt/homebrew", "/usr/local", "/usr/local/Homebrew", "/home/linuxbrew/.linuxbrew", "/home/linuxbrew/.linuxbrew/Homebrew", c.home}
	for _, d := range []string{".linuxbrew", ".linuxbrew/Homebrew", ".nvm", ".config/nvm", ".pyenv", ".asdf", ".nodenv", ".goenv"} {
		known = append(known, filepath.Join(c.home, d))
	}
	at := foldGatePath(dir)
	return slices.ContainsFunc(known, func(k string) bool { return foldGatePath(k) == at })
}

// cacheQuery asks one tool.
type cacheQuery struct {
	c    *cli
	ctx  context.Context
	exe  string
	vars []string
}

// maxCacheAnswer is the longest answer read.
const maxCacheAnswer = 1 << 20

// run gives the tool's stdout.
func (q cacheQuery) run(args ...string) (string, error) {
	cmd := cacheCommand(q.ctx, q.exe, args, q.c.home)
	var out bytes.Buffer
	cmd.Env, cmd.Stdout = q.vars, &cappedWriter{w: &out, n: maxCacheAnswer}
	cmd.WaitDelay = time.Second // for a child that keeps the pipe
	if err := cmd.Run(); err != nil {
		if q.ctx.Err() != nil {
			return "", fmt.Errorf("its program gave %w", errGateSlow)
		}
		return "", errors.New("its program did not answer")
	}
	return strings.TrimSpace(out.String()), nil
}

// line is the last line of the answer: a tool may say something before it.
func (q cacheQuery) line(args ...string) (string, error) {
	out, err := q.run(args...)
	return strings.TrimSpace(out[strings.LastIndexByte(out, '\n')+1:]), err
}

// folder is the folder the tool names in answer to args.
func (q cacheQuery) folder(args ...string) (string, error) {
	dir, err := q.line(args...)
	if err != nil {
		return "", err
	}
	return cacheFolder(dir)
}

func cacheFolder(dir string) (string, error) {
	if !filepath.IsAbs(dir) || plainText(dir) != dir {
		return "", errors.New("its program names no folder")
	}
	dir = filepath.Clean(dir)
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if plainText(dir) != dir {
		return "", errors.New("its folder's path holds hidden characters")
	}
	return dir, nil
}

func askCacheDir(args ...string) func(cacheQuery) (cacheTarget, error) {
	return func(q cacheQuery) (cacheTarget, error) {
		dir, err := q.line(args...)
		return folderTarget(dir, err)
	}
}

// folderTarget is the folder a tool named as dir, unless err.
func folderTarget(dir string, err error) (cacheTarget, error) {
	if err != nil {
		return cacheTarget{}, err
	}
	real, err := cacheFolder(dir)
	if err != nil {
		return cacheTarget{}, err
	}
	fi, err := os.Lstat(filepath.Clean(dir))
	return cacheTarget{dirs: []string{real}, link: err == nil && fi.Mode()&fs.ModeSymlink != 0}, nil
}

// askNpmCache: npm empties only _cacache of its cache.
func askNpmCache(q cacheQuery) (cacheTarget, error) {
	dir, err := q.folder("config", "get", "cache")
	return folderTarget(filepath.Join(dir, "_cacache"), err)
}

// yarnCacheDir is the last part of the folder Yarn 1 names: its cache's
// version.
var yarnCacheDir = regexp.MustCompile(`^v\d+$`)

// askYarnCache: Yarn 1 names the folder of its version, and deletes the one
// above it, which the user may have set to a folder of other things. Since
// Yarn 2 the command works on the project it is run in, and the shared folder
// needs another option.
func askYarnCache(q cacheQuery) (cacheTarget, error) {
	version, err := q.line("--version")
	if err != nil {
		return cacheTarget{}, err
	}
	if strings.HasPrefix(version, "1.") {
		dir, err := q.line("cache", "dir")
		if err == nil && !yarnCacheDir.MatchString(filepath.Base(dir)) {
			err = errors.New("its program names no folder of a known form")
		}
		return folderTarget(filepath.Dir(dir), err)
	}
	dir, err := q.folder("config", "get", "globalFolder")
	return cacheTarget{dirs: []string{dir}, manual: "since Yarn 2 the cache is cleaned from a project", clean: []string{"cache", "clean", "--mirror"}}, err
}

func askBrewCache(q cacheQuery) (cacheTarget, error) {
	dir, err := q.folder("--cache")
	if err != nil {
		return cacheTarget{}, err
	}
	t := cacheTarget{dirs: []string{dir}}
	for _, of := range []string{"--cellar", "--caskroom"} {
		d, err := q.folder(of)
		if err != nil {
			return cacheTarget{}, err
		}
		t.also = append(t.also, d)
	}
	return t, nil
}

// localEngine reports whether a container engine at host is on this machine.
func localEngine(host string) bool {
	return strings.HasPrefix(host, "unix:///") || strings.HasPrefix(host, "npipe:////./pipe/")
}

// engineText is an engine's address without a user name or password.
func engineText(host string) string {
	u, err := url.Parse(host)
	if err != nil || u.Scheme == "" {
		return "an address that cannot be read"
	}
	return plainText(u.Scheme + "://" + u.Host + u.Path)
}

const remoteEngine = "the engine is on another machine: clean it there"

// askDocker reads the address of the chosen context, which asks no engine.
func askDocker(q cacheQuery) (cacheTarget, error) {
	host, err := q.line("context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	if err == nil && plainText(host) != host {
		err = errors.New("its engine's address holds hidden characters")
	}
	if err != nil {
		return cacheTarget{}, err
	}
	t := cacheTarget{engine: engineText(host)}
	if !localEngine(host) {
		t.manual = remoteEngine
		return t, nil
	}
	// Named outright, and with it the engine's own builder: a context or a
	// builder chosen in the meantime is not the one that was asked about.
	t.vars = []string{"DOCKER_HOST=" + host, "BUILDX_BUILDER=default"}
	t.size = dockerCacheSize
	return t, nil
}

// engineSilent is why an engine gave no size.
func engineSilent(err error) error {
	if errors.Is(err, errGateSlow) {
		return fmt.Errorf("the engine gave %w", errGateSlow)
	}
	return errors.New("the engine does not answer")
}

func dockerCacheSize(q cacheQuery) (cacheSize, error) {
	out, err := q.run("system", "df", "--format", "{{json .}}")
	if err != nil {
		return cacheSize{}, engineSilent(err)
	}
	for _, line := range strings.Split(out, "\n") {
		var row struct{ Type, Size string }
		if json.Unmarshal([]byte(line), &row) == nil && row.Type == "Build Cache" {
			n, err := parseDockerSize(row.Size)
			return cacheSize{bytes: n, sole: n}, err
		}
	}
	return cacheSize{}, errors.New("the engine does not say how large it is")
}

// parseDockerSize reads "1.2GB", in powers of 1000.
func parseDockerSize(s string) (uint64, error) {
	num, unit := strings.TrimRight(s, "kKMGTPB"), 1.0
	switch strings.ToUpper(s[len(num):]) {
	case "B":
	case "KB":
		unit = 1e3
	case "MB":
		unit = 1e6
	case "GB":
		unit = 1e9
	case "TB":
		unit = 1e12
	case "PB":
		unit = 1e15
	default:
		num = ""
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || !(v >= 0 && v*unit < 1<<60) {
		return 0, errors.New("the engine's size cannot be read")
	}
	return uint64(v * unit), nil
}

// askPodman: Podman runs without an engine on Linux; elsewhere its default
// connection leads to a virtual machine of its own, or to another computer.
func askPodman(q cacheQuery) (cacheTarget, error) {
	if q.c.goos == "linux" {
		remote, err := q.line("info", "--format", "{{.Host.ServiceIsRemote}}")
		if err != nil {
			return cacheTarget{}, err
		}
		if remote != "false" {
			return cacheTarget{engine: "Podman's remote service", manual: remoteEngine}, nil
		}
		root, err := q.line("info", "--format", "{{.Store.GraphRoot}}")
		return cacheTarget{engine: plainText(root), size: podmanCacheSize}, err
	}
	out, err := q.run("system", "connection", "list", "--format", "json")
	if err != nil {
		return cacheTarget{}, err
	}
	var list []struct {
		Name, URI          string
		Default, IsMachine bool
	}
	if json.Unmarshal([]byte(out), &list) != nil {
		return cacheTarget{}, errors.New("its connections cannot be read")
	}
	for _, x := range list {
		if !x.Default {
			continue
		}
		t := cacheTarget{engine: engineText(x.URI), manual: remoteEngine}
		u, err := url.Parse(x.URI)
		if localEngine(x.URI) || err == nil && x.IsMachine && slices.Contains([]string{"127.0.0.1", "::1", "localhost"}, u.Hostname()) {
			t.manual, t.size = "", podmanCacheSize
			// By its name: the address alone lacks the key to a machine.
			t.vars = []string{"CONTAINER_CONNECTION=" + x.Name}
		}
		return t, nil
	}
	return cacheTarget{}, errors.New("it has no default connection")
}

func podmanCacheSize(q cacheQuery) (cacheSize, error) {
	out, err := q.run("images", "--filter", "dangling=true", "--format", "json")
	if err != nil {
		return cacheSize{}, engineSilent(err)
	}
	var list []struct{ Size uint64 }
	if json.Unmarshal([]byte(out), &list) != nil {
		return cacheSize{}, errors.New("the engine's size cannot be read")
	}
	var s cacheSize
	for _, x := range list {
		s.bytes += x.Size
	}
	s.sole = s.bytes
	return s, nil
}

// foundCache is one cache of this machine as it is now.
type foundCache struct {
	gateCache
	exe     string
	stamp   string // the program's file, to notice another one
	target  cacheTarget
	size    cacheSize
	unsized error  // why size is not known
	why     string // not cleanable here, or its size is not known
	can     bool
}

// command is what cleans it, as the user would type it; "" for a cache that is
// only measured.
func (f foundCache) command() string {
	args := f.clean
	if f.target.clean != nil {
		args = f.target.clean
	}
	if len(args) == 0 {
		return ""
	}
	name := f.tools[0]
	if f.exe != "" {
		name = baseName(f.exe)
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name + " " + strings.Join(args, " ")
}

func (f foundCache) place() string {
	if f.target.engine != "" {
		return f.target.engine
	}
	return strings.Join(f.target.dirs, ", ")
}

func (c *cli) cacheQuery(ctx context.Context, exe string, t cacheTarget) cacheQuery {
	return cacheQuery{c: c, ctx: ctx, exe: exe, vars: append(c.cacheEnv(nil), t.vars...)}
}

// locateCache finds the program and the place of g, without its size; false when it
// is not on this machine.
func (c *cli) locateCache(ctx context.Context, g gateCache) (foundCache, bool) {
	f := foundCache{gateCache: g}
	if g.where != nil {
		for _, dir := range g.where(c) {
			if dir, err := cacheFolder(dir); err == nil && !noFolder(dir) {
				f.target.dirs = append(f.target.dirs, dir)
			}
		}
		f.why = "Termote only measures it"
		return f, len(f.target.dirs) > 0
	}
	exe, stamp, err := c.cacheTool(ctx, g.tools)
	f.exe, f.stamp = exe, stamp
	if err != nil {
		f.why = err.Error()
		return f, err != errNoCacheTool
	}
	set, ask := c.cacheMovers(g)
	moved := strings.Join(set, ", ") + " in this shell can change what its command cleans: run it yourself"
	if !ask {
		f.why = moved
		return f, true
	}
	q := c.cacheQuery(ctx, exe, cacheTarget{})
	f.target, err = g.ask(q)
	if len(set) > 0 {
		q.vars = c.cacheEnv(set)
		if there, err2 := g.ask(q); err != nil || err2 != nil || !there.same(f.target) {
			// Shown is what the user's own command would clean. Nothing asks
			// an engine that only this shell names.
			there.size = nil
			f.target, f.why = there, cmp.Or(there.manual, moved)
			if err2 != nil {
				f.target, f.why, f.unsized = cacheTarget{}, moved, err2
			}
			return f, true
		}
	}
	if err != nil {
		f.target, f.why, f.unsized = cacheTarget{}, err.Error(), err
		return f, true
	}
	f.why = f.target.manual
	for _, dir := range f.target.dirs {
		if c.holdsMore(dir) {
			f.why = "it is set to a folder that holds your home directory or this project"
			return f, true
		}
	}
	if f.why == "" && f.target.link && g.whole {
		f.why = "its folder is a link, and its command would delete the link only"
	}
	if f.target.engine == "" && f.why == "" && !slices.ContainsFunc(f.target.dirs, func(d string) bool { return !noFolder(d) }) {
		return f, false // the tool has not made it yet
	}
	f.can = f.why == ""
	return f, true
}

// noFolder reports whether there is no folder at dir; one that cannot be
// looked at may be there.
func noFolder(dir string) bool {
	fi, err := os.Stat(dir)
	return errors.Is(err, fs.ErrNotExist) || err == nil && !fi.IsDir()
}

// lookForCache is locateCache for a caller that cannot wait for a dead disk.
func (c *cli) lookForCache(ctx context.Context, g gateCache) (foundCache, bool, error) {
	type place struct {
		f  foundCache
		ok bool
	}
	ctx, cancel := context.WithTimeout(ctx, gateCacheWait)
	defer cancel()
	p, err := gateTry(context.WithoutCancel(ctx), cacheLooks, "cache "+g.name, func() (place, error) {
		f, ok := c.locateCache(ctx, g)
		return place{f, ok}, nil
	})
	return p.f, p.ok, err
}

// holdsMore reports whether dir, a cache with its links resolved, is or holds
// the home directory or the project this command runs in.
func (c *cli) holdsMore(dir string) bool {
	here, _ := os.Getwd()
	return slices.ContainsFunc([]string{c.home, gateWorktree(here)}, func(kept string) bool {
		real, err := filepath.EvalSymlinks(kept)
		return underDir(dir, kept) || err == nil && underDir(dir, real)
	})
}

// fileStamp tells whether a program was replaced.
func fileStamp(path string) string {
	real, _ := filepath.EvalSymlinks(path)
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprint(real, fi.Size(), fi.ModTime().UnixNano())
}

// findCache locates and measures g; false when there is nothing of it.
func (c *cli) findCache(ctx context.Context, g gateCache) (foundCache, bool) {
	end := time.Now().Add(gateCacheWait) // for both looks
	f, ok, err := c.lookForCache(ctx, g)
	if err != nil {
		return foundCache{gateCache: g, unsized: err, why: "looking for it gave no answer in time"}, true
	}
	if !ok {
		return f, false
	}
	if f.unsized != nil {
		return f, true // its tool did not even say where it is
	}
	ctx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	f.size, f.unsized = c.cacheSizeOf(ctx, f)
	if f.unsized != nil && f.can && f.target.engine != "" {
		// An engine that does not answer cannot clean either.
		f.can, f.why = false, f.unsized.Error()
	}
	return f, true
}

func (c *cli) cacheSizeOf(ctx context.Context, f foundCache) (cacheSize, error) {
	if f.target.size != nil {
		return gateTry(context.WithoutCancel(ctx), cacheLooks, "size of "+f.name, func() (cacheSize, error) {
			return f.target.size(c.cacheQuery(ctx, f.exe, f.target))
		})
	}
	if f.target.engine != "" || len(f.target.dirs) == 0 {
		return cacheSize{}, errCacheNotAsked
	}
	return measureFolders(ctx, f.target.dirs)
}

// gateCachesAtOnce is how many caches are measured at a time.
const gateCachesAtOnce = 4

// findCaches measures the caches of list, the largest first.
func (c *cli) findCaches(ctx context.Context, list []gateCache) []foundCache {
	all := make([]*foundCache, len(list))
	room := make(chan struct{}, gateCachesAtOnce)
	var wg sync.WaitGroup
	for i, g := range list {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			if f, ok := c.findCache(ctx, g); ok {
				all[i] = &f
			}
		})
	}
	wg.Wait()
	out := []foundCache{}
	for _, f := range all {
		if f != nil {
			out = append(out, *f)
		}
	}
	slices.SortStableFunc(out, func(a, b foundCache) int { return cmp.Compare(b.size.bytes, a.size.bytes) })
	return out
}

// cacheDiskUse is a variable for tests.
var cacheDiskUse = diskUseOf

// measureFolders adds up what the folders take on the disk, until ctx ends. It
// follows no link and stays on the filesystem each folder is on. One that does
// not exist takes nothing; when nothing could be read the size is an error.
func measureFolders(ctx context.Context, dirs []string) (cacheSize, error) {
	var mu sync.Mutex
	var sum cacheSize
	use := cacheDiskUse
	missed := func(err error) {
		if !errors.Is(err, fs.ErrNotExist) { // not one just deleted
			mu.Lock()
			sum.atLeast = true
			mu.Unlock()
		}
	}
	_, err := gateTry(ctx, cacheLooks, "size of "+strings.Join(dirs, ", "), func() (struct{}, error) {
		links := map[cacheFileID]uint64{}
		for _, dir := range dirs {
			top, err := os.Lstat(dir)
			if err != nil {
				missed(err)
				continue
			}
			disk := use(top).id.dev
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				var fi fs.FileInfo
				if err == nil {
					fi, err = d.Info()
				}
				if err != nil {
					missed(err)
					return nil
				}
				u := use(fi)
				if u.id.dev != disk {
					if d.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				first, last := true, true
				if u.links > 1 && !d.IsDir() {
					links[u.id]++
					first, last = links[u.id] == 1, links[u.id] == u.links
				}
				mu.Lock()
				defer mu.Unlock()
				if first {
					sum.bytes += u.bytes
				}
				if last {
					sum.sole += u.bytes
				}
				return nil
			})
		}
		return struct{}{}, ctx.Err()
	})
	mu.Lock()
	defer mu.Unlock()
	out := sum
	out.atLeast = out.atLeast || err != nil
	switch {
	case !out.atLeast || out.bytes > 0:
		return out, nil
	case err != nil:
		return out, errGateSlow
	}
	return out, errCacheUnread
}

// cacheFileID tells files apart; diskUse is what one takes.
type cacheFileID struct{ dev, ino uint64 }

type diskUse struct {
	id    cacheFileID
	bytes uint64
	links uint64
}
