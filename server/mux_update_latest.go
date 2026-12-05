package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The fixed places a backend's newest release is read from: nothing of the
// request goes into them, and no cookie or token is sent.
var (
	muxHerdrManifestURL = "https://herdr.dev/latest.json"
	muxHcManifestURL    = "https://releases.herdr.dev/core/latest.json"
	muxGitHubLatestURL  = map[string]string{
		"zellij": "https://api.github.com/repos/zellij-org/zellij/releases/latest",
		"psmux":  "https://api.github.com/repos/psmux/psmux/releases/latest",
	}
)

const (
	// muxLatestTimeout bounds each read of a newer version.
	muxLatestTimeout = 10 * time.Second
	// muxLatestTTL keeps a read for an hour, a failure for ten minutes.
	muxLatestTTL       = time.Hour
	muxLatestFailedTTL = 10 * time.Minute
	// muxLatestMaxBody caps a manifest or a release, muxBrewMaxOut brew's
	// answer.
	muxLatestMaxBody = 1 << 20
	muxBrewMaxOut    = 64 << 10
)

// muxLatest is a backend's newest release as its source states it.
type muxLatest struct {
	Version string
	// Protocol is Herdr's socket protocol, Generation herdr-core's; 0 when
	// the source does not state it.
	Protocol, Generation int
	// Pinned: brew keeps the formula where it is.
	Pinned bool
}

var (
	// errMuxLatest: a source answered nothing usable.
	errMuxLatest = errors.New("no usable newer version")
	// errMuxNoSource: no source states the install's newer version (a
	// distro's package: its manager knows).
	errMuxNoSource = errors.New("no source for a newer version")
)

// muxLatestSource reads newer versions; tests replace get and brew.
type muxLatestSource struct {
	get  func(ctx context.Context, url string) ([]byte, error)
	brew func(ctx context.Context, brew, formula string) ([]byte, error)
	now  func() time.Time

	mu    sync.Mutex
	cache map[string]muxLatestEntry
}

type muxLatestEntry struct {
	latest muxLatest
	err    error
	at     time.Time
}

func newMuxLatestSource(version string) *muxLatestSource {
	client := &http.Client{Timeout: muxLatestTimeout, CheckRedirect: muxHTTPSRedirect}
	return &muxLatestSource{
		get:   func(ctx context.Context, url string) ([]byte, error) { return muxHTTPGet(ctx, client, url, version) },
		brew:  muxBrewOutdated,
		now:   time.Now,
		cache: map[string]muxLatestEntry{},
	}
}

// muxHTTPSRedirect follows a few redirects, never off HTTPS.
func muxHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) >= 5 {
		return errors.New("redirect refused")
	}
	return nil
}

// muxHTTPGet reads url with no cookie or credential, at most
// muxLatestMaxBody bytes.
func muxHTTPGet(ctx context.Context, client *http.Client, url, version string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "termote/"+version)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, muxLatestMaxBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > muxLatestMaxBody {
		return nil, fmt.Errorf("%s: answer too large", url)
	}
	return b, nil
}

// muxBrewOutdated asks brew whether formula is outdated, without updating
// Homebrew's own index first (that is left to the upgrade).
func muxBrewOutdated(ctx context.Context, brew, formula string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, brew, "outdated", "--json=v2", "--formula", formula)
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1")
	var out bytes.Buffer
	cmd.Stdout = &cappedWriter{w: &out, n: muxBrewMaxOut}
	// brew outdated exits 1 when something is outdated: the JSON says.
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && out.Len() > 0) {
		return nil, err
	}
	return out.Bytes(), nil
}

// cappedWriter keeps the first n bytes and drops the rest.
type cappedWriter struct {
	w io.Writer
	n int
}

func (c *cappedWriter) Write(p []byte) (int, error) {
	if c.n > 0 {
		k := min(len(p), c.n)
		c.w.Write(p[:k])
		c.n -= k
	}
	return len(p), nil
}

// latest returns backend's newest release for the install in, from the
// cache unless fresh. A source that does not apply gives errMuxLatest.
func (s *muxLatestSource) latest(ctx context.Context, backend string, in muxInstall, fresh bool) (muxLatest, error) {
	key, read := s.reader(backend, in)
	if read == nil {
		return muxLatest{}, errMuxNoSource
	}
	now := s.now()
	s.mu.Lock()
	if e, ok := s.cache[key]; ok && !fresh {
		ttl := muxLatestTTL
		if e.err != nil {
			ttl = muxLatestFailedTTL
		}
		if now.Sub(e.at) < ttl {
			s.mu.Unlock()
			return e.latest, e.err
		}
	}
	s.mu.Unlock()
	// Not cut short by the page that asked going away: a cancelled read
	// would be kept as a failure for ten minutes.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), muxLatestTimeout)
	defer cancel()
	l, err := read(ctx)
	if err != nil {
		l = muxLatest{}
	}
	s.mu.Lock()
	s.cache[key] = muxLatestEntry{latest: l, err: err, at: now}
	s.mu.Unlock()
	return l, err
}

