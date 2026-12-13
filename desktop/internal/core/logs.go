package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Logs: Settings > Termote on this computer > Logs shows the end of the target's server logs, read
// with its own CLI (`termote logs <server|all> --lines=N --max-bytes=B`,
// which reads each log from its end), and empties them after a native
// dialog (`termote logs clean --json`, which truncates them: the server keeps
// writing to its open log). The page reads them again every few seconds
// while it follows them (desktop-tools.ts); nothing of a log leaves the app
// but what the user saves with the system's save dialog.
//
//   - GET /desktop/logs?which=server|all&lines=N: N from logsMinLines to
//     logsMaxLines, else 400; at most logsMaxBytes of each log.
//   - POST /desktop/logs/clean {}: {cleaned:false} after Cancel; any log it
//     could not empty fails it.

const (
	logsMinLines = 50
	logsMaxLines = 2000
	// logsMaxBytes bounds what is read of one log; logsOutMax what the app
	// keeps of the whole answer (its end).
	logsMaxBytes = 256 << 10
	logsOutMax   = 2 << 20
	logsTimeout  = 30 * time.Second
)

var errLogsOld = phoneErr(http.StatusUpgradeRequired, "old", "this Termote is too old to empty its logs from the app; update it, then try again")

// LogsAnswer is what GET /desktop/logs answers.
type LogsAnswer struct {
	Text string `json:"text"`
	// Cut: the answer was longer than the app keeps; its end is shown.
	Cut bool `json:"cut"`
}

// LogsCleaned is what POST /desktop/logs/clean answers.
type LogsCleaned struct {
	Cleaned bool  `json:"cleaned"`
	Bytes   int64 `json:"bytes"`
}

// Logs reads and empties the targets' logs.
type Logs struct {
	// Run runs the commands; RunTail keeps the end of a long answer.
	Run     Runner
	RunTail func(ctx context.Context, argv []string) ([]byte, bool, error)
	// Lang is the language of the dialogs (English when nil).
	Lang func() string
}

// NewLogs returns the logs of the targets, run with their CLI.
func NewLogs() *Logs { return &Logs{Run: RunCommand, RunTail: runCommandTail} }

// logTail keeps the last max bytes written to it.
type logTail struct {
	buf []byte
	max int
	cut bool
}

func (b *logTail) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.max; over > 0 {
		b.buf, b.cut = b.buf[over:], true
	}
	return len(p), nil
}

// runCommandTail runs argv without a console window, keeping the end of its
// stdout (logsOutMax): cut reports a longer one.
func runCommandTail(ctx context.Context, argv []string) ([]byte, bool, error) {
	if len(argv) == 0 {
		return nil, false, errors.New("no command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	hideWindow(cmd)
	stdout, stderr := &logTail{max: logsOutMax}, &cappedBuffer{max: commandOutMax}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		return stdout.buf, stdout.cut, &CommandError{Message: commandMessage(stderr.buf.String(), err), Stderr: stderr.buf.String(), Err: err}
	}
	return stdout.buf, stdout.cut, nil
}

// LogsQuery reads ?which=&lines= as the route takes them.
func LogsQuery(which, lines string) (string, int, error) {
	if which == "" {
		which = "server"
	}
	if which != "server" && which != "all" {
		return "", 0, phoneErr(http.StatusBadRequest, "bad_request", "which: server or all")
	}
	n := 200
	if lines != "" {
		v, err := strconv.Atoi(lines)
		if err != nil || v < logsMinLines || v > logsMaxLines {
			return "", 0, phoneErr(http.StatusBadRequest, "bad_request", "lines: %d to %d", logsMinLines, logsMaxLines)
		}
		n = v
	}
	return which, n, nil
}

// Read is the last lines of t's logs (which: server or all), at most
// logsMaxBytes of each. A Termote without --max-bytes is read without it.
func (l *Logs) Read(ctx context.Context, t Target, which string, lines int) (LogsAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, logsTimeout)
	defer cancel()
	args := []string{"logs", which, "--lines=" + strconv.Itoa(lines)}
	out, cut, err := l.RunTail(ctx, t.Command(append(args, "--max-bytes="+strconv.Itoa(logsMaxBytes))...))
	if optionFlagRefused(err, "max-bytes") {
		out, cut, err = l.RunTail(ctx, t.Command(args...))
	}
	if err != nil {
		return LogsAnswer{}, cliRefusal(err)
	}
	text := string(out)
	if cut {
		// The first line kept may be cut: start at the next one.
		if _, rest, ok := strings.Cut(text, "\n"); ok {
			text = rest
		}
	}
	return LogsAnswer{Text: strings.ToValidUTF8(ansiRe.ReplaceAllString(text, ""), "�"), Cut: cut}, nil
}

// LogsCleanText is the dialog, in lang, before t's logs are emptied.
func LogsCleanText(lang, target string) MachineConfirm {
	return MachineConfirm{Title: NativeText(lang, "logs.cleanTitle"), Yes: NativeText(lang, "logs.cleanYes"),
		Message: NativeText(lang, "logs.cleanConfirm", target)}
}

// Clean empties t's logs after the user said yes (confirm).
func (l *Logs) Clean(ctx context.Context, t Target, confirm func(MachineConfirm) bool) (LogsCleaned, error) {
	if !confirm(LogsCleanText(langOf(l.Lang), t.Label)) {
		return LogsCleaned{}, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logsTimeout)
	defer cancel()
	out, err := l.Run(ctx, t.Command("logs", "clean", "--json"))
	if optionFlagRefused(err, "json") {
		return LogsCleaned{}, errLogsOld
	}
	var res struct {
		Files []struct {
			Name  string `json:"name"`
			Error string `json:"error"`
		} `json:"files"`
		Bytes int64 `json:"bytes"`
	}
	if json.Unmarshal(out, &res) != nil {
		if err != nil {
			return LogsCleaned{}, cliRefusal(err)
		}
		return LogsCleaned{}, errors.New("termote gave no answer to read")
	}
	for _, f := range res.Files {
		if f.Error != "" {
			return LogsCleaned{}, fmt.Errorf("%s could not be emptied: %s", cleanText(f.Name), cleanText(f.Error))
		}
	}
	if err != nil {
		return LogsCleaned{}, cliRefusal(err)
	}
	return LogsCleaned{Cleaned: true, Bytes: res.Bytes}, nil
}
