//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
)

// An HTML preview of a machine's file comes through the proxy with the
// policy this server picks from the request, once, and no framing refusal;
// a refusal of the machine keeps its JSON.
func TestMachineProxyHTMLPreview(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "page.html"), testHTML)
	dir, port := socketTestServerOver(t, &filesFakeMux{dir: root, files: true}, nil)
	cfg := testConfig(t)
	cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	cfg.MachineBridges = "Remote=" + strconv.Itoa(port) + "@" + dir
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		hub.shutdown(context.Background())
		agent.machines.stop()
	})
	base := "/api/machines/" + agent.machines.all()[0].rec.ID + "/mux/panes/0/files/html?path="
	for _, scripts := range []bool{false, true} {
		q := "page.html"
		if scripts {
			q += "&scripts=1"
		}
		rec := serve(h, apiRequest("GET", base+q, ""))
		hd := rec.Header()
		csp := hd.Values("Content-Security-Policy")
		// The machine's server puts its storage shim in, once
		want := testHTML
		if scripts {
			want = string(withStorageShim([]byte(testHTML)))
		}
		if rec.Code != http.StatusOK || rec.Body.String() != want || len(csp) != 1 || csp[0] != htmlPreviewPolicy(scripts) ||
			hd.Get("X-Frame-Options") != "" || hd.Get("Content-Type") != "text/html; charset=utf-8" || hd.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("scripts=%v: %d %v %q", scripts, rec.Code, hd, rec.Body)
		}
	}
	// The machine's own id for the root, checked there: the frame's URL holds
	// no path here either, and a root that is another is still 409.
	var check htmlCheck
	json.Unmarshal(serve(h, apiRequest("GET", base+"page.html&check=1", "")).Body.Bytes(), &check)
	id := check.RootID
	if rec := serve(h, apiRequest("GET", base+"page.html&rootId="+id, "")); id == "" || rec.Code != http.StatusOK || rec.Body.String() != testHTML {
		t.Errorf("rootId %q = %d %q", id, rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("GET", base+"page.html&rootId=another", "")); rec.Code != http.StatusConflict || decodeBody(t, rec)["root"] == nil {
		t.Errorf("another root = %d %s", rec.Code, rec.Body)
	}
	rec := serve(h, apiRequest("GET", base+"nope.txt&scripts=1", ""))
	if code, key := rawCode(t, rec); code != 415 || key != "not_html" || rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("refusal = %d %q %v", code, key, rec.Header())
	}
	// The machine's svgPolicy and this server's preview policy: both apply.
	if csp := rec.Header().Values("Content-Security-Policy"); len(csp) != 2 || csp[0] != htmlPreviewPolicy(true) || csp[1] != svgPolicy {
		t.Errorf("refusal policy = %v", csp)
	}
}
