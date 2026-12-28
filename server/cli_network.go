package main

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

// termote network: which networks --lan is trusted on, through the running
// server's local socket, so it works over SSH when the browser is blocked and
// with --no-auth too.

const networkUsage = "usage: termote network [status] [--json] | trust [<id>] | forget <id> | block on|off"

// networkCallWait is longer than the server's wait for a gateway.
const networkCallWait = 15 * time.Second

func (c *cli) cmdNetwork(args []string) error {
	var asJSON bool
	fs := c.newFlagSet("network")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	cmd := "status"
	if len(pos) > 0 {
		cmd = pos[0]
	}
	switch {
	case cmd == "status" && len(pos) <= 1:
		return c.networkStatus(asJSON)
	case asJSON:
	case cmd == "trust" && len(pos) <= 2:
		return c.networkTrust(strings.Join(pos[1:], ""))
	case cmd == "forget" && len(pos) == 2:
		return c.networkForget(pos[1])
	case cmd == "block" && len(pos) == 2 && (pos[1] == "on" || pos[1] == "off"):
		return c.networkBlock(pos[1] == "on")
	}
	return usageError("%s", networkUsage)
}

// networkError is a refusal of the server, with its code.
type networkError struct {
	code string
	msg  string
	// block, fileUnusable: what a server that cannot tell its networks says
	// is saved.
	block, fileUnusable bool
}

func (e *networkError) Error() string { return e.msg }

// networkCall asks the native server on port over its local socket.
func (c *cli) networkCall(port int, method, path string, body any, wait time.Duration) (lanNetworkView, error) {
	var v lanNetworkView
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	resp, outcome := c.socketRequestWithin(port, method, lanNetworkRoute+path, data, wait)
	switch outcome {
	case socketAnswered:
	case socketMaybeSent:
		return v, errors.New(socketNoAnswerMsg)
	default:
		return v, fmt.Errorf("Termote did not answer on its local socket for port %d; start it: termote start", port)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return v, fmt.Errorf("unexpected answer from the server: %v", err)
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(b, &v); err != nil {
			return v, fmt.Errorf("unexpected answer from the server: %v", err)
		}
		return v, nil
	}
	var e struct {
		Error        string `json:"error"`
		Code         string `json:"code"`
		Block        bool   `json:"block"`
		FileUnusable bool   `json:"fileUnusable"`
	}
	json.Unmarshal(b, &e)
	ne := &networkError{code: e.Code, block: e.Block, fileUnusable: e.FileUnusable}
	switch {
	case e.Code == errLANUnsupported.code:
		ne.msg = "nothing to do here: " + c.networkUnsupported()
	case e.Code == errLANNetworkUnidentified.code:
		ne.msg = "this network cannot be identified (its router does not answer), so it cannot be trusted"
	case e.Code == errLANNetworkChanged.code:
		ne.msg = "the network changed meanwhile; see: termote network"
	case e.Code == errUnknownLANNetwork.code:
		ne.msg = "no trusted network has this id (list them: termote network)"
	case resp.StatusCode == http.StatusNotFound:
		ne.msg = "the running server does not know networks; update it: termote update"
	default:
		ne.msg = fmt.Sprintf("the server refused (HTTP %d): %s", resp.StatusCode, stripUnsafeRunes(e.Error))
	}
	return v, ne
}

// networkUnsupported says why the server follows no network.
func (c *cli) networkUnsupported() string {
	if saved, _ := c.loadConfig(); saved == nil || !saved.LAN {
		return "LAN access is off (turn it on: termote start --lan), so other machines cannot connect directly"
	}
	return lanUnsupportedWhy
}

func (c *cli) networkPort() int {
	saved, _ := c.loadConfig()
	return c.savedPort(saved)
}

func (c *cli) networkStatus(asJSON bool) error {
	v, err := c.networkCall(c.networkPort(), http.MethodGet, "", nil, networkCallWait)
	var ne *networkError
	if errors.As(err, &ne) && ne.code == errLANUnsupported.code {
		if asJSON {
			return c.printNetworkJSON(map[string]any{"state": lanUnsupported, "block": ne.block, "fileUnusable": ne.fileUnusable})
		}
		c.infof("Termote does not follow the network: %s", c.networkUnsupported())
		if ne.block {
			c.warnf("%s", blockNoEffect)
		}
		if ne.fileUnusable {
			c.warnf("%s", c.lanFileUnusable())
		}
		return nil
	}
	if err != nil {
		return err
	}
	if asJSON {
		return c.printNetworkJSON(v)
	}
	c.printNetwork(v)
	return nil
}

const blockNoEffect = "Blocking is saved as on but has no effect yet: the networks cannot be told here"

func (c *cli) lanFileUnusable() string {
	return fmt.Sprintf("%s cannot be used: no network is trusted and blocking counts as on. Repair it with: %s (the old file is kept beside it)", c.lanNetworksFile(), lanRepairCommands)
}

