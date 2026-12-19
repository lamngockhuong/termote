package main

import (
	"encoding/base64"
	"strings"
	"sync"
	"testing"
)

func TestPasswordHashVerifies(t *testing.T) {
	h, err := hashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("hash = %q, want the argon2id PHC form with OWASP's minimum", h)
	}
	if !validPasswordHash(h) {
		t.Fatal("own hash is not valid")
	}
	if !verifyPassword(h, "correct horse") {
		t.Fatal("right password does not verify")
	}
	for _, p := range []string{"", "correct hors", "correct horse ", "Correct horse"} {
		if verifyPassword(h, p) {
			t.Fatalf("%q verifies", p)
		}
	}
	if strings.Contains(h, "correct") {
		t.Fatal("hash holds the password")
	}
}

func TestPasswordHashSaltsEachHash(t *testing.T) {
	a, _ := hashPassword("same password")
	b, _ := hashPassword("same password")
	if a == b {
		t.Fatal("two hashes of one password are equal: no random salt")
	}
	if !verifyPassword(a, "same password") || !verifyPassword(b, "same password") {
		t.Fatal("hashes do not verify")
	}
}

func TestPasswordHashRefusesBadOnes(t *testing.T) {
	good, _ := hashPassword("pw")
	parts := strings.Split(good, "$")
	salt, key := parts[4], parts[5]
	b64 := base64.RawStdEncoding
	with := func(params, s, k string) string { return "$argon2id$v=19$" + params + "$" + s + "$" + k }
	for name, h := range map[string]string{
		"empty":           "",
		"plain":           "pw",
		"argon2i":         strings.Replace(good, "argon2id", "argon2i", 1),
		"other version":   strings.Replace(good, "v=19", "v=16", 1),
		"too much memory": with("m=1048576,t=2,p=1", salt, key),
		"too many passes": with("m=19456,t=11,p=1", salt, key),
		"too many lanes":  with("m=65536,t=2,p=5", salt, key),
		"memory below p":  with("m=7,t=2,p=1", salt, key),
		"zero passes":     with("m=19456,t=0,p=1", salt, key),
		"leading zero":    with("m=019456,t=2,p=1", salt, key),
		"params order":    with("t=2,m=19456,p=1", salt, key),
		"short salt":      with("m=19456,t=2,p=1", b64.EncodeToString(make([]byte, 8)), key),
		"long key":        with("m=19456,t=2,p=1", salt, b64.EncodeToString(make([]byte, 64))),
		"padded salt":     with("m=19456,t=2,p=1", salt+"==", key),
		"extra field":     good + "$x",
	} {
		if validPasswordHash(h) {
			t.Errorf("%s: %q is valid", name, h)
		}
		if verifyPassword(h, "pw") {
			t.Errorf("%s: verifies", name)
		}
	}
}

// testHashes caches testHash: argon2 takes 19 MiB and some tens of
// milliseconds a hash, and many tests save the same few passwords.
var testHashes sync.Map

// testHash is a hash of p for a saved config in tests ("" stays "").
func testHash(p string) string {
	if p == "" {
		return ""
	}
	if h, ok := testHashes.Load(p); ok {
		return h.(string)
	}
	h, err := hashPassword(p)
	if err != nil {
		panic(err)
	}
	actual, _ := testHashes.LoadOrStore(p, h)
	return actual.(string)
}
