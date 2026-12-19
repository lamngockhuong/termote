package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	// A schedule names an IANA time zone; a Windows host has no zone
	// database of its own for time.LoadLocation to read.
	_ "time/tzdata"
)

// A schedule's cron expression (schedule_store.go): the five fields minute,
// hour, day of month, month and day of week, each `*`, a number, a range
// `a-b`, a step `*/n`, `a-b/n` or `a/n`, or a list of those separated by
// commas; months and days of week also by their English three-letter
// names, Sunday as 0 or 7. As in cron, when both the day of month and the
// day of week are restricted, a day matching either one is due; when
// either starts with `*` (a step `*/n` too), a day must match both. @hourly,
// @daily (@midnight), @weekly, @monthly and @yearly (@annually) stand for
// their usual expressions. Times are wall-clock times of the schedule's
// time zone. As in cron, a time the clock skips when daylight saving time
// starts (02:30 on the day it jumps from 02:00 to 03:00) runs right after
// the jump, at 03:00, never before the time set; every skipped time of
// that day runs once there, with a time due at 03:00 itself. A time the
// clock passes twice when it ends runs once, at the instant time.Date
// picks.

// cronExpr is a parsed expression: the values each field allows.
type cronExpr struct {
	minute, hour, dom, month, dow [64]bool
	// domAny, dowAny: the field is `*` (or a step over all of it).
	domAny, dowAny bool
}

// maxCronExpr bounds an expression's length.
const maxCronExpr = 200

// cronSearchDays bounds how far ahead next looks: Feb 29 on a given day of
// the week comes around within 28 years.
const cronSearchDays = 366 * 29

var cronMacros = map[string]string{
	"@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *", "@monthly": "0 0 1 * *",
	"@weekly": "0 0 * * 0", "@daily": "0 0 * * *", "@midnight": "0 0 * * *", "@hourly": "0 * * * *",
}

var (
	cronMonths = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
	cronDays   = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
)

type cronField struct {
	name     string
	min, max int
	// names: the field's names, the first one standing for min
	names []string
}

var cronFields = [5]cronField{
	{"minute", 0, 59, nil},
	{"hour", 0, 23, nil},
	{"day of month", 1, 31, nil},
	{"month", 1, 12, cronMonths},
	// 7 is Sunday too, folded to 0
	{"day of week", 0, 7, cronDays},
}

// parseCron parses s, or says what is wrong with it.
func parseCron(s string) (*cronExpr, error) {
	s = strings.TrimSpace(s)
	if len(s) > maxCronExpr {
		return nil, errors.New("the cron expression is too long")
	}
	if m, ok := cronMacros[strings.ToLower(s)]; ok {
		s = m
	}
	parts := strings.Fields(s)
	if len(parts) != 5 {
		return nil, errors.New("a cron expression has 5 fields: minute hour day-of-month month day-of-week")
	}
	var e cronExpr
	sets := [5]*[64]bool{&e.minute, &e.hour, &e.dom, &e.month, &e.dow}
	for i, p := range parts {
		all, err := parseCronField(p, cronFields[i], sets[i])
		if err != nil {
			return nil, err
		}
		switch i {
		case 2:
			e.domAny = all
		case 4:
			e.dowAny = all
		}
	}
	if e.dow[7] {
		e.dow[0], e.dow[7] = true, false
	}
	return &e, nil
}

// parseCronField sets the values field part allows into set, and says
// whether it starts with `*` (the field is not restricted).
func parseCronField(part string, f cronField, set *[64]bool) (bool, error) {
	all := strings.HasPrefix(part, "*")
	for _, item := range strings.Split(part, ",") {
		rng, stepText, stepped := strings.Cut(item, "/")
		step := 1
		if stepped {
			n, err := strconv.Atoi(stepText)
			if err != nil || n < 1 || n > f.max {
				return false, fmt.Errorf("the %s field has a step that is not a number from 1 to %d: %q", f.name, f.max, item)
			}
			step = n
		}
		lo, hi := f.min, f.max
		switch {
		case rng == "*":
			if f.max == 7 {
				hi = 6
			}
		case strings.Contains(rng, "-"):
			a, b, _ := strings.Cut(rng, "-")
			var err error
			if lo, err = cronValue(a, f); err != nil {
				return false, err
			}
			if hi, err = cronValue(b, f); err != nil {
				return false, err
			}
			if lo > hi {
				return false, fmt.Errorf("the %s field has a range that runs backwards: %q", f.name, item)
			}
		default:
			v, err := cronValue(rng, f)
			if err != nil {
				return false, err
			}
			lo = v
			if stepped {
				hi = f.max
				if f.max == 7 {
					// Day of week runs to Saturday: 7, Sunday again,
					// would add a day `1/2` never meant, and `7/2`
					// starts from Sunday as `0/2` does.
					hi = 6
					if lo == 7 {
						lo = 0
					}
				}
			} else {
				hi = v
			}
		}
		for v := lo; v <= hi; v += step {
			set[v] = true
		}
	}
	return all, nil
}

