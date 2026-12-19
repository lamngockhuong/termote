package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseCronRefuses(t *testing.T) {
	for _, s := range []string{
		"", "* * * *", "* * * * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "* * 32 * *",
		"* * * 13 *", "* * * * 8", "*/0 * * * *", "5-1 * * * *", "a * * * *", "1,,2 * * * *",
		"* * * foo *", "*/61 * * * *", "@reboot", strings.Repeat("1,", 120) + "1 * * * *",
	} {
		if _, err := parseCron(s); err == nil {
			t.Errorf("%q parsed", s)
		}
	}
}

func TestCronNext(t *testing.T) {
	utc := time.UTC
	at := func(s string) time.Time {
		t.Helper()
		v, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ expr, after, want string }{
		{"* * * * *", "2026-12-19 03:15", "2026-12-19 03:16"},
		{"0 3 * * *", "2026-12-19 03:00", "2026-12-20 03:00"},
		{"0 3 * * *", "2026-12-19 02:59", "2026-12-19 03:00"},
		{"*/15 * * * *", "2026-12-19 03:16", "2026-12-19 03:30"},
		{"5-10/5 1 * * *", "2026-12-19 01:05", "2026-12-19 01:10"},
		{"30/15 * * * *", "2026-12-19 01:46", "2026-12-19 02:30"},
		{"0 9 * * mon-fri", "2026-12-19 10:00", "2026-12-21 09:00"}, // a Saturday
		{"0 9 * * 7", "2026-12-19 10:00", "2026-12-20 09:00"},       // Sunday as 7
		{"0 0 1 jan *", "2026-12-19 10:00", "2027-01-01 00:00"},
		{"0 0 29 2 *", "2026-03-01 00:00", "2028-02-29 00:00"},
		// Both days restricted: either one
		{"0 0 1 * 1", "2026-12-19 00:00", "2026-12-21 00:00"},
		{"0 0 25 * 0", "2026-12-21 00:00", "2026-12-25 00:00"},
		// A field starting with * (a step too): both
		{"0 9 */2 * 1-5", "2026-12-19 10:00", "2026-12-21 09:00"},
		{"0 9 */2 * 1-5", "2026-12-21 10:00", "2026-12-23 09:00"},
		{"0 9 1-10 * */2", "2026-12-19 10:00", "2027-01-02 09:00"},
		// a/n of day of week stops at Saturday, never Sunday as 7
		{"0 9 * * 1/2", "2026-12-25 10:00", "2026-12-28 09:00"},
		{"0 9 * * 7/2", "2026-12-25 10:00", "2026-12-26 09:00"},
		{"0 9 * * 5-7", "2026-12-26 10:00", "2026-12-27 09:00"},
		{"@daily", "2026-12-19 10:00", "2026-12-20 00:00"},
		{"@HOURLY", "2026-12-19 10:00", "2026-12-19 11:00"},
		{"0,30 8,20 * * *", "2026-12-19 08:30", "2026-12-19 20:00"},
	} {
		e, err := parseCron(c.expr)
		if err != nil {
			t.Fatalf("%q: %v", c.expr, err)
		}
		got, ok := e.next(at(c.after), utc)
		if !ok || !got.Equal(at(c.want)) {
			t.Errorf("%q after %s = %s %v, want %s", c.expr, c.after, got, ok, c.want)
		}
	}
	e, _ := parseCron("0 0 30 2 *")
	if got, ok := e.next(at("2026-01-01 00:00"), utc); ok {
		t.Errorf("Feb 30 = %s", got)
	}
	e, _ = parseCron("0 * * * *")
	if n := e.nextN(at("2026-12-19 10:00"), utc, 5); len(n) != 5 || !n[4].Equal(at("2026-12-19 15:00")) {
		t.Errorf("nextN = %v", n)
	}
}

