package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"time"
)

// `termote socket-request <method> <path>` runs in the container, started by
// the host's CLI with `<runtime> exec -i` (cli_container_request.go), never
// by hand. It sends one request of a fixed list over the container's CLI
// socket (container_socket.go), the body read from stdin, and prints one
// JSON line: {"status": <code>, "body": <the answer, when JSON>}. The list
// keeps it from being a way to any route: only what the host's CLI asks of
// the container.

// socketRequestRoute is a request socket-request sends.
type socketRequestRoute struct {
	method string
	path   *regexp.Regexp
}

// socketRequestRoutes are health and host stats (status, url, container
// status, container up's wait), the paired devices (devices, pair, devices
// revoke), the signed-in browsers (signins) and a sign-in link (url --open).
var socketRequestRoutes = []socketRequestRoute{
	{http.MethodGet, regexp.MustCompile(`^/api/mux/health$`)},
	{http.MethodGet, regexp.MustCompile(`^/api/mux/system$`)},
	{http.MethodGet, regexp.MustCompile(`^/api/mux/devices$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/mux/devices/pair$`)},
	{http.MethodDelete, regexp.MustCompile(`^/api/mux/devices/[A-Za-z0-9_-]{1,128}$`)},
	{http.MethodGet, regexp.MustCompile(`^/api/mux/signins$`)},
	{http.MethodDelete, regexp.MustCompile(`^/api/mux/signins$`)},
	{http.MethodDelete, regexp.MustCompile(`^/api/mux/signins/[A-Za-z0-9_-]{1,128}$`)},
	{http.MethodPost, regexp.MustCompile(`^` + loginLinksRoute + `$`)},
}

// socketRequestAllowed reports whether socket-request sends method path.
func socketRequestAllowed(method, path string) bool {
	for _, r := range socketRequestRoutes {
		if r.method == method && r.path.MatchString(path) {
			return true
		}
	}
	return false
}

const (
	// socketRequestBodyMax is the largest body socket-request sends.
	socketRequestBodyMax = 4 << 10
	// socketRequestAnswerMax is the largest answer body it reads; the host
	// reads at most containerOutputMax of what it prints.
	socketRequestAnswerMax = 48 << 10
	// socketRequestTimeout bounds the whole request.
	socketRequestTimeout = 10 * time.Second
)

// socketRequestOutput is the line socket-request prints.
type socketRequestOutput struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body,omitempty"`
}

func (c *cli) cmdSocketRequest(args []string) error {
	dir := os.Getenv("TERMOTE_CONTAINER_CLI_SOCKET_DIR")
	if !envInContainer() || dir == "" {
		return errors.New("socket-request runs only in the container that termote container up started (never by hand)")
	}
	if len(args) != 2 {
		return usageError("socket-request takes a method and a path")
	}
	method, path := args[0], args[1]
	if !socketRequestAllowed(method, path) {
		return fmt.Errorf("socket-request does not send %s %s", method, path)
	}
	body, err := io.ReadAll(io.LimitReader(c.in, socketRequestBodyMax+1))
	if err != nil {
		return err
	}
	if len(body) > socketRequestBodyMax {
		return fmt.Errorf("socket-request: the body is longer than %d bytes", socketRequestBodyMax)
	}
	conn, err := dialSocketOS(dir, containerCLISocketName)
	if err != nil {
		return fmt.Errorf("the container's server does not answer on its CLI socket: %w", err)
	}
	out, err := sendOnConn(conn, method, path, body)
	if err != nil {
		return err
	}
	return json.NewEncoder(c.out).Encode(out)
}

// sendOnConn sends method path with body over conn, which it closes, and
// reads the answer.
func sendOnConn(conn net.Conn, method, path string, body []byte) (socketRequestOutput, error) {
	used := false
	tr := &http.Transport{DisableKeepAlives: true,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if used {
				return nil, errors.New("connection already used")
			}
			used = true
			return conn, nil
		}}
	// Closed here whether or not the transport took it.
	defer conn.Close()
	var rd io.Reader
	if len(body) > 0 {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "http://"+localSocketHost+path, rd)
	if err != nil {
		return socketRequestOutput{}, err
	}
	if len(body) > 0 || isWriteMethod(method) {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: socketRequestTimeout, Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return socketRequestOutput{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, socketRequestAnswerMax+1))
	if err != nil {
		return socketRequestOutput{}, err
	}
	if len(data) > socketRequestAnswerMax {
		return socketRequestOutput{}, fmt.Errorf("the answer is longer than %d bytes", socketRequestAnswerMax)
	}
	out := socketRequestOutput{Status: resp.StatusCode}
	if json.Valid(data) {
		out.Body = data
	}
	return out, nil
}
