// Package oz is a client for the Oz /v1 device wire: audio upload, transcript
// upload, heartbeat and device config.
//
// One Client talks to one runtime as one device. The device token comes from
// the runtime: a group admin adds the device and sees its token once. The
// client sends only what you pass it, plus a User-Agent naming this module and
// its version.
package oz

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Version is this module's version. Release tags are "v" + Version.
const Version = "1.0.0"

// UserAgent is sent on every request. It names the client and nothing else.
const UserAgent = "sdk-go/" + Version

// maxResponseBytes caps how much of a response body the client reads.
const maxResponseBytes = 1 << 20

// Client calls one runtime as one paired device. It is safe for concurrent use.
type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

// Option configures a Client.
type Option func(*options)

type options struct {
	http *http.Client
}

// WithHTTPClient sets the HTTP client. The default has a two minute timeout,
// sized for an audio upload on a slow link. Pass a context deadline for a
// tighter bound on one call.
func WithHTTPClient(c *http.Client) Option {
	return func(o *options) { o.http = c }
}

func buildOptions(opts []Option) options {
	o := options{}
	for _, opt := range opts {
		opt(&o)
	}
	if o.http == nil {
		o.http = &http.Client{Timeout: 2 * time.Minute}
	}
	return o
}

// New returns a client for the runtime at baseURL, authenticated with the
// device token the runtime issued for this device. baseURL must use https; http is accepted only
// for localhost and loopback addresses.
func New(baseURL, deviceToken string, opts ...Option) (*Client, error) {
	base, err := checkBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	secret := strings.TrimSpace(deviceToken)
	if secret == "" {
		return nil, fmt.Errorf("oz: device token is required")
	}
	o := buildOptions(opts)
	return &Client{baseURL: base, secret: secret, http: o.http}, nil
}

// checkBaseURL refuses anything but https, except on loopback, so a device
// token never crosses a network in the clear.
func checkBaseURL(raw string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("oz: base URL must be a full URL, got %q", raw)
	}
	switch u.Scheme {
	case "https":
		return base, nil
	case "http":
		h := u.Hostname()
		if h == "localhost" {
			return base, nil
		}
		if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
			return base, nil
		}
		return "", fmt.Errorf("oz: base URL must use https (http is only allowed for localhost), got %q", raw)
	default:
		return "", fmt.Errorf("oz: base URL must use https, got %q", raw)
	}
}

// doJSON sends body as JSON (nil sends no body) and decodes a 2xx response
// into out. Any other status is an *Error.
func (c *Client) doJSON(ctx context.Context, method, path string, body, out any) error {
	req, err := c.jsonRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	return c.send(req, out)
}

func (c *Client) jsonRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// send adds auth and decodes the response.
func (c *Client) send(req *http.Request, out any) error {
	req.Header.Set("Authorization", "Bearer "+c.secret)
	return do(c.http, req, out)
}

func do(hc *http.Client, req *http.Request, out any) error {
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json, application/problem+json")
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return newError(req.Method, req.URL.Path, res.StatusCode, raw)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("oz: %s %s: decode response: %w", req.Method, req.URL.Path, err)
	}
	return nil
}
