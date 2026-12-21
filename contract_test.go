package oz

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
