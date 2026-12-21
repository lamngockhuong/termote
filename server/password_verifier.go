package main

import (
	"crypto/subtle"
	"sync/atomic"
	"time"
)

// passwordVerifier checks the password serve signs in with. It has one of
// two forms:
//
//   - hash: the argon2id hash of the saved config, or TERMOTE_PASS_HASH
//     (the container). The password itself is not known.
//   - plain: TERMOTE_PASS (development, the E2E suite, a container run
//     straight from the image), or the password of a config saved before
//     hashes, until it is saved again (config_migrate.go).
type passwordVerifier struct {
	hash  string
	plain string
}

func hashVerifier(hash string) passwordVerifier  { return passwordVerifier{hash: hash} }
func plainVerifier(pass string) passwordVerifier { return passwordVerifier{plain: pass} }

// empty reports whether there is no password to sign in with.
func (v passwordVerifier) empty() bool { return v.hash == "" && v.plain == "" }

// slow reports whether verify runs argon2 (verifyGate bounds it).
func (v passwordVerifier) slow() bool { return v.hash != "" }

// verify reports whether p is the password, in time that does not depend
// on how much of p is right.
func (v passwordVerifier) verify(p string) bool {
	if v.hash != "" {
		return verifyPassword(v.hash, p)
	}
	return v.plain != "" && subtle.ConstantTimeCompare([]byte(p), []byte(v.plain)) == 1
}

// genSecret is what paired devices and push subscriptions are bound to
// (deviceStore, pushStore): they stop signing in once it changes. It is the
// same across restarts as long as the password is: the saved hash itself,
// or the plain password (as before hashes, so a server run with TERMOTE_PASS
// keeps its devices). Saving a config before hashes again changes it once.
func (v passwordVerifier) genSecret() string {
	if v.hash != "" {
		return v.hash
	}
	return v.plain
}

// The argon2 work sign-ins may do at once: each takes argonMemoryKiB (19 MiB)
// for some tens of milliseconds. A request that would wait beyond
// verifyQueueMax others, or longer than verifyWaitMax, is answered 503
// instead, and not counted as a failed attempt: the server is busy, the
// password may be right.
const (
	verifySlots    = 2
	verifyQueueMax = 16
	verifyWaitMax  = 5 * time.Second
)

// verifyGate bounds the argon2 work of one newBasicAuth (see verifySlots).
type verifyGate struct {
	slots   chan struct{}
	waiting atomic.Int32
	wait    time.Duration
	// onVerify, when set (tests), runs while a slot is held.
	onVerify func()
}

func newVerifyGate(onVerify func()) *verifyGate {
	return &verifyGate{slots: make(chan struct{}, verifySlots), wait: verifyWaitMax, onVerify: onVerify}
}

// verify runs v.verify(p) in a slot; busy is true when it did not run.
func (g *verifyGate) verify(v passwordVerifier, p string) (ok, busy bool) {
	select {
	case g.slots <- struct{}{}:
	default:
		if g.waiting.Add(1) > verifyQueueMax {
			g.waiting.Add(-1)
			return false, true
		}
		t := time.NewTimer(g.wait)
		select {
		case g.slots <- struct{}{}:
			t.Stop()
			g.waiting.Add(-1)
		case <-t.C:
			g.waiting.Add(-1)
			return false, true
		}
	}
	defer func() { <-g.slots }()
	if g.onVerify != nil {
		g.onVerify()
	}
	return v.verify(p), false
}

// verifier is the password cfg signs in with: its hash when it has one,
// else its plain password.
func (cfg serveConfig) verifier() passwordVerifier {
	if cfg.PassHash != "" {
		return hashVerifier(cfg.PassHash)
	}
	return plainVerifier(cfg.Pass)
}
