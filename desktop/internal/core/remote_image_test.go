package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// An SVG of exactly n bytes
func svgOf(n int) []byte {
	b := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><!--`)
	tail := []byte(`--></svg>`)
	b = append(b, bytes.Repeat([]byte("x"), n-len(b)-len(tail))...)
	return append(b, tail...)
}

// A PNG header claiming w×h, without its pixels
func pngHeader(w, h uint32) []byte {
	chunk := []byte("IHDR")
	chunk = binary.BigEndian.AppendUint32(chunk, w)
	chunk = binary.BigEndian.AppendUint32(chunk, h)
	chunk = append(chunk, 8, 6, 0, 0, 0)
	b := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), chunk...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(chunk))
}

// remoteImageServer is an httptest TLS server the reader reaches on
// loopback: the dial check off and the URL check taking its address.
func remoteImageServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, *RemoteImages) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	check := remoteURLCheck
	remoteURLCheck = func(raw string) (*url.URL, error) {
		if strings.HasPrefix(raw, srv.URL+"/") {
			return url.Parse(raw)
		}
		return check(raw)
	}
	t.Cleanup(func() { remoteURLCheck = check })
	pool := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	return srv, newRemoteImages(nil, &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12})
}

func remoteProxy(t *testing.T, ri *RemoteImages) http.Handler {
	t.Helper()
	p, h := newTestProxy(t, nil)
	p.RemoteImages = ri
	return h
}

func imageGet(h http.Handler, target string, hdr map[string]string) *httptest.ResponseRecorder {
	return do(h, http.MethodGet, "/desktop/image?url="+url.QueryEscape(target), nil, hdr)
}

func TestRemoteImageURLRefusals(t *testing.T) {
	for _, raw := range []string{
		"",
		"http://example.com/a.png",
		"https://example.com:8443/a.png",
		"https://user:pw@example.com/a.png",
		"https://example.com/a.png#x",
		"https://127.0.0.1/a.png",
		"https://10.0.0.1/a.png",
		"https://192.168.1.1/a.png",
		"https://[::1]/a.png",
		"https://[::ffff:8.8.8.8]/a.png",
		"https://100.64.1.1/a.png",
		"https://[::7f00:1]/a.png",
		"https://[fec0::1]/a.png",
		"https:///a.png",
		"javascript:alert(1)",
		"https://example.com/" + strings.Repeat("a", maxRemoteImageURL),
	} {
		if _, err := remoteImageURL(raw); err == nil {
			t.Errorf("%q taken", raw)
		}
	}
	for _, raw := range []string{"https://example.com/a.png?x=1", "https://example.com:443/a.png", "https://8.8.8.8/a.png"} {
		if _, err := remoteImageURL(raw); err != nil {
			t.Errorf("%q refused: %v", raw, err)
		}
	}
}

func TestRemoteDialCheckRefusesWhatDNSGives(t *testing.T) {
	// The check runs on the address dialled, after DNS: a public name that
	// resolves to a private address is refused there
	for _, a := range []string{"192.168.1.1:443", "127.0.0.1:443", "[fe80::1]:443", "[fd00::1]:443", "0.0.0.0:443", "[::ffff:10.0.0.1]:443", "[::7f00:1]:443", "[fec0::1]:443"} {
		if remoteDialCheck("tcp4", a, nil) == nil {
			t.Errorf("%s dialled", a)
		}
	}
	if remoteDialCheck("udp", "8.8.8.8:443", nil) == nil {
		t.Error("udp dialled")
	}
	if err := remoteDialCheck("tcp4", "8.8.8.8:443", nil); err != nil {
		t.Errorf("public address refused: %v", err)
	}
	if !remoteBlockedAddr(netip.Addr{}) {
		t.Error("an invalid address is not blocked")
	}
}

func TestRemoteImageRouteNeedsTokenAndOrigin(t *testing.T) {
	h := remoteProxy(t, NewRemoteImages())
	if w := imageGet(h, "https://example.com/a.png", nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := imageGet(h, "https://example.com/a.png", withToken("Origin", "https://evil.example")); w.Code != http.StatusForbidden {
		t.Fatalf("other origin: %d", w.Code)
	}
	if w := imageGet(h, "https://example.com/a.png", withToken("Sec-Fetch-Site", "cross-site")); w.Code != http.StatusForbidden {
		t.Fatalf("cross site: %d", w.Code)
	}
	w := do(h, http.MethodPost, "/desktop/image?url=x", nil, withToken())
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", w.Code)
	}
	if w := imageGet(h, "http://example.com/a.png", withToken()); w.Code != http.StatusBadRequest || code(t, w) != "refused" {
		t.Fatalf("http: %d %s", w.Code, code(t, w))
	}
	p, h2 := newTestProxy(t, nil)
	p.RemoteImages = nil
	if w := imageGet(h2, "https://example.com/a.png", withToken()); w.Code != http.StatusNotFound {
		t.Fatalf("without the reader: %d", w.Code)
	}
}

func TestRemoteImageServesOnlyItsOwnHeaders(t *testing.T) {
	body := testPNG(t, 4, 3)
	var got http.Header
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		http.SetCookie(w, &http.Cookie{Name: "track", Value: "1"})
		w.Header().Set("Content-Security-Policy", "default-src *")
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(body)
	})
	h := remoteProxy(t, ri)
	w := imageGet(h, srv.URL+"/logo.png?v=1", withToken())
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
	want := map[string]string{
		"Content-Type":            "image/png",
		"Cache-Control":           "no-store",
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox; default-src 'none'",
	}
	for k, v := range want {
		if w.Header().Get(k) != v {
			t.Errorf("%s: %q", k, w.Header().Get(k))
		}
	}
	for _, k := range []string{"Set-Cookie", "Access-Control-Allow-Origin"} {
		if w.Header().Get(k) != "" {
			t.Errorf("%s passed", k)
		}
	}
	if got.Get("Referer") != "" || got.Get("Cookie") != "" || got.Get("User-Agent") != remoteImageUA {
		t.Errorf("request headers %v", got)
	}
	if got.Get(TokenHeader) != "" {
		t.Error("the token left the app")
	}
}

func TestRemoteImageRefusesWhatIsNoImage(t *testing.T) {
	cases := map[string]struct {
		body   []byte
		status int
		code   string
	}{
		"/page.html":  {[]byte("<!doctype html><script>x</script>"), http.StatusUnsupportedMediaType, "not_image"},
		"/huge.png":   {append(testPNG(t, 2, 2), make([]byte, maxRemoteImageBytes)...), http.StatusRequestEntityTooLarge, "too_large"},
		"/pixels.png": {pngHeader(10_000, 10_000), http.StatusRequestEntityTooLarge, "too_large"},
		"/bad.png":    {[]byte("\x89PNG\r\n\x1a\nbroken"), http.StatusUnsupportedMediaType, "not_image"},
		"/a.svg":      {[]byte(`<?xml version="1.0"?><!-- c --><svg xmlns="http://www.w3.org/2000/svg"/>`), http.StatusOK, ""},
		"/html.svg":   {[]byte(`<html><svg/></html>`), http.StatusUnsupportedMediaType, "not_image"},
		"/max.svg":    {svgOf(maxRemoteSVGBytes), http.StatusOK, ""},
		"/big.svg":    {svgOf(maxRemoteSVGBytes + 1), http.StatusRequestEntityTooLarge, "too_large"},
		"/missing":    {nil, http.StatusBadGateway, "unreachable"},
	}
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		c := cases[r.URL.Path]
		if c.body == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(c.body)
	})
	h := remoteProxy(t, ri)
	for p, c := range cases {
		w := imageGet(h, srv.URL+p, withToken())
		if w.Code != c.status || code(t, w) != c.code {
			t.Errorf("%s: %d %q", p, w.Code, code(t, w))
		}
		if c.status == http.StatusOK && w.Header().Get("Content-Type") != "image/svg+xml" {
			t.Errorf("%s: type %q", p, w.Header().Get("Content-Type"))
		}
	}
}

func TestRemoteImageChecksEachRedirect(t *testing.T) {
	body := testPNG(t, 1, 1)
	var srv *httptest.Server
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-private":
			http.Redirect(w, r, "https://192.168.1.1/x.png", http.StatusFound)
		case "/to-http":
			http.Redirect(w, r, "http://example.com/x.png", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, srv.URL+"/loop", http.StatusFound)
		case "/once":
			http.Redirect(w, r, srv.URL+"/img.png", http.StatusFound)
		default:
			_, _ = w.Write(body)
		}
	})
	h := remoteProxy(t, ri)
	for _, p := range []string{"/to-private", "/to-http", "/loop"} {
		if w := imageGet(h, srv.URL+p, withToken()); w.Code != http.StatusBadRequest || code(t, w) != "refused" {
			t.Errorf("%s: %d %q", p, w.Code, code(t, w))
		}
	}
	if w := imageGet(h, srv.URL+"/once", withToken()); w.Code != http.StatusOK {
		t.Errorf("one redirect: %d", w.Code)
	}
}

func TestRemoteImageDialsNoPrivateAddress(t *testing.T) {
	// The real reader, its dial check on: an httptest server on loopback is
	// refused, whatever the URL check let through
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	ri := NewRemoteImages()
	u, _ := url.Parse(srv.URL + "/a.png")
	if _, _, c := ri.read(context.Background(), u); c != "refused" {
		t.Fatalf("loopback: %q", c)
	}
}

func TestRemoteImageReadsFourAtOnce(t *testing.T) {
	release := make(chan struct{})
	var started sync.WaitGroup
	started.Add(remoteImageSlots)
	body := testPNG(t, 1, 1)
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		started.Done()
		<-release
		_, _ = w.Write(body)
	})
	h := remoteProxy(t, ri)
	var wg sync.WaitGroup
	codes := make([]int, remoteImageSlots)
	for i := range remoteImageSlots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = imageGet(h, srv.URL+"/a.png", withToken()).Code
		}()
	}
	started.Wait()
	w := imageGet(h, srv.URL+"/a.png", withToken())
	if w.Code != http.StatusTooManyRequests || code(t, w) != "too_busy" {
		t.Fatalf("fifth: %d %q", w.Code, code(t, w))
	}
	close(release)
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("read %d: %d", i, c)
		}
	}
}

func TestRemoteImageTimesOut(t *testing.T) {
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	ri.client.Timeout = 200 * time.Millisecond
	h := remoteProxy(t, ri)
	if w := imageGet(h, srv.URL+"/slow.png", withToken()); code(t, w) != "unreachable" {
		t.Fatalf("%d %q", w.Code, code(t, w))
	}
}

func TestWebpSize(t *testing.T) {
	head := func(chunk string, rest ...byte) []byte {
		b := append([]byte("RIFF\x00\x00\x00\x00WEBP"), chunk...)
		b = append(b, 0, 0, 0, 0)
		return append(b, append(rest, make([]byte, 16)...)...)
	}
	// VP8: frame tag, start code, 14-bit sizes
	if w, h, ok := webpSize(head("VP8 ", 0, 0, 0, 0x9d, 0x01, 0x2a, 0x40, 0x01, 0xf0, 0x00)); !ok || w != 320 || h != 240 {
		t.Errorf("VP8: %d %d %v", w, h, ok)
	}
	// VP8L: signature, then (w-1) and (h-1) in 14 bits each
	v := uint32(99) | uint32(49)<<14
	l := binary.LittleEndian.AppendUint32([]byte{0x2f}, v)
	if w, h, ok := webpSize(head("VP8L", l...)); !ok || w != 100 || h != 50 {
		t.Errorf("VP8L: %d %d %v", w, h, ok)
	}
	// VP8X: flags, reserved, then (w-1) and (h-1) in 24 bits each
	if w, h, ok := webpSize(head("VP8X", 0, 0, 0, 0, 0x0f, 0x27, 0, 0x0f, 0x27, 0)); !ok || w != 10000 || h != 10000 {
		t.Errorf("VP8X: %d %d %v", w, h, ok)
	}
	for _, b := range [][]byte{head("VP8 ", 0, 0, 0, 1, 2, 3), head("VP8L", 0), head("ABCD"), []byte("RIFF")} {
		if _, _, ok := webpSize(b); ok {
			t.Errorf("%q read", b)
		}
	}
	if typ := remoteImageType(head("VP8X")); typ != "image/webp" {
		t.Errorf("type %q", typ)
	}
}

func TestRemoteImageTypeBySignature(t *testing.T) {
	cases := map[string]string{
		"\xff\xd8\xff\xe0":                 "image/jpeg",
		"GIF87a":                           "image/gif",
		"GIF89a":                           "image/gif",
		"\xef\xbb\xbf <!DOCTYPE svg><svg>": "image/svg+xml",
		"<svg\n/>":                         "image/svg+xml",
		"<svgx>":                           "",
		"<svg":                             "",
		"<!-- never closed <svg>":          "",
		"<?xml never closed":               "",
		"<!DOCTYPE html><html><svg></svg></html>": "",
		"%PDF-1.7": "",
	}
	for in, want := range cases {
		if got := remoteImageType([]byte(in)); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if _, _, ok := remoteImageSize([]byte("GIF89a\x01"), "image/gif"); ok {
		t.Error("a broken GIF read")
	}
	w, h, ok := remoteImageSize(testPNG(t, 4, 3), "image/png")
	if !ok || w != 4 || h != 3 {
		t.Errorf("png %d %d %v", w, h, ok)
	}
}

func TestRemoteImageTooLargeByHeader(t *testing.T) {
	srv, ri := remoteImageServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(maxRemoteImageBytes+1))
		w.WriteHeader(http.StatusOK)
	})
	h := remoteProxy(t, ri)
	if w := imageGet(h, srv.URL+"/big.png", withToken()); w.Code != http.StatusRequestEntityTooLarge || code(t, w) != "too_large" {
		t.Fatalf("%d %q", w.Code, code(t, w))
	}
}
