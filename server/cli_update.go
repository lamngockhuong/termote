package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// versionRe accepts X.Y.Z with an optional pre-release (1.0.0-rc.1).
var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// updateStable is how long the new version must keep answering after its
// first healthy reply before update keeps it.
var updateStable = 1500 * time.Millisecond

// cmdUpdate installs a release beside the running one, points current at
// it and restarts the service; when the new version does not come up healthy
// it points current back and restarts the old one. It runs from a pane of
// the server it replaces: the service stops only the server process.
func (c *cli) cmdUpdate(args []string) error {
	var pin string
	var force, check, asJSON bool
	fs := c.newFlagSet("update")
	fs.StringVar(&pin, "version", "", "")
	fs.BoolVar(&force, "force", false, "")
	fs.BoolVar(&check, "check", false, "")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	const usage = "usage: termote update [--version X.Y.Z] [--force] | termote update --check [--json]"
	if len(pos) > 0 || asJSON && !check || check && (pin != "" || force) {
		return usageError(usage)
	}
	if check {
		// Changes nothing and runs on every install kind, which it reports.
		c.printUpdateCheck(c.checkUpdate(), asJSON)
		return nil
	}
	pin = strings.TrimPrefix(pin, "v")
	if pin != "" && !versionRe.MatchString(pin) {
		return usageError("invalid version format: %s (expected: X.Y.Z)", pin)
	}
	if c.isCheckout() {
		return errors.New("cannot update a git checkout; pull and rebuild instead (git pull && make build)")
	}
	if c.isHomebrew() {
		return errors.New("Termote was installed with Homebrew; update it with: brew upgrade termote && termote restart")
	}
	if !c.isInstalledRelease() {
		return fmt.Errorf("update works on an install made by install.sh (%s); this binary runs from %s", c.versionsDir(), c.exe)
	}
	if exe, ok := c.foreignServiceExe(); ok {
		return fmt.Errorf("the service runs %s, not this install (%s); register this install first with: %s start", exe, c.currentExe(), c.currentExe())
	}
	unlock, err := c.lockUpdate()
	if err != nil {
		return err
	}
	defer unlock()

	target := pin
	if target == "" {
		c.infof("Checking for updates...")
		if target, err = c.latestRelease(); err != nil {
			return err
		}
	}
	current := c.currentVersion()
	if current == "" {
		current = c.version
	}
	before := c.previousVersion()
	if target == current && !force {
		c.infof("Already on v%s. Use --force to reinstall.", current)
		return nil
	}
	if pin == "" {
		if _, err := unpinnedRefusal(current, target); err != nil {
			return err
		}
	}
	if compareVersions(target, current) < 0 {
		c.warnf("Downgrading from v%s to v%s", current, target)
	}
	saved, _ := c.loadConfig()
	port := c.savedPort(saved)
	if err := noWebDowngrade(saved, port, target); err != nil {
		return err
	}
	if err := c.lanGuardDowngrade(saved, target); err != nil {
		return err
	}
	if err := hashDowngrade(saved, target); err != nil {
		if !force {
			return err
		}
		c.warnf("v%s cannot read the saved password: once it runs, set a new one with: termote start --fresh", target)
	}
	c.infof("Updating v%s -> v%s", current, target)

	// Download and verify before anything changes: a typo in --version or a
	// bad download must not touch the running server.
	if err := ensureDir(c.dataDir()); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(c.dataDir(), ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	archive, err := c.downloadVerified(target, tmp)
	if err != nil {
		return err
	}
	// --force on the running version lays it down again (a damaged copy is
	// replaced). Unix renames over the running binary; Windows refuses while
	// it runs and says so.
	if err := c.installVersion(archive, target); err != nil {
		if target == current {
			return fmt.Errorf("cannot reinstall the running v%s (%w); stop it first: termote stop", target, err)
		}
		return err
	}
	releaseLAN, err := c.holdLANGuard(target)
	if err != nil {
		return err
	}
	defer releaseLAN()
	if err := c.switchCurrent(target); err != nil {
		return err
	}

	sup := c.installedSupervisor()
	if sup == nil {
		c.pruneVersions()
		c.infof("Updated to v%s. Start it with: termote start", target)
		c.refreshSkillsAfterUpdate(target)
		c.warnSharedPassword(saved)
		c.oldContainerHint()
		return nil
	}
	socketOnly := saved.webOff()
	if err := c.restartAndCheck(sup, port, socketOnly, target); err == nil {
		c.pruneVersions()
		c.infof("Updated to v%s (%s); config unchanged", target, sup.Name())
		c.refreshSkillsAfterUpdate(target)
		c.warnSharedPassword(saved)
		c.oldContainerHint()
		return nil
	} else {
		c.errorf("v%s did not come up: %v", target, err)
	}

	// Roll back to the version that ran before (when a forced reinstall of
	// it failed, to the one before that), and restore previous as it was.
	back := current
	if back == target {
		back = before
	}
	if back == "" || back == target || !fileExists(c.versionBinary(back)) {
		return fmt.Errorf("no previous version to roll back to; last log lines:\n%s", tailFile(c.serverLog(), 15))
	}
	// A rollback is a downgrade too: one below firstNoWebVersion would open
	// the port the saved web off keeps closed, one below
	// firstLANGuardVersion serve the networks the saved blocking refuses.
	err = noWebDowngrade(saved, port, back)
	releaseLAN()
	releaseBack := func() {}
	if err == nil {
		releaseBack, err = c.holdLANGuard(back)
	}
	if err == nil {
		defer releaseBack()
	}
	if err == nil {
		// Read again: the new version may have hashed the passwords.
		now, _ := c.loadConfig()
		err = hashDowngrade(now, back)
	}
	if err != nil {
		return fmt.Errorf("update to v%s failed and it was not rolled back: %w. Both versions are kept in %s.\n"+
			"Last log lines:\n%s\nRecover by hand: reinstall v%s with:\n"+
			"  curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=%s sh",
			target, err, c.versionsDir(), tailFile(c.serverLog(), 15), target, target)
	}
	c.warnf("Rolling back to v%s...", back)
	if err := c.setPointer("current", back); err != nil {
		return fmt.Errorf("roll back to v%s: %w", back, err)
	}
	if before != "" && before != back {
		c.setPointer("previous", before)
	} else {
		os.Remove(c.pointerPath("previous"))
	}
	current = back
	if err := c.restartAndCheck(sup, port, socketOnly, current); err != nil {
		return fmt.Errorf("the rollback to v%s did not come up either (%v). Both versions are kept in %s.\n"+
			"Last log lines:\n%s\nRecover by hand: termote start, or reinstall one version with:\n"+
			"  curl -fsSL https://termote.ohnice.app/install.sh | TERMOTE_VERSION=%s sh",
			current, err, c.versionsDir(), tailFile(c.serverLog(), 15), current)
	}
	return fmt.Errorf("update to v%s failed; rolled back to v%s, which is running (the log is in %s)", target, current, c.serverLog())
}

// restartAndCheck restarts the server and waits until version answers
// healthy, then keeps answering: two more checks, updateStable apart, so a
// server that crashes right after its first reply is not kept. socketOnly:
// the server runs with web off, so stopping it waits for its socket.
func (c *cli) restartAndCheck(sup supervisor, port int, socketOnly bool, version string) error {
	if err := sup.Stop(); err != nil {
		return err
	}
	if err := c.waitStopped(port, socketOnly, serverStopWait); err != nil {
		return err
	}
	if err := sup.Start(); err != nil {
		return err
	}
	if err := c.waitForServer(port, version, serverStartWait, c.detachedExited); err != nil {
		return err
	}
	for range 2 {
		time.Sleep(updateStable)
		if err := c.waitForServer(port, version, time.Second, c.detachedExited); err != nil {
			return fmt.Errorf("stopped answering after it started: %w", err)
		}
	}
	return nil
}

// releaseAsset is the archive name for version on this platform. Windows on
// ARM runs the amd64 build.
func (c *cli) releaseAsset(version string) string {
	arch := c.goarch
	if c.goos == "windows" {
		arch = "amd64"
	}
	name := "termote-" + version + "-" + c.goos + "-" + arch
	if c.goos == "windows" {
		return name + ".zip"
	}
	return name + ".tar.gz"
}

// downloadVerified saves the release archive into tmp and checks it against
// the release's signed checksums.txt, or, for a release older than
// firstSignedVersion, its .sha256 file. A missing or wrong checksum or
// signature always fails.
func (c *cli) downloadVerified(version, tmp string) (string, error) {
	name := c.releaseAsset(version)
	base := c.downloadBase + "/" + updateRepo + "/releases/download/v" + version + "/"
	c.infof("Downloading %s...", name)
	file := filepath.Join(tmp, name)
	sum, err := c.download(base+name, file)
	var he *httpError
	switch {
	case errors.As(err, &he) && he.code == http.StatusNotFound:
		return "", fmt.Errorf("release v%s has no %s: the version does not exist, or it was released a few minutes ago and is still publishing (retry then)", version, name)
	case err != nil:
		return "", fmt.Errorf("download %s: %w", name, err)
	}
	if releaseSigned(version) {
		listing, err := c.signedChecksums(base)
		if err != nil {
			return "", fmt.Errorf("%v; refusing to install v%s", err, version)
		}
		expected := checksumOf(listing, name)
		switch {
		case expected == "":
			return "", fmt.Errorf("the signed %s does not list %s; refusing to install an unverified binary", checksumsName, name)
		case !strings.EqualFold(expected, sum):
			return "", fmt.Errorf("checksum mismatch for %s (expected %s, got %s); nothing was installed", name, expected, sum)
		}
		c.infof("Signature and checksum verified")
		return file, nil
	}
	expected, err := c.expectedChecksum(base+name+".sha256", name)
	switch {
	case err != nil:
		return "", fmt.Errorf("cannot download %s.sha256 (%v); refusing to install an unverified binary", name, err)
	case expected == "":
		return "", fmt.Errorf("%s.sha256 does not list %s; refusing to install an unverified binary", name, name)
	case !strings.EqualFold(expected, sum):
		return "", fmt.Errorf("checksum mismatch for %s (expected %s, got %s); nothing was installed", name, expected, sum)
	}
	c.warnf("v%s predates signed releases: checked against its sha256 only", version)
	return file, nil
}

// httpError is a non-200 answer.
type httpError struct {
	url  string
	code int
}

func (e *httpError) Error() string { return fmt.Sprintf("GET %s: HTTP %d", e.url, e.code) }

func (c *cli) get(url string, header http.Header) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", "termote/"+c.version)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, &httpError{url: url, code: resp.StatusCode}
	}
	return resp, nil
}

