package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// webhookTimeout bounds one request to the destination.
	webhookTimeout = 10 * time.Second
	// webhookMaxResponse bytes of the destination's answer are read, then
	// dropped: it never goes back to a client.
	webhookMaxResponse = 4 << 10
	discordMaxContent  = 2000
	telegramMaxText    = 4096
)

// telegramAPI is the Bot API's origin; tests point it at an httptest server.
var telegramAPI = "https://api.telegram.org"

// webhookDialControl is the dial check of the Slack, Discord and Telegram
// client: public addresses only, after DNS. Tests clear it to reach an
// httptest server on loopback.
var webhookDialControl = pushDialCheck

// webhookPost is one request to the destination.
type webhookPost struct {
	method string
	url    string
	header http.Header
	body   []byte
}

// zeroWidth breaks a Slack formatting run without showing anything.
var zeroWidth = string(rune(0x200b))

// slackEscape keeps a name from being read as Slack markup: & < > become
// entities (no link or mention can open), and a zero-width space before
// each formatting character keeps it literal.
func slackEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '*', '_', '~', '`':
			b.WriteString(zeroWidth)
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// slackLinkEscape keeps a link whole inside <url|text>: only the characters
// that end it or open an entity are replaced, never _ ~ * a URL may hold.
func slackLinkEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "|", "%7C").Replace(s)
}

// discordEscape keeps a name from being read as Discord markdown (a masked
// link, emphasis, a spoiler, a quote): a backslash before each such
// character.
func discordEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\[]()*_~`|>#-<@:", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func plain(s string) string { return s }

// capRunes cuts s to at most n runes.
func capRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// buildWebhookPost makes the request that sends m (nil: the test message)
// to cfg's destination.
func buildWebhookPost(cfg webhookConfig, m *webhookMessage) webhookPost {
	link := ""
	// A base saved from the desktop app before it was refused links nowhere.
	if !cfg.NoLink && !linkBaseDesktop(cfg.LinkBase) {
		link = messageLink(cfg.LinkBase, m)
	}
	kind := "test"
	if m != nil {
		kind = m.Kind
	}
	h := http.Header{}
	p := webhookPost{method: http.MethodPost, url: cfg.Secret, header: h}
	switch cfg.Preset {
	case presetNtfy:
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Title", "Termote")
		if link != "" {
			h.Set("Click", link)
		}
		if kind == "blocked" {
			h.Set("Priority", "high")
		}
		p.body = []byte(messageText(m, cfg.Lang, plain))
	case presetSlack:
		text := messageText(m, cfg.Lang, slackEscape)
		if link != "" {
			text += "\n<" + slackLinkEscape(link) + "|Open in Termote>"
		}
		h.Set("Content-Type", "application/json")
		p.body, _ = json.Marshal(map[string]string{"text": text})
	case presetDiscord:
		text := messageText(m, cfg.Lang, discordEscape)
		if link != "" {
			// <…> keeps Discord from embedding a preview of the page.
			text += "\n<" + link + ">"
		}
		h.Set("Content-Type", "application/json")
		p.body, _ = json.Marshal(map[string]any{
			"content":          capRunes(text, discordMaxContent),
			"allowed_mentions": map[string]any{"parse": []string{}},
		})
	case presetTelegram:
		text := messageText(m, cfg.Lang, plain)
		if link != "" {
			text += "\n" + link
		}
		p.url = telegramAPI + "/bot" + cfg.Secret + "/sendMessage"
		h.Set("Content-Type", "application/json")
		p.body, _ = json.Marshal(map[string]any{
			"chat_id":                  cfg.ChatID,
			"text":                     capRunes(text, telegramMaxText),
			"disable_web_page_preview": true,
		})
	default: // presetJSON
		type jsonAlert struct {
			Type      string `json:"type"`
			Kind      string `json:"kind,omitempty"`
			Text      string `json:"text"`
			Machine   string `json:"machine,omitempty"`
			Workspace string `json:"workspace,omitempty"`
			Tab       string `json:"tab,omitempty"`
			Pane      string `json:"pane,omitempty"`
			Agent     string `json:"agent,omitempty"`
			JobID     string `json:"jobId,omitempty"`
			JobTitle  string `json:"jobTitle,omitempty"`
			Schedule  string `json:"scheduleTitle,omitempty"`
			URL       string `json:"url,omitempty"`
			More      int    `json:"more,omitempty"`
		}
		a := jsonAlert{Type: "test", Text: messageText(m, cfg.Lang, plain), URL: link}
		if m != nil {
			a.Type, a.Kind = "alert", m.Kind
			a.Machine, a.Workspace, a.Tab, a.Pane, a.Agent = m.Machine, m.Workspace, m.Tab, m.Pane, m.Agent
			a.JobID, a.JobTitle, a.More = m.JobID, m.JobTitle, m.extra
			a.Schedule = m.ScheduleTitle
		}
		h.Set("Content-Type", "application/json")
		p.body, _ = json.Marshal(a)
	}
	return p
}

// webhookHTTPClient is a client for the destination: no proxy, no
// redirect (a 3xx is an answer, never followed), TLS 1.2 or later and
// webhookTimeout per request. control, when set, checks the address
// dialled.
func webhookHTTPClient(control func(network, address string, c syscall.RawConn) error) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second, Control: control}
	return &http.Client{
		Timeout: webhookTimeout,
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         dialer.DialContext,
			ForceAttemptHTTP2:   true,
			TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout: 5 * time.Second,
			MaxIdleConns:        2,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// defaultDo sends through a public-only client for Slack, Discord and
// Telegram, whose hosts are fixed, and an unchecked one for ntfy and JSON,
// which the user may run on their LAN.
func (a *alertWebhook) defaultDo() func(string, *http.Request) (*http.Response, error) {
	public := webhookHTTPClient(webhookDialControl)
	lan := webhookHTTPClient(nil)
	return func(preset string, req *http.Request) (*http.Response, error) {
		if preset == presetNtfy || preset == presetJSON {
			return lan.Do(req)
		}
		return public.Do(req)
	}
}

// webhookResult is one send's outcome. errText is made of fixed words
// only: a Go error names the URL, which for Telegram holds the bot token.
type webhookResult struct {
	ok         bool
	retry      bool
	retryAfter time.Duration
	errText    string
}

// post sends m (nil: the test message) to cfg's destination once.
func (a *alertWebhook) post(ctx context.Context, cfg webhookConfig, m *webhookMessage) webhookResult {
	p := buildWebhookPost(cfg, m)
	req, err := http.NewRequestWithContext(ctx, p.method, p.url, bytes.NewReader(p.body))
	if err != nil {
		return webhookResult{errText: "invalid destination"}
	}
	req.Header = p.header
	req.Header.Set("User-Agent", "Termote")
	resp, err := a.do(cfg.Preset, req)
	if err != nil {
		if isTimeout(err) {
			return webhookResult{retry: true, errText: "timed out"}
		}
		return webhookResult{retry: true, errText: "no response"}
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, webhookMaxResponse))
	switch s := resp.StatusCode; {
	case s >= 200 && s < 300:
		return webhookResult{ok: true}
	case s >= 300 && s < 400:
		return webhookResult{errText: "redirect not followed: use https"}
	case s == http.StatusTooManyRequests:
		return webhookResult{retry: true, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"), a.now()), errText: httpStatusText(s)}
	case s >= 500:
		return webhookResult{retry: true, errText: httpStatusText(s)}
	default:
		return webhookResult{errText: httpStatusText(s)}
	}
}

func httpStatusText(status int) string {
	return "HTTP " + strconv.Itoa(status)
}
