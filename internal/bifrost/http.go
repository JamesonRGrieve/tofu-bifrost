// SPDX-License-Identifier: AGPL-3.0-or-later
//
// Minimal HTTP client for the Bifrost gateway config API. Bifrost's HTTP server
// (bifrost-http) exposes a REST surface under /api for managing backend providers
// (and their keys), routing, and governance/virtual-keys — the surface the
// bifrost_provider / bifrost_model_route / bifrost_virtual_key resources drive.
//
// The client is generic over that surface: it exposes Get/Post/Put/Delete over
// any /api path, with the request transport supplied as an injected Doer so the
// apply logic is unit-testable without a live gateway (a fake Doer returns
// scripted responses; *http.Client satisfies it in production). No device is ever
// contacted in a unit test.
//
// Bind gotcha (see DESIGN.md): bifrost-http honors the BIFROST_HOST env var for
// its bind address but takes the *port* via the `-port` CLI flag ONLY (default
// 8080) — BIFROST_PORT env is silently ignored. This client's base URL must
// therefore point at the port the service was actually launched with (owned by
// bifrost_package's systemd unit), not at whatever a BIFROST_PORT env implies.
package bifrost

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultPort is the Bifrost HTTP API port when none is given — the bifrost-http
// `-port` flag default. BIFROST_PORT env is NOT consulted by the binary.
const DefaultPort = 8080

const defaultHTTPTimeout = 30 * time.Second

// Doer performs an HTTP request. *http.Client satisfies it; a fake satisfies it
// in tests. This is the injected seam that keeps the client hermetic.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client is a stateless Bifrost HTTP API client. It holds a base URL, an optional
// bearer token (the gateway admin/API key), and a Doer transport. Safe for
// concurrent use.
type Client struct {
	base  string // e.g. http://192.168.1.10:8080/api
	token string // optional bearer token for the config API
	doer  Doer
}

// Config configures a Client.
type Config struct {
	// Host is the Bifrost HTTP API address (host or host:port), scheme optional.
	Host string
	// Port overrides the port in Host (0 → the port in Host, else DefaultPort).
	Port int
	// Scheme is http or https (default http; Bifrost's config API is plain HTTP).
	Scheme string
	// Token is an optional bearer token for the config API (injected from OpenBao).
	Token string
	// Timeout per request (default 30s).
	Timeout time.Duration
	// Doer overrides the HTTP transport; nil → a real *http.Client.
	Doer Doer
}

// NewClient builds a Client. It does not contact the gateway until first use.
func NewClient(c Config) *Client {
	scheme := c.Scheme
	if scheme == "" {
		scheme = "http"
	}
	host, port := splitHostPort(c.Host)
	if c.Port != 0 {
		port = fmt.Sprintf("%d", c.Port)
	}
	if port == "" {
		port = fmt.Sprintf("%d", DefaultPort)
	}
	doer := c.Doer
	if doer == nil {
		timeout := c.Timeout
		if timeout == 0 {
			timeout = defaultHTTPTimeout
		}
		doer = &http.Client{Timeout: timeout}
	}
	return &Client{
		base:  fmt.Sprintf("%s://%s:%s/api", scheme, host, port),
		token: c.Token,
		doer:  doer,
	}
}

// APIError is returned when the gateway responds with a non-2xx status.
type APIError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("bifrost %s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
}

// NotFound reports whether err is an APIError with a 404 status.
func NotFound(err error) bool {
	var ae *APIError
	if e, ok := err.(*APIError); ok {
		ae = e
	}
	return ae != nil && ae.Status == http.StatusNotFound
}

// do performs one request. path is relative to /api and must start with "/".
// body may be nil (GET/DELETE with no payload).
func (c *Client) do(method, path string, body []byte) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return nil, fmt.Errorf("bifrost %s %s: build request: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.doer.Do(req)
	if err != nil {
		return nil, fmt.Errorf("bifrost %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return nil, &APIError{Method: method, Path: path, Status: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
	}
	return raw, nil
}

// Get fetches a resource. path is relative to /api (must start with "/").
func (c *Client) Get(path string) ([]byte, error) { return c.do(http.MethodGet, path, nil) }

// Post executes a create/action command with the given JSON body (may be nil).
func (c *Client) Post(path string, body []byte) ([]byte, error) {
	return c.do(http.MethodPost, path, body)
}

// Put executes an idempotent upsert/update with the given JSON body.
func (c *Client) Put(path string, body []byte) ([]byte, error) {
	return c.do(http.MethodPut, path, body)
}

// Delete removes a resource.
func (c *Client) Delete(path string) ([]byte, error) { return c.do(http.MethodDelete, path, nil) }
