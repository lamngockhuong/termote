package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// gateCachesAgain is how long the caches are not measured again: that reads a
// lot itself.
const gateCachesAgain = 30 * time.Minute

// gateCacheTeller is `termote gate watch --caches`: when a disk is almost full
// it measures the caches of build tools and tells what they take. It cleans
// none. Of the goroutine that runs the watcher.
type gateCacheTeller struct {
	measure func(context.Context) []gateCacheRow
	// say gets one line for a person, text the same in fixed words and numbers.
	say func(rows []gateCacheRow, text string)

	low  bool // a disk was almost full last time too
	last time.Time
	came chan []gateCacheRow // not nil while they are measured
}

// update tells what was measured since, and measures beside the watcher when a
// disk is almost full twice in a row and the machine has room for that.
func (t *gateCacheTeller) update(ctx context.Context, res gateResult, now time.Time) {
	if t.came != nil {
		select {
		case rows := <-t.came:
			t.came = nil
			t.say(rows, gateCachesText(rows))
		default:
		}
	}
	twice := t.low
	t.low = res.Verdict == gateClean
	if !t.low || !twice || t.came != nil || !t.last.IsZero() && now.Sub(t.last) < gateCachesAgain {
		return
	}
	came := make(chan []gateCacheRow, 1)
	t.last, t.came = now, came
	go func() { came <- t.measure(ctx) }()
}

// gateCachesText is what the caches take together. One whose size is not known
// makes the sum a lower bound.
func gateCachesText(rows []gateCacheRow) string {
	var sum uint64
	known, whole := false, true
	for _, r := range rows {
		if r.Size != nil {
			sum, known = sum+*r.Size, true
		}
		whole = whole && r.Size != nil && !r.AtLeast
	}
	switch {
	case len(rows) == 0:
		return "No cache of a known build tool was found."
	case !known:
		return "How much the build caches take is not known."
	}
	text := gateSize(sum).String()
	if !whole {
		text = "at least " + text
	}
	return fmt.Sprintf("Build caches take %s. See them: termote gate caches", text)
}

// cacheTeller prints the caches, and shows a notification when n is not nil.
func (c *cli) cacheTeller(n *gateNotifier) *gateCacheTeller {
	return &gateCacheTeller{
		measure: func(ctx context.Context) []gateCacheRow { return cacheRows(c.findCaches(ctx, gateCaches)) },
		say: func(rows []gateCacheRow, text string) {
			lines := []string{text}
			for _, r := range rows {
				lines = append(lines, "  "+cacheLine(r))
			}
			fmt.Fprintf(c.out, "%s  %s\n", time.Now().Format(time.TimeOnly), strings.Join(lines, "\n"))
			if n != nil {
				n.tell(text)
			}
		},
	}
}
