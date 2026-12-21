package oz

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"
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
	// Errors is set on invalid_request: where in the request body each
	// problem is. Not part of Error().
	Errors []FieldError
	// MinimumVersion is set on upgrade_required when the runtime names the
	// oldest client version it accepts.
	MinimumVersion string
	// RetryAfter is set on rate_limited and unavailable: how long to wait
	// before retrying. Zero when the body carried none. A delay too long for
	// time.Duration is capped at its maximum.
	RetryAfter time.Duration
}

// FieldError is one invalid spot in a request body.
type FieldError struct {
	// Path is the keys and array indexes from the body root, such as
	// turns, 0, text.
	Path []PathSegment `json:"path"`
}

// PathSegment is one step of a FieldError path: an object key, or an array
// index when IsIndex is true.
type PathSegment struct {
	Key     string
	Index   int64
	IsIndex bool
}

func (s *PathSegment) UnmarshalJSON(b []byte) error {
	var key string
	if json.Unmarshal(b, &key) == nil {
		*s = PathSegment{Key: key}
		return nil
	}
	var n float64
	if err := json.Unmarshal(b, &n); err != nil {
		return errors.New("oz: path segment is neither a key nor an index")
	}
	index, ok := wholeNumber(n)
	if !ok {
		return errors.New("oz: path segment is not a whole number")
	}
	*s = PathSegment{Index: index, IsIndex: true}
	return nil
}

func (s PathSegment) MarshalJSON() ([]byte, error) {
	if s.IsIndex {
		return json.Marshal(s.Index)
	}
	return json.Marshal(s.Key)
}

// problem is the RFC 9457 body.
type problem struct {
	Type     string `json:"type,omitempty"`
	Code     string `json:"code,omitempty"`
	Status   int    `json:"status,omitempty"`
	Title    string `json:"title,omitempty"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
	// Errors is on invalid_request only. Decoded apart from the rest, so a
	// shape this client does not know never costs the caller Code.
	Errors json.RawMessage `json:"errors,omitempty"`
	// MinimumVersion is on upgrade_required only.
	MinimumVersion string `json:"minimum_version,omitempty"`
	// RetryAfter is seconds, on rate_limited and unavailable only. A float,
	// so a whole number written as 30.0 decodes too; a fraction is ignored.
	RetryAfter float64 `json:"retry_after,omitempty"`
}

// maxSafeInteger is the largest integer the spec allows, 2^53 - 1. Every
// whole number up to it is exact in a float64.
const maxSafeInteger = 1<<53 - 1

// wholeNumber accepts a JSON number written as 3 or 3.0 within the spec's
// integer range, and refuses a fraction.
func wholeNumber(n float64) (int64, bool) {
	if n != math.Trunc(n) || math.Abs(n) > maxSafeInteger {
		return 0, false
	}
	return int64(n), true
}

func newError(method, path string, status int, body []byte) *Error {
	e := &Error{Method: method, Path: path, StatusCode: status}
	var p problem
	if json.Unmarshal(body, &p) == nil {
		e.Code = p.Code
		e.Type, e.Title, e.Detail, e.Instance = p.Type, p.Title, p.Detail, p.Instance
		e.MinimumVersion = p.MinimumVersion
		if secs, ok := wholeNumber(p.RetryAfter); ok && secs > 0 {
			if secs > math.MaxInt64/int64(time.Second) {
				e.RetryAfter = time.Duration(math.MaxInt64)
			} else {
				e.RetryAfter = time.Duration(secs) * time.Second
			}
		}
		var fields []FieldError
		if len(p.Errors) > 0 && json.Unmarshal(p.Errors, &fields) == nil {
			e.Errors = fields
		}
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
