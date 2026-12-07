package main

import "github.com/BurntSushi/toml"

// hcConfigMax bounds herdr-core's config.toml.
const hcConfigMax = 64 << 10

// hcConfigSocket is `socket` in herdr-core's config.toml, where a core
// listens when HC_SOCKET is not set (herdr-core paths.rs; config.rs):
// $XDG_CONFIG_HOME (else the OS's config home)/herdr-core/config.toml. The
// key is matched exactly, as serde does, and a file that does not decode is
// ignored whole, as hc ignores it. It must be a regular file of at most
// hcConfigMax, opened without blocking.
func hcConfigSocket(env []string) string {
	b, err := readSmallRegular(hcConfigPath(env), hcConfigMax)
	if err != nil {
		return ""
	}
	var cfg map[string]any
	if _, err := toml.Decode(string(b), &cfg); err != nil {
		return ""
	}
	socket, _ := cfg["socket"].(string)
	return socket
}
