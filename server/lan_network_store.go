package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// The networks the user trusts for --lan are kept in lan-networks.json beside
// the config, 0600, with whether connections from other machines are refused
// on any other one (block, off by default). Both the server and the CLI
// (start --lan) write it. A file that cannot be used trusts nothing and counts
// as block on, so a damaged one never turns the blocking off unnoticed.

// maxLANNetworks bounds the trusted networks.
const maxLANNetworks = 64

// trustedLAN is a network the user trusts. ID is random: one made from the
// MAC could be searched backwards.
type trustedLAN struct {
	ID      string       `json:"id"`
	Gateway netip.Addr   `json:"gateway"`
	MAC     string       `json:"mac"`
	Subnet  netip.Prefix `json:"subnet"`
	AddedAt time.Time    `json:"addedAt"`
}

func (t trustedLAN) matches(n lanNetwork) bool {
	return t.Gateway == n.Gateway && t.MAC == n.MAC && t.Subnet == n.Subnet
}

// lanFile is lan-networks.json.
type lanFile struct {
	Block    bool         `json:"block"`
	Networks []trustedLAN `json:"networks"`
}

// lanSaved is lanFile as read; Corrupt: the file is there but cannot be used
// (Block is true then).
type lanSaved struct {
	lanFile
	Corrupt bool
}

func (s lanSaved) trusts(n lanNetwork) bool {
	return slices.ContainsFunc(s.Networks, func(t trustedLAN) bool { return t.matches(n) })
}

func (s lanSaved) equal(o lanSaved) bool {
	return s.Corrupt == o.Corrupt && s.Block == o.Block && slices.EqualFunc(s.Networks, o.Networks, func(a, b trustedLAN) bool {
		return a.ID == b.ID && a.matches(lanNetwork{Gateway: b.Gateway, MAC: b.MAC, Subnet: b.Subnet})
	})
}

func (c *cli) lanNetworksFile() string { return filepath.Join(c.configDir(), "lan-networks.json") }

var (
	errLANNetworksFull   = &codedError{code: "lan_networks_full", msg: fmt.Sprintf("%d networks are trusted already; forget one first", maxLANNetworks), status: 409}
	errUnknownLANNetwork = &codedError{code: "unknown_network", msg: "no trusted network has this id", status: 404}
)

// errLANFileUnread: the file is there but could not be read, which may pass (a
// lock, no descriptor left); any other error of readLANFile is about its
// content.
var errLANFileUnread = errors.New("cannot be read")

// readLANFile reads the file at path; none is an empty one.
func readLANFile(path string) (lanSaved, error) {
	b, err := readStateFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return lanSaved{}, nil
	}
	corrupt := lanSaved{lanFile: lanFile{Block: true}, Corrupt: true}
	if err != nil {
		return corrupt, fmt.Errorf("%w: %v", errLANFileUnread, err)
	}
	var f lanFile
	if err := json.Unmarshal(b, &f); err != nil {
		// Not the decoder's words: they can quote the file.
		return corrupt, errors.New("not the JSON Termote writes")
	}
	if err := f.check(); err != nil {
		return corrupt, err
	}
	return lanSaved{lanFile: f}, nil
}

func (f lanFile) check() error {
	if len(f.Networks) > maxLANNetworks {
		return fmt.Errorf("more than %d networks", maxLANNetworks)
	}
	seen := map[string]bool{}
	for i, n := range f.Networks {
		hw, err := net.ParseMAC(n.MAC)
		if err != nil || lanMAC(hw) != n.MAC || !machineIDRe.MatchString(n.ID) || seen[n.ID] ||
			!n.Gateway.Is4() || !n.Subnet.Addr().Is4() || n.Subnet != n.Subnet.Masked() {
			return fmt.Errorf("network %d is not one Termote writes", i+1)
		}
		seen[n.ID] = true
	}
	return nil
}

const (
	// lanFileTries and lanFileRetry are how often, and how far apart, a file
	// that could not be read is tried again before it is replaced.
	lanFileTries = 5
	lanFileRetry = 100 * time.Millisecond
	// lanFileGrace is how long the server goes on with what it last read of a
	// file it cannot read any more.
	lanFileGrace = 30 * time.Second
)