func (c *cli) printNetworkJSON(v any) error {
	enc := json.NewEncoder(c.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (c *cli) printNetwork(v lanNetworkView) {
	c.heading("LAN network")
	state := lanState(v.State).sentence()
	if v.State == "checking" {
		state = "being checked; ask again in a few seconds"
	}
	fmt.Fprintf(c.out, "  Now: %s\n", state)
	for _, n := range v.Current {
		mark := "not trusted"
		if n.Trusted {
			mark = "trusted"
		}
		fmt.Fprintf(c.out, "    %s (%s)\n", stripUnsafeRunes(n.Subnet), mark)
	}
	for _, l := range v.Unidentified {
		fmt.Fprintf(c.out, "    %s (not identified, on %s)\n", stripUnsafeRunes(l.Subnet), stripUnsafeRunes(l.Card))
	}
	block := "off: any machine that reaches this one can open the sign-in page"
	if v.Block {
		block = "on: only machines of a trusted network this one is on are served"
	}
	fmt.Fprintf(c.out, "  Blocking: %s\n", block)
	if s := servedSentence(v.Served); s != "" {
		fmt.Fprintf(c.out, "    %s\n", s)
	}
	if len(v.Networks) == 0 {
		fmt.Fprintln(c.out, "  Trusted networks: none")
	} else {
		fmt.Fprintln(c.out, "  Trusted networks:")
		tw := tabwriter.NewWriter(c.out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "    ID\tSUBNET\tADDED\tNOW")
		for _, n := range v.Networks {
			now := ""
			if n.InUse {
				now = "in use"
			}
			fmt.Fprintf(tw, "    %s\t%s\t%s\t%s\n", stripUnsafeRunes(n.ID), stripUnsafeRunes(n.Subnet), n.AddedAt.Local().Format("2006-01-02 15:04"), now)
		}
		tw.Flush()
	}
	fmt.Fprintln(c.out)
	if v.FileUnusable {
		c.warnf("%s", c.lanFileUnusable())
	}
	if v.State == string(lanUnknown) {
		cmd := "termote network trust"
		if v.LANNetworkRef != nil {
			cmd += " " + stripUnsafeRunes(v.ID)
		}
		c.infof("Trust it with: %s", cmd)
	}
}

// servedSentence says which machines can connect while blocking is on; "" when
// the server names no subnet (blocking off, none served, an older server).
func servedSentence(subnets []string) string {
	if len(subnets) == 0 {
		return ""
	}
	return fmt.Sprintf("Only machines in %s can connect over the LAN", stripUnsafeRunes(strings.Join(subnets, ", ")))
}

// sayServed prints servedSentence, when there is one.
func (c *cli) sayServed(subnets []string) {
	if s := servedSentence(subnets); s != "" {
		c.infof("%s", s)
	}
}

// networkTrust trusts the networks id stands for, as termote network showed
// them: when the machine is on others by now, the server refuses. Without an
// id, those it is on now.
func (c *cli) networkTrust(id string) error {
	if b, err := hex.DecodeString(id); id != "" && (err != nil || len(b) != 16) {
		return usageError("%q is not the id termote network shows to trust this network", id)
	}
	port := c.networkPort()
	v, err := c.networkCall(port, http.MethodGet, "", nil, networkCallWait)
	if err != nil {
		return err
	}
	switch {
	case v.State == string(lanTrusted):
		c.infof("This network is trusted already")
		c.sayServed(v.Served)
		return nil
	case v.State == "checking":
		return errors.New("the server is still looking at the network; try again in a few seconds")
	case v.State == string(lanOffline):
		return errors.New("this machine is on no network")
	case v.LANNetworkRef == nil:
		return errors.New("unexpected answer from the server: no network to trust")
	}
	v, err = c.networkCall(port, http.MethodPost, "/trust", map[string]string{"id": cmp.Or(id, v.ID)}, networkCallWait)
	if err != nil {
		return err
	}
	var subnets []string
	for _, n := range v.Current {
		if n.Trusted {
			subnets = append(subnets, stripUnsafeRunes(n.Subnet))
		}
	}
	c.infof("Trusted: %s", strings.Join(subnets, ", "))
	c.sayServed(v.Served)
	return nil
}

func (c *cli) networkForget(id string) error {
	if !machineIDRe.MatchString(id) {
		return usageError("%q is not the id of a trusted network (list them: termote network)", id)
	}
	if _, err := c.networkCall(c.networkPort(), http.MethodDelete, "/trusted/"+id, nil, networkCallWait); err != nil {
		return err
	}
	c.infof("Forgotten: %s", id)
	return nil
}

func (c *cli) networkBlock(on bool) error {
	v, err := c.networkCall(c.networkPort(), http.MethodPost, "/block", map[string]bool{"enabled": on}, networkCallWait)
	if err != nil {
		return err
	}
	if !on {
		c.infof("Blocking is off")
		return nil
	}
	c.infof("Blocking is on: only machines of a trusted network this one is on are served (not a VPN's, a container's or another VLAN's)")
	c.sayServed(v.Served)
	if v.State != string(lanTrusted) {
		c.warnf("This machine is %s, so no other machine is served now", lanState(v.State).sentence())
	}
	return nil
}

// networkStatusLines prints what termote status says of the network, only
// when there is something to act on.
func (c *cli) networkStatusLines(port int) {
	v, err := c.networkCall(port, http.MethodGet, "", nil, 2*time.Second)
	var ne *networkError
	switch {
	case errors.As(err, &ne) && ne.code == errLANUnsupported.code:
		if ne.block {
			c.warnf("%s", blockNoEffect)
		}
		if ne.fileUnusable {
			c.warnf("%s", c.lanFileUnusable())
		}
		return
	case err != nil:
		return
	}
	if v.State == string(lanUnknown) || v.State == string(lanUnidentified) {
		blocked := "other machines can connect"
		if v.Block {
			blocked = "other machines are refused"
		}
		fmt.Fprintf(c.out, "  Network: %s; %s (see: termote network)\n", lanState(v.State).sentence(), blocked)
	}
	if v.FileUnusable {
		c.warnf("%s", c.lanFileUnusable())
	}
}

// trustNetworkNow trusts the networks this machine is on, for a start or
// restart whose --lan the user typed. The server is stopped meanwhile: a
// failure only warns.
func (c *cli) trustNetworkNow(cmd string) {
	const later = "Termote will warn about it; once it runs, trust it with: termote network trust"
	r := newLANReader(c.lanSystem()).read(context.Background(), false)
	switch {
	case r.Unsupported:
		return
	case len(r.Networks) == 0 && len(r.Unidentified) == 0 && !r.Failed:
		return
	case len(r.Networks) == 0:
		c.warnf("This network could not be identified, so it is not trusted. %s", later)
		return
	}
	added, err := trustLANNetworks(c.lanNetworksFile(), r.Networks)
	if err != nil {
		c.warnf("Could not trust this network: %v. %s", err, later)
		return
	}
	var subnets []string
	for _, n := range r.Networks {
		subnets = append(subnets, n.Subnet.String())
	}
	c.infof("This network is trusted for LAN access (%s); see: termote network", strings.Join(subnets, ", "))
	if s, err := readLANFile(c.lanNetworksFile()); err == nil {
		c.sayServed(lanStatus{reading: r, saved: s, state: concludeLAN(r, s.trusts)}.served())
	}
	if slices.ContainsFunc(r.Unidentified, func(l lanLink) bool { return l.Gateway.IsValid() }) {
		c.warnf("This machine is on another network too, which could not be identified and is not trusted. %s", later)
	}
	for _, id := range added {
		c.auditToServerLog(auditLine("lan_network_trusted", "network", id, "command", cmd))
	}
}

// holdLANGuard is lanGuardDowngrade right before the switch to target, with
// the lock the running server writes the file under: blocking turned on while
// the release was downloaded is seen, and none is turned on, and said to be,
// until release is called, once target runs. The config is read again too.
func (c *cli) holdLANGuard(target string) (release func(), err error) {
	if compareVersions(target, firstLANGuardVersion) >= 0 {
		return func() {}, nil
	}
	path := c.lanNetworksFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	unlock, err := lockStateFile(path+".lock", 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("cannot lock the trusted networks: %w", err)
	}
	saved, _ := c.loadConfig()
	if err := c.lanGuardDowngrade(saved, target); err != nil {
		unlock()
		return nil, err
	}
	return sync.OnceFunc(unlock), nil
}

// lanSystem reads this machine's networks; tests replace it.
func (c *cli) lanSystem() lanSystem {
	if c.lanSys != nil {
		return c.lanSys()
	}
	return platformLAN()
}

// firstLANGuardVersion is the first release that blocks other machines on a
// network not trusted. An older one ignores it.
const firstLANGuardVersion = "2.52.0"

// lanGuardDowngrade refuses an update to target, older than
// firstLANGuardVersion, while LAN access is on with blocking: that version
// would serve every network again.
func (c *cli) lanGuardDowngrade(saved *savedConfig, target string) error {
	if saved == nil || !saved.LAN || compareVersions(target, firstLANGuardVersion) >= 0 {
		return nil
	}
	if s, _ := readLANFile(c.lanNetworksFile()); !s.Block {
		return nil
	}
	return fmt.Errorf("v%s does not know the blocking of other machines on networks that are not trusted, which is on, and would serve them; turn it off first (termote network block off) or LAN access (termote restart --lan=false), or update to v%s or later", target, firstLANGuardVersion)
}