// maxDownloadBytes caps a downloaded release archive, and maxExtractBytes
// what all of its files add up to once unpacked (a release is about 10 MB):
// a forged archive must not fill the disk. Variables for tests.
var (
	maxDownloadBytes int64 = 256 << 20
	maxExtractBytes  int64 = 512 << 20
)

// errTooLarge is an archive, or its contents, over the caps above.
var errTooLarge = errors.New("release archive too large")

// download saves url to dst and returns its sha256; its progress shows as
// watchDownload tells.
func (c *cli) download(url, dst string) (string, error) {
	resp, err := c.get(url, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	progress, end := c.watchDownload(resp.ContentLength)
	n, err := io.Copy(io.MultiWriter(f, h, progress), io.LimitReader(resp.Body, maxDownloadBytes+1))
	end()
	if err != nil {
		return "", err
	}
	if n > maxDownloadBytes {
		return "", errTooLarge
	}
	return hex.EncodeToString(h.Sum(nil)), f.Close()
}

// expectedChecksum finds name in a sha256sum listing; "" if not listed.
func (c *cli) expectedChecksum(url, name string) (string, error) {
	resp, err := c.get(url, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0], nil
		}
	}
	return "", sc.Err()
}

// extractTarball unpacks a release tarball into dir, dropping the top-level
// termote-<v>-<os>-<arch>/ directory.
func extractTarball(file, dir string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	budget := maxExtractBytes
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		rel, ok := stripTopDir(h.Name)
		if !ok {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeExtracted(tr, dst, h.FileInfo().Mode().Perm(), &budget); err != nil {
				return err
			}
		}
	}
}

