package main

import (
	"context"
	"encoding/json"
	"net/http"
)

// The layout source setting of herdr-core (--mux hc): who keeps the spaces,
// tabs and panes, Termote (its own layout, the default) or herdr-app (its
// document). It is the source field of the core's termote-layout document,
// so every client of the core follows the same choice (mux_hc_layout.go).
//
//   - GET /api/mux/hc/layout-source: {supported, source, readable, changeable}
//   - PUT /api/mux/hc/layout-source: {source}, from a browser signed in here
//     (canGrant), a full client's only.

// hcLayoutSourceBody bounds the PUT body.
const hcLayoutSourceBody = 1 << 10

// hcLayoutSource is what GET answers. source is "termote" or "herdr-app",
// "" when termote-layout names one Termote does not know (a PUT sets it
// again); readable: termote-layout is of Termote's schema (else no PUT
// changes it); changeable: this request may change it (canGrant).
type hcLayoutSource struct {
	Supported  bool   `json:"supported"`
	Source     string `json:"source,omitempty"`
	Readable   bool   `json:"readable"`
	Changeable bool   `json:"changeable"`
}

// hcSourceWord is the word the route uses for l's source: "" for one
// Termote does not know (never its own text).
func hcSourceWord(l *hcLayout) string {
	switch hcModeOf(l) {
	case hcModeTermote:
		return hcSourceTermote
	case hcModeApp:
		return hcSourceApp
	}
	return ""
}

// layoutSource reads termote-layout now.
func (m *hcMux) layoutSource(ctx context.Context) (hcLayoutSource, error) {
	conn, err := m.conn(ctx)
	if err != nil {
		return hcLayoutSource{}, err
	}
	var cur hcDocValue
	if err := conn.call(ctx, hcDocGetParams{Name: hcOwnDoc}, &cur); err != nil {
		return hcLayoutSource{}, hcError(err)
	}
	out := hcLayoutSource{Supported: true}
	if l, err := parseHcLayout(cur.Value); err == nil {
		out.Readable, out.Source = true, hcSourceWord(l)
	}
	return out, nil
}

// setLayoutSource writes source ("termote" or "herdr-app") into
// termote-layout, keeping its layout and seeded mark, over the version read;
// the state takes it at once, so the snapshot and the caps follow. wrote:
// the document changed (the same source writes nothing). A termote-layout of
// another schema is not written over (errHcOwnUnknown); one naming a source
// Termote does not know is. Set to Termote and never seeded, the layout is
// made from herdr-app's (seedOwnLayout).
func (m *hcMux) setLayoutSource(ctx context.Context, source string) (wrote bool, err error) {
	want := ""
	if source == hcSourceApp {
		want = hcSourceApp
	}
	seed := false
	err = m.writeDoc(ctx, hcOwnDoc, func(_ context.Context, _ *hcConn, cur hcDocValue) (json.RawMessage, func(uint64), error) {
		wrote, seed = false, false
		l, err := parseHcLayout(cur.Value)
		if err != nil {
			return nil, nil, errHcOwnUnknown
		}
		if hcSourceWord(l) == source {
			return nil, nil, errHcDocSame
		}
		next := hcLayoutClone(l)
		next.Source = want
		value, err := json.Marshal(next)
		if err != nil {
			return nil, nil, err
		}
		return value, func(version uint64) {
			m.state.setOwn(version, next, false, false)
			wrote, seed = true, want == "" && !next.Seeded
		}, nil
	})
	if err != nil {
		return false, err
	}
	if seed {
		if conn, err := m.conn(ctx); err == nil {
			m.seedOwnLayout(m.ctx, conn)
		}
	}
	return wrote, nil
}

// registerHcLayoutSourceRoute serves GET and PUT /api/mux/hc/layout-source;
// on any other backend GET says it is not supported.
func registerHcLayoutSourceRoute(mux *http.ServeMux, m Mux) {
	hc, _ := m.(*hcMux)
	mux.HandleFunc("/api/mux/hc/layout-source", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodGet:
			if hc == nil || isViewOnly(r) {
				jsonOK(w, hcLayoutSource{})
				return
			}
			out, err := hc.layoutSource(ctx)
			if err != nil {
				muxError(w, m, "hc layout source", err)
				return
			}
			out.Changeable = canGrant(r)
			jsonOK(w, out)
		case http.MethodPut:
			if !requireWriteRole(w, r) {
				return
			}
			var in struct {
				Source string `json:"source"`
			}
			if !decodeJSONMax(w, r, &in, hcLayoutSourceBody) {
				return
			}
			if in.Source != hcSourceTermote && in.Source != hcSourceApp {
				jsonError(w, "source must be termote or herdr-app", http.StatusBadRequest)
				return
			}
			if !canGrant(r) {
				writeCoded(w, errHcConfigBrowserOnly)
				return
			}
			if hc == nil {
				muxError(w, m, "hc layout source", errUnsupported)
				return
			}
			wrote, err := hc.setLayoutSource(ctx, in.Source)
			if err != nil {
				muxError(w, m, "hc layout source", err)
				return
			}
			if wrote {
				by, via := auditWho(r)
				auditf("hc_layout_source", "source", in.Source, "by", by, "via", via)
			}
			out, err := hc.layoutSource(ctx)
			if err != nil {
				muxError(w, m, "hc layout source", err)
				return
			}
			out.Changeable = true
			jsonOK(w, out)
		default:
			w.Header().Set("Allow", "GET, PUT")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}
