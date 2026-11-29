package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The consent to read the agents' logins (plan limits): off until a full
// client turns it on in the PWA, kept in <stateDir>/plan-limits/consent.json.
// The file says only whether it is on, since when, and which directories a
// pane named were confirmed one by one, as keyed hashes under a salt kept in
// the same file (the paths themselves are never written). Who turned it on
// or off goes to an audit: line, never into the file. start --fresh and
// uninstall take it back (revokePlanLimitsConsent).

const planConsentFile = "consent.json"

type planConsent struct {
	Enabled bool     `json:"enabled"`
	At      string   `json:"at,omitempty"`
	Salt    string   `json:"salt,omitempty"`
	Dirs    []string `json:"dirs,omitempty"`
}

// loadPlanConsent reads the consent in dir; a missing or unreadable file is
// no consent.
func loadPlanConsent(dir string) planConsent {
	if dir == "" {
		return planConsent{}
	}
	b, err := readStateFile(filepath.Join(dir, planConsentFile))
	if err != nil {
		return planConsent{}
	}
	var c planConsent
	if json.Unmarshal(b, &c) != nil {
		return planConsent{}
	}
	return c
}

// savePlanConsent writes c into dir (created 0700).
func savePlanConsent(dir string, c planConsent) error {
	if dir == "" {
		return errors.New("plan limits have no state dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return writeStateFile("plan limits", dir, "consent", filepath.Join(dir, planConsentFile), b, true)
}

// dirHash is the keyed hash of one agent's directory under the consent's
// salt, made when the first directory is confirmed.
func (c *planConsent) dirHash(agent, path string) string {
	if c.Salt == "" {
		var b [16]byte
		rand.Read(b[:])
		c.Salt = hex.EncodeToString(b[:])
	}
	h := hmac.New(sha256.New, []byte(c.Salt))
	h.Write([]byte(agent + "\x00" + filepath.Clean(path)))
	return hex.EncodeToString(h.Sum(nil))
}

// allows reports whether the directory a pane named was confirmed.
func (c planConsent) allows(agent, path string) bool {
	if !c.Enabled || c.Salt == "" {
		return false
	}
	return slices.Contains(c.Dirs, c.dirHash(agent, path))
}

// confirm adds a pane's directory to the consent.
func (c *planConsent) confirm(agent, path string) {
	if h := c.dirHash(agent, path); !slices.Contains(c.Dirs, h) {
		c.Dirs = append(c.Dirs, h)
	}
}

// enable turns the consent on (keeping the confirmed directories) or off
// (forgetting them).
func (c *planConsent) enable(on bool, now time.Time) {
	if !on {
		*c = planConsent{}
		return
	}
	if !c.Enabled {
		c.Enabled, c.At = true, now.UTC().Format(time.RFC3339)
	}
}

// revokePlanLimitsConsent removes the consent file in dir: start --fresh and
// uninstall take the consent back. A missing file is no error.
func revokePlanLimitsConsent(dir string) error {
	err := os.Remove(filepath.Join(dir, planConsentFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