// stripTopDir removes the first path element and rejects paths that would
// escape the install dir.
// A backslash is refused outright: path.Clean treats it as a plain character
// but Windows reads it as a separator ("top/..\..\x").
func stripTopDir(name string) (string, bool) {
	if strings.Contains(name, "\\") {
		return "", false
	}
	name = strings.TrimPrefix(path.Clean("/"+name), "/")
	_, rel, ok := strings.Cut(name, "/")
	if !ok || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", false
	}
	return rel, true
}

// writeExtracted writes r to dst, at most *budget bytes, and takes what it
// wrote off *budget.
func writeExtracted(r io.Reader, dst string, perm os.FileMode, budget *int64) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o200)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(r, *budget+1))
	if err == nil && n > *budget {
		err = errTooLarge
	}
	if err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	*budget -= n
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// extractZip unpacks a release zip into dir, dropping the top-level
// directory, with the same path checks as extractTarball.
func extractZip(file, dir string) error {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer zr.Close()
	budget := maxExtractBytes
	for _, f := range zr.File {
		rel, ok := stripTopDir(f.Name)
		if !ok {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if !f.Mode().IsRegular() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeExtracted(rc, dst, f.Mode().Perm()|0o644, &budget)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// compareVersions orders X.Y.Z[-pre]; a pre-release sorts before its release.
func compareVersions(a, b string) int {
	ac, ap, _ := strings.Cut(a, "-")
	bc, bp, _ := strings.Cut(b, "-")
	if d := compareDotted(ac, bc, true); d != 0 {
		return d
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	}
	return compareDotted(ap, bp, false)
}

func compareDotted(a, b string, numericOnly bool) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		if i >= len(as) {
			return -1
		}
		if i >= len(bs) {
			return 1
		}
		an, aerr := strconv.Atoi(as[i])
		bn, berr := strconv.Atoi(bs[i])
		if aerr == nil && berr == nil {
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
			continue
		}
		if numericOnly {
			return strings.Compare(as[i], bs[i])
		}
		// Numeric identifiers sort before alphanumeric ones (semver).
		switch {
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		}
		if d := strings.Compare(as[i], bs[i]); d != 0 {
			return d
		}
	}
	return 0
}

// sameFile reports whether a and b name one file: the same path, or two
// paths to it (a symlinked home; on Windows also a short 8.3 name or
// another case, which a path no longer there is compared by).
func sameFile(a, b string) bool {
	if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
		return true
	}
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}

