package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// The host's CLI reaches the container's server without a password: it runs
// `<runtime> exec -i <container> /usr/local/bin/termote socket-request
// <method> <path>` (cli_socket_request.go), which sends the request over the
// container's own CLI socket (container_socket.go). What comes back is
// treated as untrusted: code running in the container (as root on rootless
// docker and on Windows) can print anything there. It must be one JSON
// object of the expected shape, is bounded in size, and every string in its
// body loses its control characters before anything prints it.

const (
	// containerExecTimeout bounds one exec, the runtime's start included.
	containerExecTimeout = 15 * time.Second
	// containerOutputMax is the most of exec's output read.
	containerOutputMax = 64 << 10
	// containerExe is Termote's path in the image (Dockerfile).
	containerExe = "/usr/local/bin/termote"
)

// healthOldContainer is containerRequest's code for a container running an
// image from before socket-request.
const healthOldContainer = -6

// oldContainerMsg explains healthOldContainer.
const oldContainerMsg = "the container runs an older Termote, which the CLI reaches only with a password it no longer keeps; update it with: termote container up"

// transportExec is how the CLI reached the container's server.
const transportExec = "exec"

// containerExec runs name args with stdin, returning stdout and stderr; it
// stops the command after timeout and fails once stdout passes max bytes.
// Tests replace it.
var containerExec = func(stdin []byte, name string, args ...string) (stdout, stderr []byte, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), containerExecTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	out := &limitedBuffer{max: containerOutputMax}
	errOut := &limitedBuffer{max: 4 << 10}
	cmd.Stdout, cmd.Stderr = out, errOut
	err = cmd.Run()
	if out.over {
		err = fmt.Errorf("its answer is longer than %d bytes", containerOutputMax)
	}
	return out.Bytes(), errOut.Bytes(), err
}

// isContainerPort reports whether the server on port is the saved
// container's: its saved port, unless the native server, registered, is
// saved on that port too.
func (c *cli) isContainerPort(saved *savedConfig, port int) bool {
	if saved == nil || saved.Container == nil || saved.Container.Port != port {
		return false
	}
	return port != c.savedPort(saved) || c.installedSupervisor() == nil
}

// serverRequest sends method path to the server on port: the container's
// through containerRequest, the native server's through localRequest.
func (c *cli) serverRequest(saved *savedConfig, port int, method, path string, body []byte) (resp *http.Response, code int, via string) {
	if c.isContainerPort(saved, port) {
		resp, code = c.containerRequest(method, path, body)
		return resp, code, transportExec
	}
	return c.localRequest(port, method, path, body)
}

// containerRequest sends method path (body as JSON when not nil) to the
// container's server through socket-request. code is the answer's status, 0
// when the container does not answer (not running, no runtime), or
// healthOldContainer; resp, whose body the caller closes, is nil then.
func (c *cli) containerRequest(method, path string, body []byte) (resp *http.Response, code int) {
	rt := c.containerRuntime()
	if rt == "" {
		return nil, 0
	}
	if len(body) > socketRequestBodyMax {
		return nil, 0
	}
	stdout, stderr, err := containerExec(body, rt, "exec", "-i", containerName, containerExe, "socket-request", method, path)
	if err != nil {
		if strings.Contains(string(stderr), "unknown command: socket-request") {
			return nil, healthOldContainer
		}
		return nil, 0
	}
	status, answer, err := parseContainerAnswer(stdout)
	if err != nil {
		return nil, 0
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(answer)), Header: http.Header{}}, status
}

// parseContainerAnswer reads socket-request's line: exactly one JSON object
// with a status code and maybe a body, which is returned with the control
// characters of its strings removed.
func parseContainerAnswer(out []byte) (status int, body []byte, err error) {
	var a struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return 0, nil, fmt.Errorf("unexpected answer from the container: %w", err)
	}
	if dec.More() {
		return 0, nil, errors.New("unexpected answer from the container: more than one value")
	}
	if a.Status < 100 || a.Status > 599 {
		return 0, nil, fmt.Errorf("unexpected status %d from the container", a.Status)
	}
	if len(a.Body) == 0 || string(a.Body) == "null" {
		return a.Status, nil, nil
	}
	clean, err := stripControlJSON(a.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("unexpected answer from the container: %w", err)
	}
	return a.Status, clean, nil
}

// stripControlJSON re-encodes a JSON value with every control character
// removed from its strings and keys, so nothing the container sends can
// drive the terminal the CLI prints it to.
func stripControlJSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return json.Marshal(stripControlValue(v))
}

func stripControlValue(v any) any {
	switch v := v.(type) {
	case string:
		return stripControlText(v)
	case []any:
		for i := range v {
			v[i] = stripControlValue(v[i])
		}
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[stripControlText(k)] = stripControlValue(e)
		}
		return out
	}
	return v
}

// stripControlText removes control characters and invalid UTF-8 from s.
func stripControlText(s string) string { return stripControl(strings.ToValidUTF8(s, "")) }
