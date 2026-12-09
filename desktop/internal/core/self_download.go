package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// The app downloads its new version from the fixed addresses of a GitHub
// release, by version: checksums.txt, its signature, and the one package of
// this platform. Redirects stay on HTTPS (at most four, five requests, any
// host, as the server's muxHTTPSRedirect): the trust is the signature and the sha256, not
// the host. The signature is checked before anything is read from the
// listing, and the package is hashed as it is written.

// releaseDownloadBase is where a release's assets are (a variable for
// tests).
var releaseDownloadBase = "https://github.com/lamngockhuong/termote/releases/download/"

const (
	// packageMax bounds the package (an AppImage or a zip of tens of MB).
	packageMax = 200 << 20
	// smallTimeout bounds the listing and its signature, packageTimeout
	// the package.
	smallTimeout   = time.Minute
	packageTimeout = 15 * time.Minute
)

// httpsRedirect follows a few redirects, never off HTTPS.
func httpsRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) >= 5 {
		return errors.New("redirect refused")
	}
	return nil
}

// releaseFetcher reads a release's assets.
type releaseFetcher struct {
	client *http.Client
	base   string
}

func newReleaseFetcher() *releaseFetcher {
	return &releaseFetcher{client: &http.Client{CheckRedirect: httpsRedirect}, base: releaseDownloadBase}
}

// assetURL is the address of file in release v.
func (f *releaseFetcher) assetURL(v, file string) string { return f.base + "v" + v + "/" + file }

// get asks for url, HTTPS only, with no cookie or credential; 200 only.
func (f *releaseFetcher) get(ctx context.Context, url string) (*http.Response, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("not an HTTPS address: " + url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "termote-desktop")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return nil, errNotFound
		}
		return nil, fmt.Errorf("%s answered %d", url, resp.StatusCode)
	}
	return resp, nil
}

var errNotFound = errors.New("not found")

// small reads url whole, refusing more than limit bytes.
func (f *releaseFetcher) small(ctx context.Context, url string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, smallTimeout)
	defer cancel()
	resp, err := f.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", url, limit)
	}
	return b, nil
}

// Checksums is release v's checksums.txt, once its signature checks out
// with the pinned key. A release before the signed ones is refused.
func (f *releaseFetcher) Checksums(ctx context.Context, v string) ([]byte, error) {
	if !releaseVersionRe.MatchString(v) || compareVersions(v, signedUpdateVersion) < 0 {
		return nil, fmt.Errorf("v%s is not a signed release", v)
	}
	listing, err := f.small(ctx, f.assetURL(v, checksumsName), maxChecksumsSize)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s of v%s: %w", checksumsName, v, err)
	}
	sig, err := f.small(ctx, f.assetURL(v, checksumsSigName), maxSigSize)
	if err != nil {
		return nil, fmt.Errorf("cannot download %s of v%s: %w", checksumsSigName, v, err)
	}
	if err := verifyChecksums(listing, sig); err != nil {
		return nil, err
	}
	return listing, nil
}

// Download writes url to dst, a new file, hashing it as it is written:
// dst stays only when it is at most limit bytes and its sha256 is want.
// progress (nil for none) hears the bytes written and the total, -1 when the
// answer gives no length within limit.
func (f *releaseFetcher) Download(ctx context.Context, url, dst, want string, limit int64, progress func(done, total int64)) (err error) {
	ctx, cancel := context.WithTimeout(ctx, packageTimeout)
	defer cancel()
	resp, err := f.get(ctx, url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
		}
	}()
	h := sha256.New()
	var w io.Writer = io.MultiWriter(out, h)
	var count *progressWriter
	if progress != nil {
		total := resp.ContentLength
		if total <= 0 || total > limit {
			total = -1
		}
		count = &progressWriter{w: w, total: total, report: progress, now: time.Now}
		w = count
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if count != nil {
		count.flush()
	}
	if n > limit {
		return fmt.Errorf("the download is larger than %d bytes", limit)
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, want) {
		return fmt.Errorf("the download's sha256 %s is not the release's %s", got, want)
	}
	return nil
}

// Progress is reported at most every progressBytes or progressEvery, and
// once at the end.
const (
	progressBytes = 64 << 10
	progressEvery = 200 * time.Millisecond
)

// progressWriter counts the bytes written through it for report.
type progressWriter struct {
	w          io.Writer
	total      int64
	done       int64
	reported   int64
	lastReport time.Time
	report     func(done, total int64)
	now        func() time.Time
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	if p.done-p.reported >= progressBytes || p.now().Sub(p.lastReport) >= progressEvery {
		p.flush()
	}
	return n, err
}

// flush reports the bytes written so far.
func (p *progressWriter) flush() {
	p.reported, p.lastReport = p.done, p.now()
	p.report(p.done, p.total)
}

// packageName is the desktop app's package of release v for goos/goarch,
// as scripts/package-desktop.sh names it.
func packageName(goos, goarch, v string) string {
	ext := ".zip"
	if goos == "linux" {
		ext = ".AppImage"
	}
	return "termote-desktop-" + v + "-" + goos + "-" + goarch + ext
}

// fileSHA256 is the sha256 of the file at path, hex.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