// Daylight saving time follows time.Date: a skipped time runs at the time
// it normalises to, a repeated one once.
func TestCronNextDST(t *testing.T) {
	ny, err := loadScheduleZone("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	jump := time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC) // 03:00 EDT
	// 2026-03-08: 02:00 EST jumps to 03:00 EDT. 02:30 runs right after the
	// jump, never at 01:30 standard time, before the time set
	e, _ := parseCron("30 2 * * *")
	got, ok := e.next(time.Date(2026, 3, 8, 0, 0, 0, 0, ny), ny)
	if !ok || !got.Equal(jump) {
		t.Errorf("spring forward = %s", got)
	}
	if w := got.In(ny); w.Hour() != 3 || w.Minute() != 0 {
		t.Errorf("wall time %s", w)
	}
	next, _ := e.next(got, ny)
	if want := time.Date(2026, 3, 9, 2, 30, 0, 0, ny); !next.Equal(want) {
		t.Errorf("the day after = %s", next)
	}
	// A previous run just before the jump does not hold it back
	if got, _ := e.next(jump.Add(-time.Second), ny); !got.Equal(jump) {
		t.Errorf("from just before = %s", got)
	}
	// Every skipped time of the day, and one due at 03:00 too, runs once
	for _, expr := range []string{"*/15 2 * * *", "0 2,3 * * *", "0,30 2-3 * * *"} {
		e, _ = parseCron(expr)
		day := e.nextN(time.Date(2026, 3, 8, 0, 0, 0, 0, ny), ny, 6)
		at := 0
		for _, t2 := range day {
			if t2.Equal(jump) {
				at++
			}
			if t2.In(ny).Day() == 8 && t2.Before(jump) {
				t.Errorf("%q: %s before the jump", expr, t2)
			}
		}
		if at != 1 {
			t.Errorf("%q: %d runs at the jump: %v", expr, at, day)
		}
	}
	// 2026-11-01: 02:00 EDT falls back to 01:00 EST; 01:30 comes twice and
	// runs once, so does 01:00 of an hourly schedule
	e, _ = parseCron("30 1 * * *")
	first, _ := e.next(time.Date(2026, 11, 1, 0, 0, 0, 0, ny), ny)
	second, _ := e.next(first, ny)
	if w := first.In(ny); w.Day() != 1 || w.Hour() != 1 || w.Minute() != 30 || second.In(ny).Day() != 2 {
		t.Errorf("fall back = %s then %s", first, second)
	}
	e, _ = parseCron("0 * * * *")
	ones := 0
	for _, t2 := range e.nextN(time.Date(2026, 11, 1, 0, 0, 0, 0, ny), ny, 26) {
		if w := t2.In(ny); w.Day() == 1 && w.Hour() == 1 {
			ones++
		}
	}
	if ones != 1 {
		t.Errorf("01:00 ran %d times", ones)
	}
	// Every 30 minutes across the jump: no time twice, none before another
	e, _ = parseCron("*/30 * * * *")
	times := e.nextN(time.Date(2026, 3, 8, 0, 0, 0, 0, ny), ny, 8)
	for i := 1; i < len(times); i++ {
		if !times[i].After(times[i-1]) {
			t.Errorf("not increasing: %v", times)
		}
	}
}

// time.Date moves a skipped wall time to the new offset in some zones
// (Berlin: 02:30 as 03:30 summer time) and to the old one in others (New
// York): either way the run comes at the jump, not months later
func TestCronNextDSTZones(t *testing.T) {
	for _, c := range []struct {
		zone, expr string
		from, want time.Time
	}{
		// 2026-03-29: 02:00 CET jumps to 03:00 CEST
		{"Europe/Berlin", "30 2 * * *", time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)},
		{"Europe/Berlin", "*/15 2 * * *", time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)},
		// 2026-10-04: 02:00 jumps to 02:30 (+10:30 to +11)
		{"Australia/Lord_Howe", "15 2 * * *", time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC), time.Date(2026, 10, 3, 15, 30, 0, 0, time.UTC)},
	} {
		loc, err := loadScheduleZone(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		e, err := parseCron(c.expr)
		if err != nil {
			t.Fatal(err)
		}
		runs := e.nextN(c.from, loc, 2)
		if len(runs) != 2 || !runs[0].Equal(c.want) {
			t.Errorf("%s %q = %v, want %s", c.zone, c.expr, runs, c.want)
			continue
		}
		// Once, and the next day as set
		if d := runs[1].Sub(runs[0]); d < 20*time.Hour || d > 26*time.Hour {
			t.Errorf("%s %q: then %s", c.zone, c.expr, runs[1])
		}
	}
}

func TestLoadScheduleZone(t *testing.T) {
	for _, bad := range []string{"", "Local", "Nowhere/City", strings.Repeat("a", 65)} {
		if _, err := loadScheduleZone(bad); err == nil {
			t.Errorf("%q loaded", bad)
		}
	}
	for _, good := range []string{"UTC", "Asia/Ho_Chi_Minh", "Europe/Berlin"} {
		if _, err := loadScheduleZone(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
}
