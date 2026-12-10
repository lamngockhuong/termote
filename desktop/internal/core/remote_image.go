package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif" // DecodeConfig of GIF
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// GET /desktop/image?url=<https URL>: an image of another host that a
// previewed Markdown file names, read by the app on the user's own machine
// once they asked for that file's (the preview's "Show images from other
// hosts"). The page gets the bytes from the app, so its CSP (img-src 'self'
// data: blob:) is unchanged. The URL is https only, to a public address
// (checked again on the address dialled, after DNS, and on each of at most
// three redirects); no cookie, Referer or proxy, a generic User-Agent; 5 s to
// connect, 15 s in all, 5 MiB, 40 megapixels, an SVG 256 KiB, four at once. Only PNG, JPEG,
// GIF, WebP and SVG pass, by their bytes; the answer carries the type Go
// read and none of the host's headers. A refusal is a code only, and the log
// names the host, never the path or query.

const (
	maxRemoteImageURL    = 2048
	maxRemoteImageBytes  = 5 << 20
	maxRemoteImagePixels = 40_000_000
	// An SVG has no pixel count to check: its size bounds what the webview
	// has to draw
	maxRemoteSVGBytes  = 256 << 10
	maxRemoteRedirects = 3
	remoteImageSlots   = 4
	remoteImageUA      = "Mozilla/5.0 (compatible; Termote desktop)"
)

// errRemoteRefused marks a URL or an address the app does not read from.
var errRemoteRefused = errors.New("refused")

// RemoteImages serves GET /desktop/image.
type RemoteImages struct {
	client *http.Client
	slots  chan struct{}
}

// remoteURLCheck checks the URL asked for and each redirect's; tests
// replace it to reach an httptest server on loopback.
var remoteURLCheck = remoteImageURL

// NewRemoteImages returns the route's reader.
func NewRemoteImages() *RemoteImages {
	return newRemoteImages(remoteDialCheck, &tls.Config{MinVersion: tls.VersionTLS12})
}

// newRemoteImages: control checks each address dialled (nil in tests, for
// loopback), tlsConf is the client's (a test's trusts its own server).
func newRemoteImages(control func(string, string, syscall.RawConn) error, tlsConf *tls.Config) *RemoteImages {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: control}
	return &RemoteImages{
		client: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				// No proxy: the address check must see the real peer
				Proxy:                 nil,
				DialContext:           dialer.DialContext,
				TLSClientConfig:       tlsConf,
				TLSHandshakeTimeout:   5 * time.Second,
				ResponseHeaderTimeout: 10 * time.Second,
				MaxIdleConns:          4,
				IdleConnTimeout:       30 * time.Second,
				ForceAttemptHTTP2:     true,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) > maxRemoteRedirects {
					return errRemoteRefused
				}
				if _, err := remoteURLCheck(req.URL.String()); err != nil {
					return err
				}
				// Never the Referer the client would set
				req.Header.Del("Referer")
				return nil
			},
		},
		slots: make(chan struct{}, remoteImageSlots),
	}
}

// remoteBlockedPrefixes are ranges netip's predicates leave out: CGNAT,
// "this network", IETF protocol assignments, benchmarking, reserved, the
// IPv6 ranges that carry an IPv4 address (IPv4-compatible, NAT64, 6to4,
// Teredo) and the deprecated site-local one.
var remoteBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("fec0::/10"),
}