// changeLANFile applies change to the file at path under its lock. A file
// that cannot be used is kept beside the new one, never lost.
func changeLANFile(path string, change func(*lanFile) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	unlock, err := lockStateFile(path+".lock", 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := readLANFile(path)
	for try := 0; errors.Is(err, errLANFileUnread) && try < lanFileTries; try++ {
		time.Sleep(lanFileRetry)
		s, err = readLANFile(path)
	}
	if s.Corrupt {
		// What was in it is unknown; blocking stays on unless change turns
		// it off.
		s.lanFile = lanFile{Block: true}
	}
	f := lanFile{Block: s.Block, Networks: slices.Clone(s.Networks)}
	if f.Networks == nil {
		f.Networks = []trustedLAN{}
	}
	if err := change(&f); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	undo := func() {}
	if s.Corrupt {
		if undo, err = keepLANFile(path); err != nil {
			return err
		}
	}
	if err := writeLANFile("LAN networks", filepath.Dir(path), "lan-networks", path, append(b, '\n'), true); err != nil {
		undo()
		return err
	}
	return nil
}

// Tests make these fail.
var (
	writeLANFile = writeStateFile
	linkLANFile  = os.Link
)

// keepLANFile keeps the file at path, which cannot be used, under a second
// name: a link, or a copy where the file system has none. It never moves it, so
// that it goes on counting as blocking on until the new one replaces it. undo
// takes the second name back, for a new one that could not be written.
func keepLANFile(path string) (undo func(), err error) {
	kept := path + ".corrupt-" + time.Now().UTC().Format("20060102T150405.000Z")
	if linkLANFile(path, kept) != nil {
		b, err := readStateFile(path)
		if err == nil {
			err = writeStateFile("LAN networks", filepath.Dir(path), "lan-networks", kept, b, true)
		}
		if err != nil {
			return nil, fmt.Errorf("cannot keep a copy of %s, which cannot be used; move it away by hand: %w", filepath.Base(path), err)
		}
	}
	return func() { os.Remove(kept) }, nil
}

// trustLANNetworks adds nets to the file at path and returns the ids of those
// it did not hold.
func trustLANNetworks(path string, nets []lanNetwork) (added []string, err error) {
	err = changeLANFile(path, func(f *lanFile) error {
		added = nil
		for _, n := range nets {
			if (lanSaved{lanFile: *f}).trusts(n) {
				continue
			}
			if len(f.Networks) >= maxLANNetworks {
				return errLANNetworksFull
			}
			id, err := newMachineID()
			if err != nil {
				return err
			}
			f.Networks = append(f.Networks, trustedLAN{ID: id, Gateway: n.Gateway, MAC: n.MAC, Subnet: n.Subnet, AddedAt: time.Now().UTC().Truncate(time.Second)})
			added = append(added, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return added, nil
}

// lanStore is the server's view of the file, read again when it changed.
type lanStore struct {
	path string

	mu     sync.Mutex
	loaded bool
	info   os.FileInfo // nil: no file
	saved  lanSaved
	// unread is since when the file cannot be read; zero while it can.
	unread time.Time
}

// load returns the file's content, and logs once when it cannot be used. One
// that cannot be read is read again at the next load; meanwhile what it held
// before counts, for lanFileGrace.
func (s *lanStore) load() lanSaved {
	s.mu.Lock()
	defer s.mu.Unlock()
	info, _ := os.Lstat(s.path)
	if s.loaded && s.unread.IsZero() && sameFileState(s.info, info) {
		return s.saved
	}
	wasCorrupt := s.saved.Corrupt
	saved, err := readLANFile(s.path)
	unread := errors.Is(err, errLANFileUnread)
	switch {
	case !unread:
		s.unread = time.Time{}
	case s.unread.IsZero():
		s.unread = time.Now()
	}
	if unread && s.loaded && !wasCorrupt && time.Since(s.unread) < lanFileGrace {
		return s.saved
	}
	if err != nil && !wasCorrupt {
		log.Printf("LAN networks: %s cannot be used, so no network is trusted and blocking counts as on: %v. Repair it with: %s", s.path, err, lanRepairCommands)
	}
	s.loaded, s.info, s.saved = !unread, info, saved
	return saved
}

// lanRepairCommands are the commands that write a file that cannot be used
// anew.
const lanRepairCommands = "termote network trust, or termote network block off"

func sameFileState(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() && a.ModTime().Equal(b.ModTime())
}
