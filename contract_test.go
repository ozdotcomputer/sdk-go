package oz

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The fixtures are runtime bodies encoded through the HttpApi contract (see
// testdata/contract/SOURCE). Every fixture must be listed below, so a new
// fixture cannot be skipped by accident.

// v1Fixtures decode into this module's types with unknown fields refused,
// then re-encode to the same JSON.
var v1Fixtures = map[string]func() any{
	"audio-meta":            func() any { return &AudioMeta{} },
	"audio-uploaded":        func() any { return &AudioUploaded{} },
	"transcripts-request":   func() any { return &Transcripts{} },
	"transcripts-accepted":  func() any { return &TranscriptsAccepted{} },
	"transcripts-duplicate": func() any { return &TranscriptsAccepted{} },
	"transcripts-conflict":  func() any { return &problem{} },
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "contract", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEveryFixtureIsListed(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "contract", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no fixtures found")
	}
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		if _, ok := v1Fixtures[name]; !ok {
			t.Errorf("fixture %s is not in v1Fixtures", name)
		}
	}
}

func TestV1FixturesDecodeAndRoundTrip(t *testing.T) {
	for name, target := range v1Fixtures {
		t.Run(name, func(t *testing.T) {
			raw := readFixture(t, name)
			v := target()
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(v); err != nil {
				t.Fatalf("decode into %T: %v", v, err)
			}
			encoded, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var want, got map[string]any
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("round trip drifted\n got %s\nwant %s", encoded, raw)
			}
		})
	}
}

func TestConflictFixtureIsAnError(t *testing.T) {
	err := newError("POST", "/v1/transcripts", 409, readFixture(t, "transcripts-conflict"))
	if err.Code != CodeConflict || err.Type != "https://oz.computer/problems/conflict" {
		t.Fatalf("got %+v", err)
	}
	if strings.Contains(err.Error(), err.Detail) {
		t.Fatalf("Error() quotes the detail: %s", err)
	}
}

// The fields some problems add beyond the RFC 9457 base. None of them, nor
// the detail, appears in Error().
func TestProblemExtraFields(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		check  func(*Error) bool
	}{
		{"invalid_request errors", 400,
			`{"type":"https://oz.computer/problems/invalid_request","code":"invalid_request","status":400,"detail":"THISISAVERYLONGANDVERYOBVIOUSTESTDETAIL","errors":[{"path":["turns",0,"text"]},{"path":[]}]}`,
			func(e *Error) bool {
				want := []FieldError{
					{Path: []PathSegment{{Key: "turns"}, {Index: 0, IsIndex: true}, {Key: "text"}}},
					{Path: []PathSegment{}},
				}
				return e.Code == CodeInvalidRequest && reflect.DeepEqual(e.Errors, want)
			}},
		{"upgrade_required minimum_version", 426,
			`{"type":"https://oz.computer/problems/upgrade_required","code":"upgrade_required","status":426,"minimum_version":"99.99.99-THISISAFAKEVERSION"}`,
			func(e *Error) bool {
				return e.Code == CodeUpgradeRequired && e.MinimumVersion == "99.99.99-THISISAFAKEVERSION"
			}},
		{"rate_limited retry_after", 429,
			`{"type":"https://oz.computer/problems/rate_limited","code":"rate_limited","status":429,"retry_after":30}`,
			func(e *Error) bool { return e.Code == CodeRateLimited && e.RetryAfter == 30*time.Second }},
		{"unavailable retry_after", 503,
			`{"type":"https://oz.computer/problems/unavailable","code":"unavailable","status":503,"retry_after":5}`,
			func(e *Error) bool { return e.Code == CodeUnavailable && e.RetryAfter == 5*time.Second }},
		{"retry_after written as 30.0", 429,
			`{"type":"https://oz.computer/problems/rate_limited","code":"rate_limited","retry_after":30.0}`,
			func(e *Error) bool { return e.Code == CodeRateLimited && e.RetryAfter == 30*time.Second }},
		{"retry_after past time.Duration is capped", 503,
			`{"type":"https://oz.computer/problems/unavailable","code":"unavailable","retry_after":9007199254740991}`,
			func(e *Error) bool { return e.Code == CodeUnavailable && e.RetryAfter == time.Duration(math.MaxInt64) }},
		{"fractional retry_after is dropped, code kept", 429,
			`{"type":"https://oz.computer/problems/rate_limited","code":"rate_limited","retry_after":1.5}`,
			func(e *Error) bool { return e.Code == CodeRateLimited && e.RetryAfter == 0 }},
		{"large and decimal path indexes", 400,
			`{"type":"https://oz.computer/problems/invalid_request","code":"invalid_request","errors":[{"path":["turns",9007199254740991,"words",2.0]}]}`,
			func(e *Error) bool {
				want := []FieldError{{Path: []PathSegment{
					{Key: "turns"}, {Index: 9007199254740991, IsIndex: true}, {Key: "words"}, {Index: 2, IsIndex: true},
				}}}
				return e.Code == CodeInvalidRequest && reflect.DeepEqual(e.Errors, want)
			}},
		{"absent fields stay zero", 409,
			string(readFixture(t, "transcripts-conflict")),
			func(e *Error) bool {
				return e.Code == CodeConflict && e.Errors == nil && e.MinimumVersion == "" && e.RetryAfter == 0
			}},
		{"unknown errors shape keeps the code", 400,
			`{"type":"https://oz.computer/problems/invalid_request","code":"invalid_request","errors":[{"path":[true]}]}`,
			func(e *Error) bool { return e.Code == CodeInvalidRequest && e.Errors == nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := newError("POST", "/v1/transcripts", tc.status, []byte(tc.body))
			if !tc.check(err) {
				t.Fatalf("got %+v", err)
			}
			want := fmt.Sprintf("oz: POST /v1/transcripts: HTTP %d %s", tc.status, err.Code)
			if err.Error() != want {
				t.Fatalf("Error() = %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestPathSegmentRoundTrip(t *testing.T) {
	raw := []byte(`["turns",0,"text",12]`)
	var path []PathSegment
	if err := json.Unmarshal(raw, &path); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, raw) {
		t.Fatalf("round trip drifted\n got %s\nwant %s", encoded, raw)
	}
}