// remoteBlockedAddr reports an address the app never reads an image from:
// loopback, private, link-local, unique-local, unspecified, multicast, one of
// remoteBlockedPrefixes, or IPv4-mapped IPv6.
func remoteBlockedAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Is4In6() {
		return true
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsInterfaceLocalMulticast() || addr.IsMulticast() ||
		addr.IsUnspecified() {
		return true
	}
	for _, p := range remoteBlockedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// remoteDialCheck is net.Dialer.Control: it runs on the address actually
// dialled, after DNS, so a name that resolves (or rebinds) to a local or
// private address is never reached.
func remoteDialCheck(network, address string, _ syscall.RawConn) error {
	if network != "tcp4" && network != "tcp6" {
		return errRemoteRefused
	}
	ap, err := netip.ParseAddrPort(address)
	if err != nil || remoteBlockedAddr(ap.Addr()) {
		return errRemoteRefused
	}
	return nil
}

// remoteImageURL checks a URL the app may read: absolute https, port 443 or
// none, no userinfo or fragment, at most maxRemoteImageURL bytes, and a host
// that is not an IP address the app never reads from.
func remoteImageURL(raw string) (*url.URL, error) {
	if raw == "" || len(raw) > maxRemoteImageURL {
		return nil, errRemoteRefused
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.User != nil ||
		u.Fragment != "" || u.RawFragment != "" || u.Hostname() == "" {
		return nil, errRemoteRefused
	}
	if p := u.Port(); p != "" && p != "443" {
		return nil, errRemoteRefused
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil && remoteBlockedAddr(addr) {
		return nil, errRemoteRefused
	}
	return u, nil
}

func (ri *RemoteImages) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONCode(w, http.StatusMethodNotAllowed, "bad_request", "method not allowed")
		return
	}
	u, err := remoteURLCheck(r.URL.Query().Get("url"))
	if err != nil {
		writeJSONCode(w, http.StatusBadRequest, "refused", "this image is not read")
		return
	}
	select {
	case ri.slots <- struct{}{}:
		defer func() { <-ri.slots }()
	default:
		writeJSONCode(w, http.StatusTooManyRequests, "too_busy", "too many images at once")
		return
	}
	body, typ, code := ri.read(r.Context(), u)
	switch code {
	case "":
	case "refused":
		writeJSONCode(w, http.StatusBadRequest, code, "this image is not read")
		return
	case "too_large":
		writeJSONCode(w, http.StatusRequestEntityTooLarge, code, "the image is too large")
		return
	case "not_image":
		writeJSONCode(w, http.StatusUnsupportedMediaType, code, "not an image")
		return
	default:
		writeJSONCode(w, http.StatusBadGateway, "unreachable", "the image cannot be read")
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	_, _ = w.Write(body)
}

// read fetches u: its bytes and type, or the code of why not ("refused",
// "too_large", "not_image", "unreachable").
func (ri *RemoteImages) read(ctx context.Context, u *url.URL) ([]byte, string, string) {
	host := u.Hostname()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", "refused"
	}
	req.Header.Set("User-Agent", remoteImageUA)
	req.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp,image/svg+xml")
	res, err := ri.client.Do(req)
	if err != nil {
		// url.Error names the whole URL: only what went wrong is logged
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		log.Printf("desktop image %s: %v", host, err)
		if errors.Is(err, errRemoteRefused) {
			return nil, "", "refused"
		}
		return nil, "", "unreachable"
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		log.Printf("desktop image %s: status %d", host, res.StatusCode)
		return nil, "", "unreachable"
	}
	if res.ContentLength > maxRemoteImageBytes {
		return nil, "", "too_large"
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxRemoteImageBytes+1))
	if err != nil {
		log.Printf("desktop image %s: reading: %v", host, err)
		return nil, "", "unreachable"
	}
	if len(body) > maxRemoteImageBytes {
		return nil, "", "too_large"
	}
	typ := remoteImageType(body)
	if typ == "" {
		return nil, "", "not_image"
	}
	if typ == "image/svg+xml" && len(body) > maxRemoteSVGBytes {
		return nil, "", "too_large"
	}
	if typ != "image/svg+xml" {
		w, h, ok := remoteImageSize(body, typ)
		if !ok {
			return nil, "", "not_image"
		}
		if w*h > maxRemoteImagePixels {
			return nil, "", "too_large"
		}
	}
	return body, typ, ""
}

// remoteImageType is the type the bytes show: PNG, JPEG, GIF or WebP by
// their signature, SVG only when the first element is <svg; "" otherwise.
func remoteImageType(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	case firstElementIsSVG(b):
		return "image/svg+xml"
	}
	return ""
}

// firstElementIsSVG skips a BOM, white space, an XML declaration, comments
// and a doctype, then wants "<svg" followed by white space, "/" or ">".
func firstElementIsSVG(b []byte) bool {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	for {
		b = bytes.TrimLeft(b, " \t\r\n")
		var end []byte
		switch {
		case bytes.HasPrefix(b, []byte("<?")):
			end = []byte("?>")
		case bytes.HasPrefix(b, []byte("<!--")):
			end = []byte("-->")
		case bytes.HasPrefix(b, []byte("<!")):
			end = []byte(">")
		}
		if end == nil {
			break
		}
		i := bytes.Index(b, end)
		if i < 0 {
			return false
		}
		b = b[i+len(end):]
	}
	if !bytes.HasPrefix(b, []byte("<svg")) || len(b) < 5 {
		return false
	}
	switch b[4] {
	case ' ', '\t', '\r', '\n', '/', '>':
		return true
	}
	return false
}

// remoteImageSize reads a raster image's size from its header.
func remoteImageSize(b []byte, typ string) (int, int, bool) {
	if typ == "image/webp" {
		return webpSize(b)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

// webpSize reads the canvas size of a WebP's first chunk (VP8, VP8L, VP8X).
func webpSize(b []byte) (int, int, bool) {
	if len(b) < 30 {
		return 0, 0, false
	}
	switch string(b[12:16]) {
	case "VP8 ":
		// Frame tag (3 bytes), start code 9d 01 2a, then 14-bit sizes
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, true
	case "VP8L":
		if b[20] != 0x2f {
			return 0, 0, false
		}
		v := binary.LittleEndian.Uint32(b[21:25])
		return int(v&0x3fff) + 1, int((v>>14)&0x3fff) + 1, true
	case "VP8X":
		w := int(b[24]) | int(b[25])<<8 | int(b[26])<<16
		h := int(b[27]) | int(b[28])<<8 | int(b[29])<<16
		return w + 1, h + 1, true
	}
	return 0, 0, false
}
