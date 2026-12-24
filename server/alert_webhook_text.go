package main

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// webhookMaxName bytes of a workspace, tab, pane, agent or machine name
	// go into a message; webhookMaxTitle runes of a job's title.
	webhookMaxName  = 64
	webhookMaxTitle = 120
)

// webhookMessage is one alert for the destination: the event's ids and
// kind, and the names read from the snapshot it came from. The names go to
// the destination only, never into a Web Push payload or the desktop feed.
type webhookMessage struct {
	Kind      string
	MachineID string
	GroupID   string
	TabID     string
	PaneID    string
	Machine   string
	Workspace string
	Tab       string
	Pane      string
	Agent     string
	// BlockKind: what a blocked agent waits for (permission, question,
	// auth, other), herdr-core only.
	BlockKind string
	JobID     string
	JobTitle  string
	// ScheduleID, ScheduleTitle: the schedule of a schedule_missed.
	ScheduleID    string
	ScheduleTitle string
	Worked        *int64
	// extra counts the alerts folded into this one while the destination
	// was busy.
	extra int
}

// eventNames are the names of an event's pane, read from the same snapshot
// as the event.
type eventNames struct {
	Workspace string
	Tab       string
	Pane      string
	Agent     string
	BlockKind string
}

// webhookName cleans a name for a message: no control or invisible runes,
// trimmed, at most webhookMaxName bytes.
func webhookName(s string) string {
	return capBytes(strings.TrimSpace(stripUnsafeRunes(s)), webhookMaxName)
}

// webhookTitle cleans a job's title: as webhookName, at most
// webhookMaxTitle runes.
func webhookTitle(s string) string {
	s = strings.TrimSpace(stripUnsafeRunes(s))
	if r := []rune(s); len(r) > webhookMaxTitle {
		s = string(r[:webhookMaxTitle])
	}
	return s
}

// webhookPriority orders the alerts that wait: a blocked agent first, then
// a job's, then a finished turn.
func webhookPriority(kind string) int {
	switch kind {
	case "blocked":
		return 3
	case "done":
		return 1
	}
	return 2
}

type webhookWords struct {
	needsYou, permission, question, finished, job, more, test string
	jobReview, jobCIFailed, jobMerged, jobPRReview            string
	jobDispatchFailed, jobCheck                               string
	schedule, scheduleMissed                                  string
	seconds, minutes                                          string
}

var webhookText = map[string]webhookWords{
	"en": {
		needsYou: "needs you", permission: "asks for permission", question: "has a question",
		finished: "finished its turn", job: "Job", more: "(+%d more alerts)",
		test:      "Termote: alerts reach this destination",
		jobReview: "ready for review", jobCIFailed: "checks failed", jobMerged: "pull requests merged",
		jobPRReview: "new review on a pull request", seconds: "%d s", minutes: "%d min",
		jobDispatchFailed: "Termote stopped starting it after failed starts",
		jobCheck:          "needs you: its check did not pass, or it stopped",
		schedule:          "Schedule", scheduleMissed: "a run did not start: run it or skip it in Termote",
	},
	"vi": {
		needsYou: "cần bạn", permission: "xin quyền", question: "có câu hỏi",
		finished: "đã xong lượt", job: "Việc", more: "(+%d cảnh báo khác)",
		test:      "Termote: gửi cảnh báo tới đây thành công",
		jobReview: "chờ bạn xem lại", jobCIFailed: "có check không đạt", jobMerged: "đã merge mọi pull request",
		jobPRReview: "pull request có review mới", seconds: "%d giây", minutes: "%d phút",
		jobDispatchFailed: "Termote thôi khởi động agent sau nhiều lần không thành công",
		jobCheck:          "cần bạn xem: chưa qua kiểm tra hoặc đã dừng",
		schedule:          "Lịch", scheduleMissed: "một lượt chưa chạy: chạy bù hoặc bỏ qua trong Termote",
	},
}

func webhookWordsFor(lang string) webhookWords {
	if w, ok := webhookText[lang]; ok {
		return w
	}
	return webhookText["en"]
}

// messageText is m's line in lang, each name passed through esc (the
// destination's escaping); nil m is the test message.
func messageText(m *webhookMessage, lang string, esc func(string) string) string {
	w := webhookWordsFor(lang)
	if m == nil {
		return w.test
	}
	var subject, what string
	if m.ScheduleID != "" {
		subject = w.schedule
		if m.ScheduleTitle != "" {
			subject += ` "` + esc(m.ScheduleTitle) + `"`
		}
		what = w.scheduleMissed
	} else if m.JobID != "" {
		subject = w.job
		if m.JobTitle != "" {
			subject += ` "` + esc(m.JobTitle) + `"`
		}
		switch m.Kind {
		case "job_ci_failed":
			what = w.jobCIFailed
		case "job_merged":
			what = w.jobMerged
		case "job_pr_review":
			what = w.jobPRReview
		case "job_dispatch_failed":
			what = w.jobDispatchFailed
		case "job_check":
			what = w.jobCheck
		default:
			what = w.jobReview
		}
	} else {
		pane := m.Pane
		if pane == "" {
			pane = m.Agent
		}
		var path []string
		for _, s := range []string{m.Workspace, m.Tab, pane} {
			if s != "" {
				path = append(path, esc(s))
			}
		}
		subject = strings.Join(path, " › ")
		switch {
		case m.Kind == "done":
			what = w.finished
			if m.Worked != nil {
				what += " (" + workedText(w, *m.Worked) + ")"
			}
		case m.BlockKind == "permission":
			what = w.permission
		case m.BlockKind == "question":
			what = w.question
		default:
			what = w.needsYou
		}
	}
	line := what
	switch {
	case m.Machine != "" && subject != "":
		line = esc(m.Machine) + " · " + subject + ": " + what
	case m.Machine != "":
		line = esc(m.Machine) + ": " + what
	case subject != "":
		line = subject + ": " + what
	}
	if m.extra > 0 {
		line += " " + fmt.Sprintf(w.more, m.extra)
	}
	return line
}

// workedText is a turn's length: seconds under a minute, else minutes.
func workedText(w webhookWords, ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return fmt.Sprintf(w.seconds, int(d/time.Second))
	}
	return fmt.Sprintf(w.minutes, int(d/time.Minute))
}

// messageLink is the address that opens m's pane (or the Plan, on m's job) from
// base, as termote url makes it; "" without a base.
func messageLink(base string, m *webhookMessage) string {
	if base == "" || m == nil {
		return ""
	}
	if m.JobID != "" {
		return base + "/#/overview?plan=1&job=" + url.QueryEscape(m.JobID)
	}
	if m.ScheduleID != "" {
		return base + "/#/overview?plan=1"
	}
	if m.GroupID == "" || m.TabID == "" {
		return ""
	}
	search := ""
	if m.MachineID != "" {
		search = "?machine=" + url.QueryEscape(m.MachineID)
	}
	return base + "/" + search + deepLink{group: m.GroupID, tab: m.TabID, pane: m.PaneID}.hash()
}
