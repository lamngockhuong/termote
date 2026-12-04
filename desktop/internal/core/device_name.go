package core

import (
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

// plainDeviceName names the app's device when the computer's name gives
// nothing usable, or a Termote refuses the longer name.
const plainDeviceName = "Desktop"

// maxDeviceName is the server's bound on a device's name, in bytes.
const maxDeviceName = 64

// hostname reads the computer's name; tests replace it.
var hostname = os.Hostname

// appDeviceName names the device the app pairs: "Desktop (<computer>)", so
// the server's device list tells one computer's app from another's (the
// pairing time is a column of its own there). The computer's name is
// untrusted: deviceNameFor cleans it to what `termote pair --name` accepts.
func appDeviceName() string {
	h, err := hostname()
	if err != nil {
		return plainDeviceName
	}
	return deviceNameFor(h)
}

// deviceNameFor is the name for the computer named host: its first label
// (no ".local" or domain), without invalid UTF-8, control or format
// characters (bidi overrides, zero-width), trimmed and cut on a rune
// boundary so the whole name stays within maxDeviceName bytes; plain
// "Desktop" when nothing is left.
func deviceNameFor(host string) string {
	host, _, _ = strings.Cut(strings.ToValidUTF8(host, ""), ".")
	host = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, host))
	room := maxDeviceName - len(plainDeviceName+" ()")
	for len(host) > room {
		_, size := utf8.DecodeLastRuneInString(host)
		host = host[:len(host)-size]
	}
	if host = strings.TrimSpace(host); host == "" {
		return plainDeviceName
	}
	return plainDeviceName + " (" + host + ")"
}
