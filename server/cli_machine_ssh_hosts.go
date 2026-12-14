package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// `machine ssh-hosts [--json]` lists the Host names of the user's
// ~/.ssh/config (and the files it Includes) that machine add could take, for
// the desktop app to offer while the user types an alias. It reads the
// files only: no ssh runs, nothing reaches the network, and only the names
// are printed, never a HostName, User, Port, IdentityFile or any other
// line of a block. A pattern (*, ?, !), a name the alias check refuses and
// an alias already added are left out.

const (
	// sshHostsMax bounds the names printed.
	sshHostsMax = 200
	// sshConfigFileMax bounds one config file read; sshConfigFilesMax the
	// files read in all (Include globs), sshIncludeDepthMax how deep an
	// Include goes (ssh's own limit is 16).
	sshConfigFileMax   = 1 << 20
	sshConfigFilesMax  = 64
	sshIncludeDepthMax = 16
)

func (c *cli) machineSSHHosts(args []string) error {
	asJSON := false
	fs := c.newFlagSet("machine ssh-hosts")
	fs.BoolVar(&asJSON, "json", false, "")
	if pos, err := parseArgs(fs, args); err != nil {
		return flagErr(err)
	} else if len(pos) > 0 {
		return usageError("usage: termote machine ssh-hosts [--json]")
	}
	added, err := loadMachines(c.machinesFile())
	if err != nil {
		return err
	}
	hosts := []string{}
	for _, h := range c.sshConfigHosts() {
		if !machineAliasAdded(added, h) {
			hosts = append(hosts, h)
		}
	}
	if asJSON {
		return json.NewEncoder(c.out).Encode(map[string]any{"hosts": hosts})
	}
	c.heading("Hosts of ~/.ssh/config")
	if len(hosts) == 0 {
		fmt.Fprintln(c.out, "  None to add.")
	}
	for _, h := range hosts {
		fmt.Fprintf(c.out, "  %s\n", h)
	}
	fmt.Fprintln(c.out)
	return nil
}

func machineAliasAdded(list []machineRecord, alias string) bool {
	for _, m := range list {
		if strings.EqualFold(m.Alias, alias) {
			return true
		}
	}
	return false
}

// sshConfigHosts are the Host names of ~/.ssh/config and its Includes, in
// the order ssh reads them, each once (ssh compares names without case),
// at most sshHostsMax. A missing or unreadable file gives none.
func (c *cli) sshConfigHosts() []string {
	r := sshConfigReader{sshDir: filepath.Join(c.home, ".ssh"), home: c.home, seen: map[string]bool{}}
	r.read(filepath.Join(r.sshDir, "config"), 0)
	return r.hosts
}

type sshConfigReader struct {
	sshDir, home string
	files        int
	hosts        []string
	seen         map[string]bool
}

func (r *sshConfigReader) read(path string, depth int) {
	if depth > sshIncludeDepthMax || r.files >= sshConfigFilesMax || len(r.hosts) >= sshHostsMax {
		return
	}
	// A regular file only: never a fifo or a device that would block.
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return
	}
	r.files++
	f, err := os.Open(path)
	if err != nil {
		return
	}
	b, err := io.ReadAll(io.LimitReader(f, sshConfigFileMax))
	f.Close()
	if err != nil {
		return
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 4096), sshConfigFileMax)
	for sc.Scan() {
		key, args := sshConfigLine(sc.Text())
		switch key {
		case "host":
			for _, h := range args {
				r.addHost(h)
			}
		case "include":
			for _, a := range args {
				r.include(a, depth)
			}
		}
	}
}

func (r *sshConfigReader) addHost(h string) {
	if len(r.hosts) >= sshHostsMax || strings.ContainsAny(h, "*?!") || !aliasRe.MatchString(h) {
		return
	}
	k := strings.ToLower(h)
	if r.seen[k] {
		return
	}
	r.seen[k] = true
	r.hosts = append(r.hosts, h)
}

// include reads the files an Include names: ~ is the home, and a relative
// path is under ~/.ssh, as ssh reads the user's config; globs in name order.
func (r *sshConfigReader) include(pattern string, depth int) {
	switch {
	case pattern == "~":
		pattern = r.home
	case strings.HasPrefix(pattern, "~/"):
		pattern = filepath.Join(r.home, pattern[2:])
	case !filepath.IsAbs(pattern):
		pattern = filepath.Join(r.sshDir, pattern)
	}
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return
	}
	for _, m := range matches {
		r.read(m, depth+1)
	}
}

// sshConfigLine is a config line's keyword, lower case, and its arguments:
// "keyword args", "keyword=args" or "keyword = args", an argument in double
// quotes may hold spaces; "" for a blank line or a comment.
func sshConfigLine(line string) (string, []string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", nil
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return strings.ToLower(line), nil
	}
	key := strings.ToLower(line[:end])
	rest := strings.TrimLeft(line[end:], " \t")
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimLeft(rest[1:], " \t")
	}
	var args []string
	for rest != "" {
		var a string
		if rest[0] == '"' {
			q := strings.IndexByte(rest[1:], '"')
			if q < 0 {
				return key, args // an unclosed quote: ssh refuses the line
			}
			a, rest = rest[1:q+1], rest[q+2:]
		} else if i := strings.IndexAny(rest, " \t"); i >= 0 {
			a, rest = rest[:i], rest[i:]
		} else {
			a, rest = rest, ""
		}
		if a != "" && a[0] == '#' {
			break // a comment after the arguments
		}
		if a != "" {
			args = append(args, a)
		}
		rest = strings.TrimLeft(rest, " \t")
	}
	return key, args
}
