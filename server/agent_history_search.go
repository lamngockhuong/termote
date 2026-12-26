package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// History search (GET /api/mux/panes/{id}/agent/history/search): the sessions
// of the pane's root, newest first, whose title, branch or words hold a
// phrase. For a full client only. The words are what the user and the agent
// said (agent_history_text.go), never a tool's input or output. OpenCode's
// sessions are found by their title only: their words would have to be asked
// of its service, one session after another. A reply covers what could be
// searched in historySearchTime and says where the next goes on.

const (
	// historySearchHits is how many excerpts one session sends, the newest.
	historySearchHits = 3
	// historySearchMin is the fewest characters looked for, blanks aside.
	historySearchMin = 2
	// historyOpenAfter is how many entries after a match the place to open
	// the session at shows, historyOpenBytes how far after it at most: the
	// match is then within the page that ends there (agentMaxEntries,
	// agentTailMax).
	historyOpenAfter = 50
	historyOpenBytes = agentTailMax / 2
)

// Variables, so tests can lower them: how many sessions one reply lists, how
// long it searches, and how long it waits for the search before it to end (a
// client that types on drops one and starts another).
var (
	historySearchSessions = 20
	historySearchTime     = 3 * time.Second
	historySearchWait     = time.Second
)

// historyHit is an excerpt of a message that matches.
type historyHit struct {
	// ID is the message's entry in the transcript.
	ID   string `json:"id"`
	Role string `json:"role"`
	TS   string `json:"ts,omitempty"`
	Text string `json:"text"`
	// Ranges are the matches in Text, in UTF-16 code units.
	Ranges [][2]int `json:"ranges"`
	// Open reads the session's transcript up to some entries after the match
	// (its before); absent when the end of the transcript shows it.
	Open string `json:"open,omitempty"`
}

type historyFound struct {
	historySession
	// Matches counts the messages that match: 0 when only the title or the
	// branch does.
	Matches int          `json:"matches"`
	Hits    []historyHit `json:"hits"`
}

type historySearchResponse struct {
	Sessions []historyFound `json:"sessions"`
	// Searched counts the sessions this reply went through.
	Searched int `json:"searched"`
	// Next searches the older sessions; empty when there are none left.
	Next      string `json:"next,omitempty"`
	Truncated bool   `json:"truncated"`
	// TitlesOnly are the agents of the root searched by title only.
	TitlesOnly []string `json:"titlesOnly,omitempty"`
}

// historyQuery is a parsed search. phrase: several words, looked
// for without the marks of Markdown between them first ("a **b**").
type historyQuery struct {
	re     *regexp.Regexp
	agent  string
	phrase bool
	// folded is the phrase through foldCase, "" when case matters
	folded string
	// sum names the search in its cursors
	sum   string
	after *historyCursor
}

func parseHistoryQuery(v url.Values) (historyQuery, error) {
	q, agent, matchCase := v.Get("q"), v.Get("agent"), v.Get("case") == "1"
	if len([]rune(strings.Join(strings.Fields(q), ""))) < historySearchMin {
		return historyQuery{}, errFindQueryRequired
	}
	if len(q) > findMaxQuery {
		return historyQuery{}, errFindQueryTooLong
	}
	if agent != "" && !historyAgent(agent) {
		return historyQuery{}, inputError("agent must be claude, codex or opencode")
	}
	// As the words are kept (historyWords)
	q = strings.Join(strings.Fields(q), " ")
	re, err := searchRegexp(q, false, matchCase, false)
	if err != nil {
		return historyQuery{}, err
	}
	name, _ := json.Marshal([]any{q, agent, matchCase})
	sum := sha256.Sum256(name)
	in := historyQuery{re: re, agent: agent, phrase: strings.ContainsFunc(q, unicode.IsSpace),
		sum: base64.RawURLEncoding.EncodeToString(sum[:16])}
	if !matchCase {
		in.folded = foldCase(q)
	}
	if c := v.Get("cursor"); c != "" {
		after, ok := decodeSearchCursor(c, in.sum)
		if !ok {
			return historyQuery{}, errHistoryCursor
		}
		in.after = &after
	}
	return in, nil
}

const searchCursorPrefix = "history-search\x00"

