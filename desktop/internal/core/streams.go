package core

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"github.com/coder/websocket"
)

// The terminal goes over a Wails Stream, STREAM_NAME in
// pwa/src/utils/term-transport.ts: the asset server cannot upgrade to a
// WebSocket. Frames start with a kind byte:
//
//	page → Go: open + the stream's path and query (first, once),
//	           binary + input, text + UTF-8 JSON control
//	Go → page: ready once the server's stream is open, binary + output,
//	           text + JSON control, close + code (2 bytes, big endian) +
//	           reason
//
// For each stream the relay opens a WebSocket to that path on the server
// over the link, with the app's cookies, and relays frames both ways;
// either side closing closes the other.

// StreamName is the Wails stream the page opens.
const StreamName = "termote-term"

const (
	kindBinary = 0
	kindText   = 1
	kindOpen   = 2
	kindReady  = 3
	kindClose  = 4
)

// streamPathRe is a terminal stream of this server or of a machine it
// reaches; nothing else is relayed.
var streamPathRe = regexp.MustCompile(`^/api/(mux|machines/[0-9a-f]{16}/mux)/stream$`)

// maxStreamFrame bounds a frame either way (Wails' own limit is 64 MiB).
const maxStreamFrame = 32 << 20

// StreamConn is the part of a Wails stream connection the relay uses.
type StreamConn interface {
	Context() context.Context
	Receive() ([]byte, error)
	Send([]byte) error
	Close() error
}

// streamTarget is the path and query of the first frame, when it opens a
// terminal stream.
func streamTarget(frame []byte) (string, bool) {
	if len(frame) < 2 || frame[0] != kindOpen {
		return "", false
	}
	u, err := url.Parse(string(frame[1:]))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	if !streamPathRe.MatchString(u.Path) || u.RawPath != "" {
		return "", false
	}
	return u.RequestURI(), true
}

func closeFrame(code int, reason string) []byte {
	return append([]byte{kindClose, byte(code >> 8), byte(code)}, reason...)
}

// ServeStream relays one terminal stream; it returns when either side
// closed.
func (p *Proxy) ServeStream(c StreamConn) {
	defer c.Close()
	first, err := c.Receive()
	if err != nil {
		return
	}
	target, ok := streamTarget(first)
	if !ok {
		_ = c.Send(closeFrame(4403, "refused"))
		return
	}
	b := p.backend()
	if b == nil {
		_ = c.Send(closeFrame(1011, "no target"))
		return
	}
	ctx, cancel := context.WithCancel(c.Context())
	defer cancel()
	h := http.Header{}
	b.setServerHeaders(h, true)
	ws, res, err := websocket.Dial(ctx, "ws://"+serverHost+target, &websocket.DialOptions{
		HTTPClient:      &http.Client{Transport: b.transport},
		HTTPHeader:      h,
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		code := 1006
		if res != nil {
			// The server refused it: 4000 + its status (4401 signed out),
			// as the page reads a refused WebSocket.
			code = 4000 + res.StatusCode
			_ = b.Cookies.Update(res.Cookies())
		}
		_ = c.Send(closeFrame(code, ""))
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(maxStreamFrame)
	if err := c.Send([]byte{kindReady}); err != nil {
		return
	}
	go func() {
		defer cancel()
		for {
			typ, data, err := ws.Read(ctx)
			if err != nil {
				code := int(websocket.CloseStatus(err))
				reason := ""
				var ce websocket.CloseError
				if errors.As(err, &ce) {
					reason = ce.Reason
				}
				if code <= 0 {
					code = 1006
				}
				_ = c.Send(closeFrame(code, reason))
				return
			}
			out := make([]byte, len(data)+1)
			out[0] = kindBinary
			if typ == websocket.MessageText {
				out[0] = kindText
			}
			copy(out[1:], data)
			if c.Send(out) != nil {
				return
			}
		}
	}()
	for {
		f, err := c.Receive()
		if err != nil {
			_ = ws.Close(websocket.StatusNormalClosure, "")
			return
		}
		if len(f) == 0 || len(f) > maxStreamFrame {
			continue
		}
		var typ websocket.MessageType
		switch f[0] {
		case kindBinary:
			typ = websocket.MessageBinary
		case kindText:
			typ = websocket.MessageText
		default:
			continue
		}
		if ws.Write(ctx, typ, f[1:]) != nil {
			return
		}
	}
}
