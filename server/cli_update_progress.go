package main

import (
	"fmt"
	"io"
	"time"
)

// How far `termote update` is with its download, for whoever watches it: a
// person at a terminal sees one line redrawn in place, and the desktop app,
// which sets updateProgressEnv, reads whole lines of a fixed form
// (desktop/internal/core/update_progress.go keeps the same two constants).
// Any other output (a pipe, a file, an agent) gets nothing more than before.
const (
	// updateProgressEnv asks for the lines, with "1". An environment
	// variable, not a flag: a CLI that does not know it ignores it, where an
	// unknown flag would end its update.
	updateProgressEnv = "TERMOTE_UPDATE_PROGRESS"
	// updateProgressPrefix starts each line: then "download <done> <total>"
	// in bytes, or "end" once the download ended, however it did.
	updateProgressPrefix = "::termote-progress:: "
)

// updateProgressGap is the least time between two reports; a percentage is
// reported once, so a download makes about a hundred at most. A variable
// for tests.
var updateProgressGap = 250 * time.Millisecond

// downloadProgress counts the bytes written to it and shows them as they
// come.
type downloadProgress struct {
	done, total int64
	// percent is the last one shown (-1: none yet), at when.
	percent int64
	at      time.Time
	show    func(done, total, percent int64)
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	p.report()
	return len(b), nil
}

// report shows a new percentage, updateProgressGap after the last one; the
// whole download at once.
func (p *downloadProgress) report() {
	percent := p.done * 100 / p.total
	if percent == p.percent || p.done < p.total && time.Since(p.at) < updateProgressGap {
		return
	}
	p.percent, p.at = percent, time.Now()
	p.show(p.done, p.total, percent)
}

// watchDownload is where a download of total bytes is also written so that
// its progress shows, and what ends the showing. A size the server did not
// tell, or one over maxDownloadBytes, shows nothing: no percentage is made
// up.
func (c *cli) watchDownload(total int64) (io.Writer, func()) {
	if total <= 0 || total > maxDownloadBytes {
		return io.Discard, func() {}
	}
	p := &downloadProgress{total: total, percent: -1}
	var end func()
	switch {
	case c.outTTY:
		// Short and only growing, so a narrow terminal never wraps it and
		// nothing has to be erased.
		p.show = func(_, _, percent int64) {
			fmt.Fprintf(c.out, "\r%s %3d%%", c.paint(ansiGreen, "[INFO]"), percent)
		}
		end = func() { fmt.Fprintln(c.out) }
	case c.getenv(updateProgressEnv) == "1":
		p.show = func(done, total, _ int64) {
			fmt.Fprintf(c.out, "%sdownload %d %d\n", updateProgressPrefix, done, total)
		}
		end = func() { fmt.Fprintf(c.out, "%send\n", updateProgressPrefix) }
	default:
		return io.Discard, func() {}
	}
	p.report()
	return p, end
}
