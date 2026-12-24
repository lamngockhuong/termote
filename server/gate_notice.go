package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

// When the disk is overloaded and most of the traffic comes from one worktree,
// the watcher leaves a notice for it, and the next gate started there says so
// once: the agent working in it is the one that can do something about it.

const (
	gateNoticeVersion = 1
	gateNoticeAgain   = 5 * time.Minute  // before a notice of the same weight
	gateNoticeOld     = 10 * time.Minute // when a notice is no longer said
	// A worktree is named from this share of all traffic seen, and this much a
	// second: a busy disk is not the doing of a program that writes little.
	gateNoticeShare = 0.25
	gateNoticeBps   = 1 << 20
)

// gateNotice holds no path and no text of its own: the words are made by the
// gate that says it.
type gateNotice struct {
	V       int         `json:"v"`
	At      time.Time   `json:"at"`
	Level   gateVerdict `json:"level"`
	Program string      `json:"program"`
	Bps     float64     `json:"bps"`
}

var gateNoticeFile = regexp.MustCompile(`^notice-[0-9a-f]{32}\.json$`)

// noticeFile is worktree's. Following its links may hang on a dead disk.
func (d gateDir) noticeFile(ctx context.Context, worktree string) (string, error) {
	path, err := gateTry(ctx, machineLooks, "links of "+worktree, func() (string, error) { return foldGatePath(worktree), nil })
	if err != nil {
		return "", fmt.Errorf("the worktree of a busy program: %w", err)
	}
	sum := sha256.Sum256([]byte(path))
	return filepath.Join(string(d), "notice-"+hex.EncodeToString(sum[:16])+".json"), nil
}

// gateNotices remembers the last notice written for each worktree.
type gateNotices map[string]gateNotice

// update writes the notices a reading calls for.
func (n gateNotices) update(ctx context.Context, d gateDir, res gateResult, r gateReading, now time.Time) error {
	for file, x := range n {
		if now.Sub(x.At) >= gateNoticeAgain {
			delete(n, file)
		}
	}
	d.sweepNotices(now)
	level := diskLevel(res)
	// Without the disks' own figures, which also hold what other users' programs
	// do, a worktree's share of the traffic is not known.
	if level == gateGo || len(r.Disks) == 0 {
		return nil
	}
	var all, disks float64
	for _, x := range r.Disks {
		disks += x.ReadBps + x.WriteBps
	}
	by, top := map[string]float64{}, map[string]string{}
	for _, p := range r.IO {
		all += p.total()
		if p.Worktree != "" {
			by[p.Worktree] += p.total()
			if top[p.Worktree] == "" { // the first is the busiest
				top[p.Worktree] = p.Name
			}
		}
	}
	all = max(all, disks)
	var failed error
	for worktree, bps := range by {
		if bps < gateNoticeBps || bps < all*gateNoticeShare {
			continue
		}
		file, err := d.noticeFile(ctx, worktree)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if last, ok := n[file]; ok && gateSeverity[level] <= gateSeverity[last.Level] {
			continue
		}
		x := gateNotice{V: gateNoticeVersion, At: now, Level: level, Program: top[worktree], Bps: bps}
		if err := d.writeJSON(file, x); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		n[file] = x
	}
	return failed
}

// diskLevel is how heavy the disk's load is in res.
func diskLevel(res gateResult) gateVerdict {
	level := gateGo
	for _, r := range res.Reasons {
		if slices.Contains([]string{loadDisk, loadLatency, loadPSIIO}, r.Kind) && gateSeverity[r.Level] > gateSeverity[level] {
			level = r.Level
		}
	}
	return level
}

func (d gateDir) sweepNotices(now time.Time) {
	files, _ := os.ReadDir(string(d))
	for _, f := range files {
		if !gateNoticeFile.MatchString(f.Name()) {
			continue
		}
		if fi, err := f.Info(); err == nil && now.Sub(fi.ModTime()) >= gateNoticeOld {
			os.Remove(filepath.Join(string(d), f.Name()))
		}
	}
}

// takeNotice returns the line for a gate started in worktree, "" when there is
// none. Of several gates started at once the one that removes it says it.
func (d gateDir) takeNotice(ctx context.Context, worktree string, now time.Time) string {
	file, err := d.noticeFile(ctx, worktree)
	var n gateNotice
	if err != nil || !readGateJSON(file, &n) || os.Remove(file) != nil {
		return ""
	}
	age := now.Sub(n.At)
	if n.V != gateNoticeVersion || age < 0 || age >= gateNoticeOld {
		return ""
	}
	how := "busy"
	if n.Level == gateHold {
		how = "overloaded"
	}
	return fmt.Sprintf("%s ago the disk was %s, and programs of this directory's worktree read and wrote %s a second, most of it %s. Run heavy commands there one at a time",
		gateSeconds(age), how, gateBytesText(n.Bps), gateProgramName(n.Program))
}

// gateBytesText is a number of bytes for reading.
func gateBytesText(n float64) string { return gateSize(max(n, 0)).String() }