// encodeSearchCursor continues the search sum after the session c names. It
// is no listing's cursor, nor another search's.
func encodeSearchCursor(c historyCursor, sum string) string {
	c.Agent = sum
	payload, _ := json.Marshal(c)
	payload = append([]byte(searchCursorPrefix), payload...)
	enc := base64.RawURLEncoding
	return enc.EncodeToString(payload) + "." + enc.EncodeToString(cursorMAC(payload))
}

func decodeSearchCursor(s, sum string) (c historyCursor, ok bool) {
	p, sig, _ := strings.Cut(s, ".")
	enc := base64.RawURLEncoding
	payload, err1 := enc.DecodeString(p)
	mac, err2 := enc.DecodeString(sig)
	if err1 != nil || err2 != nil || !hmac.Equal(mac, cursorMAC(payload)) {
		return c, false
	}
	rest, ok := bytes.CutPrefix(payload, []byte(searchCursorPrefix))
	return c, ok && json.Unmarshal(rest, &c) == nil && c.Agent == sum
}

func (a *agentAPI) handleHistorySearch(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	// A read, yet of every session at once: not for a view-only client.
	if !requireWriteRole(w, r) {
		return
	}
	in, err := parseHistoryQuery(r.URL.Query())
	if err != nil {
		var coded *codedError
		if errors.As(err, &coded) {
			writeCoded(w, coded)
			return
		}
		jsonErrorCode(w, "invalid_request", err.Error(), http.StatusBadRequest)
		return
	}
	root, ok := a.historyRoot(w, r)
	if !ok {
		return
	}
	wait, cancel := context.WithTimeout(r.Context(), historySearchWait)
	defer cancel()
	if !waitSlot(wait, a.history.searching, false) {
		writeCoded(w, errSearchBusy)
		return
	}
	defer func() { <-a.history.searching }()
	res := a.searchHistory(r.Context(), a.history.scan(root.Root), in)
	if r.Context().Err() != nil {
		return // the client left: nothing to write
	}
	a.describeFound(r.Context(), res.Sessions)
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, res)
}

// describeFound adds what the listing's rows have beside the scan: the model
// of an OpenCode session, the pane a session runs in.
func (a *agentAPI) describeFound(ctx context.Context, found []historyFound) {
	rows := make([]historySession, len(found))
	for i := range found {
		rows[i] = found[i].historySession
	}
	a.history.opencodeHistoryModels(ctx, rows)
	a.markLive(ctx, rows)
	for i := range found {
		found[i].historySession = rows[i]
	}
}

// searchHistory searches the sessions of scan in its order, for
// historySearchTime or until historySearchSessions are found. The caller
// holds the search's slot.
func (a *agentAPI) searchHistory(ctx context.Context, scan historyScan, in historyQuery) historySearchResponse {
	res := historySearchResponse{Sessions: []historyFound{}, Truncated: scan.truncated}
	stop, cancel := context.WithTimeout(ctx, historySearchTime)
	defer cancel()
	a.history.texts.begin()
	defer a.history.texts.end(historyTextIdle)
	// Where the next reply goes on: after the last session searched whole,
	// or before the first (a time later than any).
	last := historyCursor{Updated: math.MaxInt64}
	if in.after != nil {
		last = *in.after
	}
	from := historySession{updated: time.Unix(0, last.Updated), Agent: last.Of, ID: last.ID}
	for _, s := range scan.sessions {
		if in.agent != "" && s.Agent != in.agent {
			continue
		}
		if s.Agent == "opencode" && res.TitlesOnly == nil {
			res.TitlesOnly = []string{"opencode"}
		}
		if historyOrder(s, from) <= 0 || res.Next != "" {
			continue
		}
		// Each reply gets through a session, or a chunk of one, at least.
		if len(res.Sessions) == historySearchSessions || (res.Searched > 0 && stop.Err() != nil) {
			res.Next = encodeSearchCursor(last, in.sum)
			continue
		}
		found := historyFound{historySession: s, Hits: []historyHit{}}
		if s.Agent != "opencode" {
			text, whole := a.history.texts.read(ctx, stop, a.historyAgentSession(s), s.updated)
			if !whole {
				res.Next = encodeSearchCursor(last, in.sum)
				continue
			}
			found.Matches, found.Hits = text.search(in, s.ID)
		}
		res.Searched++
		last = historyCursor{Updated: s.updated.UnixNano(), Of: s.Agent, ID: s.ID}
		if found.Matches > 0 || in.re.MatchString(s.Title) || in.re.MatchString(s.Branch) {
			res.Sessions = append(res.Sessions, found)
		}
	}
	return res
}

