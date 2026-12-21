package oz

import (
	"encoding/json"
	"fmt"
)

// Problem codes the /v1 routes return. Branch on Error.Code, never on Title
// or Detail. New codes can appear inside v1; treat an unknown code by its
// HTTP status.
const (
	CodeInvalidRequest       = "invalid_request"
	CodeUnauthorized         = "unauthorized"
	CodeForbidden            = "forbidden"
	CodeNotFound             = "not_found"
	CodeConflict             = "conflict"
	CodePayloadTooLarge      = "payload_too_large"
	CodeUnsupportedMediaType = "unsupported_media_type"
	CodeUpgradeRequired      = "upgrade_required"
	CodeRateLimited          = "rate_limited"
	CodeInternal             = "internal"
	CodeBadGateway           = "bad_gateway"
	CodeUnavailable          = "unavailable"
)

// Pairing claim codes. The claim route answers {"ok": false, "error": code}.
const (
	CodeHostnameMismatch     = "hostname_mismatch"
	CodeInvalidOrExpiredCode = "invalid_or_expired_code"
	CodeTooManyAttempts      = "too_many_attempts"
)

// Error is a non-2xx response. On /v1 the body is an RFC 9457
// application/problem+json document and Code is its stable code. Code is
// empty when the body carried none.
type Error struct {
	Method     string
	Path       string
	StatusCode int
	Code       string
	Type       string
	Title      string
	// Detail is the runtime's explanation for this one response. Not part of
	// Error(), and not stable: do not branch on it.
	Detail   string
	Instance string
}

// problem is the RFC 9457 body, plus the pairing route's {"error": code}.
type problem struct {
	Type     string `json:"type,omitempty"`
	Code     string `json:"code,omitempty"`
	Status   int    `json:"status,omitempty"`
	Title    string `json:"title,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
	Legacy   string `json:"error,omitempty"`
}

func newError(method, path string, status int, body []byte) *Error {
	e := &Error{Method: method, Path: path, StatusCode: status}
	var p problem
	if json.Unmarshal(body, &p) == nil {
		e.Code = p.Code
		if e.Code == "" {
			e.Code = p.Legacy
		}
		e.Type, e.Title, e.Detail, e.Instance = p.Type, p.Title, p.Detail, p.Instance
	}
	return e
}

// Error names the route, status and code. It never quotes the response body,
// so it is safe to log.
func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("oz: %s %s: HTTP %d", e.Method, e.Path, e.StatusCode)
	}
	return fmt.Sprintf("oz: %s %s: HTTP %d %s", e.Method, e.Path, e.StatusCode, e.Code)
}
