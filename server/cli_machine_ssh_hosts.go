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
	// sshIncludeGlobsMax bounds the Include patterns expanded in all, a
	// pattern that matches nothing counted too.
	sshIncludeGlobsMax = 256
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
	added, err := storedMachines(c.machinesFile())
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
	files, globs int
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
	b, err := io.ReadAll(io.LimitReader(f, sshConfigFileMax+1))
	f.Close()
	if err != nil {
		return
	}
	// A longer file is read up to the limit, without its cut last line,
	// which could name a shorter host than the one written
	if len(b) > sshConfigFileMax {
		b = b[:bytes.LastIndexByte(b[:sshConfigFileMax], '\n')+1]
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 4096), sshConfigFileMax+1)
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
	if r.globs >= sshIncludeGlobsMax || r.files >= sshConfigFilesMax || len(r.hosts) >= sshHostsMax {
		return
	}
	r.globs++
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return
	}
	for _, m := range matches {
		r.read(m, depth+1)
	}
}

// sshConfigLine is a config line's keyword, lower case, and its arguments,
// split as ssh splits them (argv_split): "keyword args", "keyword=args" or
// "keyword = args"; an argument in single or double quotes may hold spaces,
// a backslash keeps the next quote, backslash or space as it is, and a word
// starting with # ends the line. "" for a blank line or a comment; no
// arguments for a line with an unclosed quote, which ssh refuses.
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
	args, ok := sshSplitArgs(rest)
	if !ok {
		return key, nil
	}
	return key, args
}

func sshSplitArgs(s string) ([]string, bool) {
	var args []string
	space := func(c byte) bool { return c == ' ' || c == '\t' }
	for i := 0; i < len(s); {
		for i < len(s) && space(s[i]) {
			i++
		}
		if i == len(s) || s[i] == '#' {
			break
		}
		var a strings.Builder
		var quote byte
		for ; i < len(s); i++ {
			c := s[i]
			switch {
			case quote == 0 && space(c):
			case c == '\\' && i+1 < len(s) && (s[i+1] == '\'' || s[i+1] == '"' || s[i+1] == '\\' || quote == 0 && space(s[i+1])):
				i++
				a.WriteByte(s[i])
				continue
			case quote == 0 && (c == '\'' || c == '"'):
				quote = c
				continue
			case quote != 0 && c == quote:
				quote = 0
				continue
			default:
				a.WriteByte(c)
				continue
			}
			break
		}
		if quote != 0 {
			return nil, false
		}
		if a.Len() > 0 {
			args = append(args, a.String())
		}
	}
	return args, true
}