// search finds the messages of t that match: how many, and excerpts of the
// newest. session is what the places to open name.
func (t *historyText) search(in historyQuery, session string) (matches int, hits []historyHit) {
	hits = []historyHit{}
	for _, m := range slices.Backward(t.messages) {
		text, at := in.find(m.role, m.text)
		if at == nil {
			continue
		}
		matches++
		if len(hits) == historySearchHits {
			continue
		}
		line := lineMatch(0, []byte(text), at, in.re)
		hit := historyHit{ID: m.id, Role: m.role, TS: m.ts, Text: line.Text, Ranges: line.Ranges}
		if off, ok := t.openAt(m.off); ok {
			hit.Open = encodeCursor(agentCursor{Session: session, Offset: off, File: t.id})
		}
		hits = append(hits, hit)
	}
	return matches, hits
}

// openAt is where a read of the transcript ends to show the message at off
// and what follows it; ok is false when a read of its end shows it.
func (t *historyText) openAt(off int64) (at int64, ok bool) {
	i, _ := slices.BinarySearch(t.offs, off)
	i++
	last := min(i+historyOpenAfter, len(t.offs))
	if last == len(t.offs) && t.size-off <= historyOpenBytes {
		return 0, false
	}
	if i == len(t.offs) {
		return t.next, true
	}
	// The entry right after it, or the last of those near enough
	at = t.offs[i]
	for _, o := range t.offs[i:min(last+1, len(t.offs))] {
		if o-off <= historyOpenBytes {
			at = o
		}
	}
	return at, true
}

// markdownChars start or make a mark that is not drawn
const markdownChars = "*_`~["

var markdownLink = regexp.MustCompile(`\[([^\[\]]*)\]\([^()\s]*\)`)

// find is the first match in the text of role and the text matched: for a
// phrase as it reads once drawn (withoutMarks), else as written. The user's
// own words are drawn as written.
func (in historyQuery) find(role, text string) (string, []int) {
	if in.phrase && role == "assistant" && strings.ContainsAny(text, markdownChars) {
		// What a mark stood between may leave two blanks together
		drawn := historyWords(withoutMarks(text))
		if at := in.first(drawn); at != nil {
			return drawn, at
		}
	}
	return text, in.first(text)
}

// first is the first match in text, nil when there is none. Most messages
// hold none, and a plain search says so several times as fast as a pattern
// without case.
func (in historyQuery) first(text string) []int {
	if in.folded != "" && !strings.Contains(foldCase(text), in.folded) {
		return nil
	}
	return in.re.FindStringIndex(text)
}

// withoutMarks is text without the marks of Markdown inside its sentences and
// the addresses of its links, as the PWA's find reads it
// (pwa/src/utils/chat-find.ts). Inline code keeps all it holds, and a "_"
// inside a word or a "*" between blanks is no mark.
func withoutMarks(text string) string {
	if strings.Contains(text, "](") {
		text = markdownLink.ReplaceAllString(text, "$1")
	}
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		c := text[i]
		end := i + 1
		for end < len(text) && text[end] == c {
			end++
		}
		run := text[i:end]
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[end:])
		switch {
		case c == '`':
			if code, _, closed := strings.Cut(text[end:], run); closed {
				b.WriteString(code)
				end += len(code) + len(run)
			}
		case c == '~' && len(run) > 1:
		case c == '*' && (i > 0 && !unicode.IsSpace(before) || end < len(text) && !unicode.IsSpace(after)):
		case c == '_' && (!wordRune(before) || !wordRune(after)):
		default:
			b.WriteString(run)
		}
		i = end
	}
	return b.String()
}

func wordRune(r rune) bool { return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

// foldCase maps the letters that differ only in case, as a (?i) pattern takes
// them (unicode.SimpleFold), to one of them.
func foldCase(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch {
		case 'a' <= r && r <= 'z':
			b = append(b, byte(r)-'a'+'A')
		case r < utf8.RuneSelf:
			b = append(b, byte(r))
		default:
			// The least of the letters that fold to each other
			least := r
			for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
				least = min(least, f)
			}
			b = utf8.AppendRune(b, least)
		}
	}
	return string(b)
}