// firstHashVersion is the first release that keeps only the hash of the
// password (password_hash.go). An older one finds no password it can read in
// a config saved since, and does not start.
const firstHashVersion = "2.50.0"

// hashDowngrade refuses an update to target, older than firstHashVersion,
// once the saved config holds a password hash: that version could not read
// it. With --force the update goes on, and start --fresh sets a password
// that version reads.
func hashDowngrade(saved *savedConfig, target string) error {
	hashed := saved != nil && (saved.PasswordHash != "" || saved.Container != nil && saved.Container.PasswordHash != "")
	if !hashed || compareVersions(target, firstHashVersion) >= 0 {
		return nil
	}
	return fmt.Errorf("v%s cannot read the saved password: Termote keeps only its hash since v%s; to go back anyway, run termote update --version %s --force, then set a new password with: termote start --fresh", target, firstHashVersion, target)
}

// oldContainerHint says, when the container runs an image from before
// socket-request, that container up updates it: until then no command of
// the CLI reaches it.
func (c *cli) oldContainerHint() {
	if !c.containerRunning() {
		return
	}
	if _, code := c.containerRequest(http.MethodGet, "/api/mux/health", nil); code == healthOldContainer {
		c.infof("The container still runs an older Termote; update it with 'termote container up', so it keeps only the hash of its password and the CLI reaches it")
	}
}
