package core

import (
	"context"
	"net/http"
)

// The routes of Settings > Machines, Skills and the logs card (machines.go, logs.go,
// skills.go), each with the token and the page's own Origin, answered
// no-store, a body at most machinesBodyMax with no other field:
//
//   - GET /desktop/machines: the machines and their status (never an
//     alias), and the alias being added.
//   - POST /desktop/machines/scan {alias}: the add's first steps, each after
//     a native dialog ({asked:false} after Cancel), then its check.
//   - POST /desktop/machines/check {}: the check of the machine being added,
//     again; {cancel:true} forgets it.
//   - POST /desktop/machines/add {label}: each question in a native dialog,
//     then the add ({added:false} after a no).
//   - POST /desktop/machines/remove {id}: after a native dialog.
//   - POST /desktop/machines/enabled {id, enabled}: disables a machine, or
//     enables it again, without a dialog.
//   - GET /desktop/machines/hosts: the Host names of the target's
//     ~/.ssh/config not added yet, to offer as an alias (names only).
//   - GET /desktop/machines/user-key, POST /desktop/machines/user-key {}:
//     the user's public SSH key; POST makes one after a native dialog when
//     there is none.
//   - GET /desktop/logs, POST /desktop/logs/clean {}, GET /desktop/skills,
//     POST /desktop/skills {agent, action}: logs.go, skills.go.
//
// Errors are {error, code}: busy (409) while another change of the target
// runs, the code of a PhoneError, cli_refused (502) with the CLI's line,
// else failed (502).

// ToolsAPI is what the routes run; nil answers them 503.
type ToolsAPI struct {
	Machines      func(ctx context.Context) (MachineList, error)
	ScanMachine   func(ctx context.Context, alias string) (MachineCheck, error)
	CheckMachine  func(ctx context.Context, cancel bool) (MachineCheck, error)
	AddMachine    func(ctx context.Context, label string) (MachineAdded, error)
	RemoveMachine func(ctx context.Context, id string) (MachineRemoved, error)
	EnableMachine func(ctx context.Context, id string, on bool) (MachineEnabled, error)
	UserKey       func(ctx context.Context, create bool) (UserKey, error)
	MachineHosts  func(ctx context.Context) (MachineHosts, error)
	Logs          func(ctx context.Context, which string, lines int) (LogsAnswer, error)
	CleanLogs     func(ctx context.Context) (LogsCleaned, error)
	Skills        func(ctx context.Context) (SkillsStatus, error)
	ChangeSkill   func(ctx context.Context, r SkillsRequest) (SkillsStatus, error)
}

// toolRoutes are the paths with the method each takes ("" for GET and
// POST).
var toolRoutes = map[string]string{
	"/desktop/machines":          http.MethodGet,
	"/desktop/machines/scan":     http.MethodPost,
	"/desktop/machines/check":    http.MethodPost,
	"/desktop/machines/add":      http.MethodPost,
	"/desktop/machines/remove":   http.MethodPost,
	"/desktop/machines/enabled":  http.MethodPost,
	"/desktop/machines/user-key": "",
	"/desktop/machines/hosts":    http.MethodGet,
	"/desktop/logs":              http.MethodGet,
	"/desktop/logs/clean":        http.MethodPost,
	"/desktop/skills":            "",
}

func (p *Proxy) serveTools(w http.ResponseWriter, r *http.Request) {
	api := p.Tools
	if api == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot reach this Termote")
		return
	}
	want := toolRoutes[r.URL.Path]
	if want == "" && r.Method != http.MethodGet && r.Method != http.MethodPost || want != "" && r.Method != want {
		w.Header().Set("Allow", cmpOr(want, "GET, POST"))
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var ans any
	var err error
	if r.Method == http.MethodGet {
		switch r.URL.Path {
		case "/desktop/machines":
			ans, err = api.Machines(r.Context())
		case "/desktop/machines/user-key":
			ans, err = api.UserKey(r.Context(), false)
		case "/desktop/machines/hosts":
			ans, err = api.MachineHosts(r.Context())
		case "/desktop/logs":
			which, lines, qerr := LogsQuery(r.URL.Query().Get("which"), r.URL.Query().Get("lines"))
			if qerr != nil {
				writeToolError(w, qerr)
				return
			}
			ans, err = api.Logs(r.Context(), which, lines)
		default: // /desktop/skills
			ans, err = api.Skills(r.Context())
		}
		writeToolAnswer(w, ans, err)
		return
	}
	var body struct {
		Alias   *string `json:"alias,omitempty"`
		Label   *string `json:"label,omitempty"`
		ID      *string `json:"id,omitempty"`
		Enabled *bool   `json:"enabled,omitempty"`
		Cancel  bool    `json:"cancel,omitempty"`
		Agent   string  `json:"agent,omitempty"`
		Action  string  `json:"action,omitempty"`
	}
	if !readToolBody(r, &body) {
		writeJSONError(w, http.StatusBadRequest, "bad request body")
		return
	}
	switch r.URL.Path {
	case "/desktop/machines/scan":
		if body.Alias == nil {
			writeToolError(w, errMachineAlias)
			return
		}
		ans, err = api.ScanMachine(r.Context(), *body.Alias)
	case "/desktop/machines/check":
		ans, err = api.CheckMachine(r.Context(), body.Cancel)
	case "/desktop/machines/add":
		label := ""
		if body.Label != nil {
			label = *body.Label
		}
		ans, err = api.AddMachine(r.Context(), label)
	case "/desktop/machines/remove":
		if body.ID == nil {
			writeToolError(w, errMachineID)
			return
		}
		ans, err = api.RemoveMachine(r.Context(), *body.ID)
	case "/desktop/machines/enabled":
		if body.ID == nil || body.Enabled == nil {
			writeToolError(w, errMachineID)
			return
		}
		ans, err = api.EnableMachine(r.Context(), *body.ID, *body.Enabled)
	case "/desktop/machines/user-key":
		ans, err = api.UserKey(r.Context(), true)
	case "/desktop/logs/clean":
		ans, err = api.CleanLogs(r.Context())
	default: // /desktop/skills
		ans, err = api.ChangeSkill(r.Context(), SkillsRequest{Agent: body.Agent, Action: body.Action})
	}
	writeToolAnswer(w, ans, err)
}

// readToolBody reads one JSON object of v's fields only, at most
// machinesBodyMax.
func readToolBody(r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(nil, r.Body, machinesBodyMax)
	return readPhoneBody(r, v)
}

func writeToolAnswer(w http.ResponseWriter, ans any, err error) {
	if err != nil {
		writeToolError(w, err)
		return
	}
	writeJSON(w, ans)
}

func writeToolError(w http.ResponseWriter, err error) {
	if IsBusy(err) {
		writeJSONCode(w, http.StatusConflict, "busy", err.Error())
		return
	}
	writePhoneError(w, err)
}
