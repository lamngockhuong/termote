package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The password is saved as an argon2id hash in the PHC string format:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
//
// salt and hash are unpadded standard base64. The parameters are OWASP's
// minimum for argon2id (19 MiB, 2 passes, one lane): Termote also runs on
// small machines, and a generated password is strong already. They are read
// back from the string, so raising them later keeps old hashes verifying.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32

	// The most a saved hash may ask for: an edited config must not make the
	// server allocate gigabytes, or spin, on every sign-in.
	argonMaxMemoryKiB = 64 * 1024
	argonMaxTime      = 10
	argonMaxThreads   = 4
)

var errBadPasswordHash = errors.New("not a valid argon2id password hash")

// argonHash is a parsed PHC string.
type argonHash struct {
	memory  uint32
	time    uint32
	threads uint8
	salt    []byte
	key     []byte
}

// hashPassword returns the PHC string of p with a random salt.
func hashPassword(p string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(p), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// parsePasswordHash reads a PHC string, refusing parameters beyond the
// limits above and a salt or hash of another length.
func parsePasswordHash(s string) (argonHash, error) {
	parts := strings.Split(s, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v="+strconv.Itoa(argon2.Version) {
		return argonHash{}, errBadPasswordHash
	}
	var h argonHash
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return argonHash{}, errBadPasswordHash
	}
	for i, want := range []string{"m", "t", "p"} {
		k, v, ok := strings.Cut(params[i], "=")
		if !ok || k != want {
			return argonHash{}, errBadPasswordHash
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || n == 0 || v != strconv.FormatUint(n, 10) {
			return argonHash{}, errBadPasswordHash
		}
		switch want {
		case "m":
			h.memory = uint32(n)
		case "t":
			h.time = uint32(n)
		case "p":
			if n > argonMaxThreads {
				return argonHash{}, errBadPasswordHash
			}
			h.threads = uint8(n)
		}
	}
	// argon2 needs at least 8 KiB per lane.
	if h.memory > argonMaxMemoryKiB || h.memory < 8*uint32(h.threads) || h.time > argonMaxTime {
		return argonHash{}, errBadPasswordHash
	}
	b64 := base64.RawStdEncoding
	var err error
	if h.salt, err = b64.DecodeString(parts[4]); err != nil || len(h.salt) != argonSaltLen {
		return argonHash{}, errBadPasswordHash
	}
	if h.key, err = b64.DecodeString(parts[5]); err != nil || len(h.key) != argonKeyLen {
		return argonHash{}, errBadPasswordHash
	}
	return h, nil
}

// validPasswordHash reports whether s is a hash verifyPassword accepts.
func validPasswordHash(s string) bool {
	_, err := parsePasswordHash(s)
	return err == nil
}

// verifyPassword reports whether p is the password encoded hashes, comparing
// in constant time. An invalid hash matches nothing.
func verifyPassword(encoded, p string) bool {
	h, err := parsePasswordHash(encoded)
	if err != nil {
		return false
	}
	key := argon2.IDKey([]byte(p), h.salt, h.time, h.memory, h.threads, uint32(len(h.key)))
	return subtle.ConstantTimeCompare(key, h.key) == 1
}