func cronValue(s string, f cronField) (int, error) {
	for i, n := range f.names {
		if strings.EqualFold(s, n) {
			return f.min + i, nil
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < f.min || n > f.max {
		return 0, fmt.Errorf("the %s field takes %d to %d: %q", f.name, f.min, f.max, s)
	}
	return n, nil
}

// dayDue: a day of this date is due.
func (e *cronExpr) dayDue(t time.Time) bool {
	if !e.month[int(t.Month())] {
		return false
	}
	// Vixie cron: when either field starts with `*` (`*/2` too), a day
	// must match both; only two restricted fields mean either one.
	dom, dow := e.dom[t.Day()], e.dow[int(t.Weekday())]
	if e.domAny || e.dowAny {
		return dom && dow
	}
	return dom || dow
}

// next is the first time after `after` the expression is due, in loc, and
// false when none comes within cronSearchDays (Feb 30).
func (e *cronExpr) next(after time.Time, loc *time.Location) (time.Time, bool) {
	w := after.In(loc)
	day := time.Date(w.Year(), w.Month(), w.Day(), 12, 0, 0, 0, loc)
	for i := 0; i < cronSearchDays; i++ {
		d := day.AddDate(0, 0, i)
		if !e.dayDue(d) {
			continue
		}
		// The day's due times, made with time.Date: one that a daylight
		// saving change moves (by an hour at most) may come before an
		// earlier wall time, so the earliest after `after` is kept among
		// the wall times up to two hours past the first one found.
		var best time.Time
		bestWall, startH := -1, 0
		if i == 0 {
			startH = max(0, w.Hour()-2)
		}
		for h := startH; h < 24; h++ {
			if !e.hour[h] {
				continue
			}
			if bestWall >= 0 && h*60 > bestWall+120 {
				break
			}
			for m := 0; m < 60; m++ {
				if !e.minute[m] {
					continue
				}
				t := cronWallTime(d, h, m, loc)
				if t.After(after) && (best.IsZero() || t.Before(best)) {
					best = t
					if bestWall < 0 {
						bestWall = h*60 + m
					}
				}
			}
		}
		if !best.IsZero() {
			return best, true
		}
	}
	return time.Time{}, false
}

// cronWallTime is wall time h:m of day d in loc. One the clock skips is
// the instant the clock jumps, never before the time set: time.Date gives
// either an instant before the jump for it (02:30 as 01:30 standard time,
// New York) or one after (03:30 summer time, Berlin), so the end of the
// former's offset span, or the start of the latter's, is taken instead.
func cronWallTime(d time.Time, h, m int, loc *time.Location) time.Time {
	t := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, loc)
	if t.Hour() == h && t.Minute() == m && t.Day() == d.Day() {
		return t
	}
	got := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
	want := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, time.UTC)
	start, end := t.ZoneBounds()
	if got.Before(want) {
		if end.After(t) {
			return end
		}
	} else if !start.IsZero() && !start.After(t) {
		return start
	}
	return t
}

// nextN is the next n due times after `after`.
func (e *cronExpr) nextN(after time.Time, loc *time.Location, n int) []time.Time {
	var out []time.Time
	for len(out) < n {
		t, ok := e.next(after, loc)
		if !ok {
			break
		}
		out = append(out, t)
		after = t
	}
	return out
}

// loadScheduleZone is name's location: an IANA name, never "Local" (the
// server's own zone, which the user does not see) nor "".
func loadScheduleZone(name string) (*time.Location, error) {
	if name == "" || name == "Local" || len(name) > 64 {
		return nil, errors.New("the time zone is an IANA name, such as Asia/Ho_Chi_Minh or UTC")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("unknown time zone: " + name)
	}
	return loc, nil
}