// reader picks where in's newest release is read, and its cache key.
func (s *muxLatestSource) reader(backend string, in muxInstall) (string, func(context.Context) (muxLatest, error)) {
	switch {
	case in.Kind == muxKindHomebrew:
		brew := in.Prefix + "/bin/brew"
		return "brew\x00" + brew + "\x00" + in.Package, func(ctx context.Context) (muxLatest, error) {
			b, err := s.brew(ctx, brew, in.Package)
			if err != nil {
				return muxLatest{}, err
			}
			return parseBrewOutdated(b, in.Package)
		}
	case backend == "herdr":
		return muxHerdrManifestURL, func(ctx context.Context) (muxLatest, error) {
			b, err := s.get(ctx, muxHerdrManifestURL)
			if err != nil {
				return muxLatest{}, err
			}
			var m struct {
				Version  string `json:"version"`
				Protocol int    `json:"protocol"`
			}
			if json.Unmarshal(b, &m) != nil || !muxReleaseVersion(m.Version) || m.Protocol <= 0 {
				return muxLatest{}, errMuxLatest
			}
			return muxLatest{Version: m.Version, Protocol: m.Protocol}, nil
		}
	case backend == "hc":
		return muxHcManifestURL, func(ctx context.Context) (muxLatest, error) {
			b, err := s.get(ctx, muxHcManifestURL)
			if err != nil {
				return muxLatest{}, err
			}
			var m struct {
				Version    string `json:"version"`
				Generation int    `json:"generation"`
			}
			if json.Unmarshal(b, &m) != nil || !muxReleaseVersion(m.Version) || m.Generation <= 0 {
				return muxLatest{}, errMuxLatest
			}
			return muxLatest{Version: m.Version, Generation: m.Generation}, nil
		}
	// Upstream's release is what cargo and a copy by hand get; psmux's
	// managers all follow it. A distro's Zellij comes when the distro has it.
	case backend == "psmux" || backend == "zellij" && (in.Kind == muxKindCargo || in.Kind == muxKindManual):
		url := muxGitHubLatestURL[backend]
		return url, func(ctx context.Context) (muxLatest, error) {
			b, err := s.get(ctx, url)
			if err != nil {
				return muxLatest{}, err
			}
			var r struct {
				Tag        string `json:"tag_name"`
				Draft      bool   `json:"draft"`
				Prerelease bool   `json:"prerelease"`
			}
			v := ""
			if json.Unmarshal(b, &r) == nil && !r.Draft && !r.Prerelease {
				v = strings.TrimPrefix(r.Tag, "v")
			}
			if !muxReleaseVersion(v) {
				return muxLatest{}, errMuxLatest
			}
			return muxLatest{Version: v}, nil
		}
	}
	return "", nil
}

// muxVersionWord is a version brew states: digits and dots, perhaps a
// letter (tmux) or a pre-release part.
var muxVersionWord = regexp.MustCompile(`^[0-9]{1,4}(?:\.[0-9]{1,4}){1,2}[a-z]?(?:-[0-9A-Za-z.]{1,32})?$`)

// muxReleaseVersion is a version a manifest or a release states: three
// numbers, perhaps a short pre-release part, nothing a shell or a flag reads.
func muxReleaseVersion(v string) bool {
	return validHcVersion(v) && muxVersionWord.MatchString(v)
}

// parseBrewOutdated reads `brew outdated --json=v2`: formula's newer
// version, or none (an empty Version) when it is current.
func parseBrewOutdated(b []byte, formula string) (muxLatest, error) {
	var out struct {
		Formulae []struct {
			Name    string `json:"name"`
			Current string `json:"current_version"`
			Pinned  bool   `json:"pinned"`
		} `json:"formulae"`
	}
	if json.Unmarshal(b, &out) != nil {
		return muxLatest{}, errMuxLatest
	}
	for _, f := range out.Formulae {
		if f.Name != formula {
			continue
		}
		v := strings.TrimSpace(f.Current)
		// "3.6a", "0.46.1", "0.9.5_1" (a rebuild: its version is before _)
		v, _, _ = strings.Cut(v, "_")
		if !muxVersionWord.MatchString(v) {
			return muxLatest{}, errMuxLatest
		}
		return muxLatest{Version: v, Pinned: f.Pinned}, nil
	}
	return muxLatest{}, nil
}
