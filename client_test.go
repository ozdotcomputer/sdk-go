package oz

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const testSecret = "THISISAVERYLONGANDVERYOBVIOUSTESTVALUE"

type seen struct {
	method, path string
	header       http.Header
	body         []byte
	form         map[string][]byte
	formTypes    map[string]string
}

// server answers every request with status and body, and records the request.
func server(t *testing.T, status int, contentType string, body []byte) (*httptest.Server, *seen) {
	t.Helper()
	got := &seen{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.header = r.Method, r.URL.Path, r.Header.Clone()
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			mr, err := r.MultipartReader()
			if err != nil {
				t.Error(err)
				return
			}
			got.form, got.formTypes = map[string][]byte{}, map[string]string{}
			for {
				p, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Error(err)
					return
				}
				b, _ := io.ReadAll(p)
				got.form[p.FormName()] = b
				got.formTypes[p.FormName()] = p.Header.Get("Content-Type")
			}
		} else {
			got.body, _ = io.ReadAll(r.Body)
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func newTestClient(t *testing.T, url string) *Client {
	t.Helper()
	c, err := New(url, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// Only auth, the User-Agent and content negotiation go on the wire. No
// runtime id, hostname or other device detail rides in headers on /v1.
func assertHeaders(t *testing.T, h http.Header) {
	t.Helper()
	if got := h.Get("Authorization"); got != "Bearer "+testSecret {
		t.Errorf("Authorization = %q", got)
	}
	if got := h.Get("User-Agent"); got != UserAgent {
		t.Errorf("User-Agent = %q", got)
	}
	for _, k := range []string{"X-Runtime-Id", "X-Household-Id", "X-Device-Hostname", "X-Device-Secret"} {
		if h.Get(k) != "" {
			t.Errorf("unexpected header %s", k)
		}
	}
}

func TestUserAgentIsContentFree(t *testing.T) {
	if !regexp.MustCompile(`^sdk-go/\d+\.\d+\.\d+$`).MatchString(UserAgent) {
		t.Fatalf("User-Agent %q is not sdk-go/X.Y.Z", UserAgent)
	}
}

func TestNewRefusesPlainHTTP(t *testing.T) {
	for _, u := range []string{"http://runtime.example.test", "ftp://runtime.example.test", "runtime.example.test", ""} {
		if _, err := New(u, testSecret); err == nil {
			t.Errorf("New(%q) accepted", u)
		}
	}
	for _, u := range []string{"https://runtime.example.test/", "http://localhost:8080", "http://127.0.0.1:1", "http://[::1]:1"} {
		if _, err := New(u, testSecret); err != nil {
			t.Errorf("New(%q): %v", u, err)
		}
	}
	if _, err := New("https://runtime.example.test", " "); err == nil {
		t.Error("New accepted a blank secret")
	}
}

func TestUploadAudio(t *testing.T) {
	srv, got := server(t, 200, "application/json", readFixture(t, "audio-uploaded"))
	var meta AudioMeta
	if err := json.Unmarshal(readFixture(t, "audio-meta"), &meta); err != nil {
		t.Fatal(err)
	}
	data := []byte("THISISAVERYLONGANDVERYOBVIOUSTESTAUDIOBODY")
	ack, err := newTestClient(t, srv.URL).UploadAudio(context.Background(), Audio{Filename: "chunk.opus", Data: data}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if ack.ChunkID != "00000000-0000-7000-8000-0000000000c0" || ack.Duplicate {
		t.Fatalf("ack = %+v", ack)
	}
	if got.method != http.MethodPost || got.path != "/v1/audio" {
		t.Fatalf("%s %s", got.method, got.path)
	}
	assertHeaders(t, got.header)
	if string(got.form["audio"]) != string(data) || got.formTypes["audio"] != "audio/opus" {
		t.Fatalf("audio part = %q (%s)", got.form["audio"], got.formTypes["audio"])
	}
	if got.formTypes["meta"] != "application/json" {
		t.Fatalf("meta part type = %q", got.formTypes["meta"])
	}
	var sent AudioMeta
	if err := json.Unmarshal(got.form["meta"], &sent); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	meta.ContentSHA256 = hex.EncodeToString(sum[:])
	if !reflect.DeepEqual(sent, meta) {
		t.Fatalf("meta = %+v, want %+v", sent, meta)
	}
}

func TestUploadAudioRefusesEmpty(t *testing.T) {
	c := newTestClient(t, "http://127.0.0.1:1")
	if _, err := c.UploadAudio(context.Background(), Audio{}, AudioMeta{}); err == nil {
		t.Fatal("empty audio accepted")
	}
}

func TestSendTranscriptsSendsTheContractBody(t *testing.T) {
	srv, got := server(t, 200, "application/json", readFixture(t, "transcripts-accepted"))
	want := readFixture(t, "transcripts-request")
	var body Transcripts
	if err := json.Unmarshal(want, &body); err != nil {
		t.Fatal(err)
	}
	res, err := newTestClient(t, srv.URL).SendTranscripts(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if res.ChunkID == "" || res.Appended != 2 || res.TurnsCount != 2 || res.Duplicate {
		t.Fatalf("res = %+v", res)
	}
	if got.method != http.MethodPost || got.path != "/v1/transcripts" {
		t.Fatalf("%s %s", got.method, got.path)
	}
	assertHeaders(t, got.header)
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if got.header.Get("Idempotency-Key") != "" {
		t.Fatal("Idempotency-Key sent; the runtime dedupes on capture start and stream")
	}
	var a, b any
	_ = json.Unmarshal(want, &a)
	_ = json.Unmarshal(got.body, &b)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("body drifted\n got %s\nwant %s", got.body, want)
	}
}

func TestSendTranscriptsConflict(t *testing.T) {
	srv, _ := server(t, 409, "application/problem+json", readFixture(t, "transcripts-conflict"))
	var body Transcripts
	_ = json.Unmarshal(readFixture(t, "transcripts-request"), &body)
	_, err := newTestClient(t, srv.URL).SendTranscripts(context.Background(), body)
	var oe *Error
	if !errors.As(err, &oe) || oe.StatusCode != 409 || oe.Code != CodeConflict {
		t.Fatalf("err = %#v", err)
	}
	if want := "oz: POST /v1/transcripts: HTTP 409 conflict"; err.Error() != want {
		t.Fatalf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestTranscriptsValidate(t *testing.T) {
	var ok Transcripts
	_ = json.Unmarshal(readFixture(t, "transcripts-request"), &ok)
	if err := ok.Validate(); err != nil {
		t.Fatalf("fixture body invalid: %v", err)
	}
	for name, mutate := range map[string]func(*Transcripts){
		"no turns":       func(b *Transcripts) { b.Turns = nil },
		"too many turns": func(b *Transcripts) { b.Turns = make([]TranscriptTurn, MaxTurns+1) },
		"zero duration":  func(b *Transcripts) { b.DurationMs = 0 },
		"no start":       func(b *Transcripts) { b.CaptureStart = CaptureStart{} },
		"local no zone":  func(b *Transcripts) { b.CaptureStart = CaptureStart{Kind: CaptureLocal, At: "2026-12-08T09:15:00"} },
		"blank text":     func(b *Transcripts) { b.Turns[0].Text = "  " },
		"end before start": func(b *Transcripts) {
			b.Turns[0].StartMs, b.Turns[0].EndMs = 10, 5
		},
	} {
		b := ok
		b.Turns = append([]TranscriptTurn(nil), ok.Turns...)
		mutate(&b)
		if err := b.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSendHeartbeat(t *testing.T) {
	srv, got := server(t, 200, "application/json", []byte(`{"device_id":"device-1","hostname":"oz-pi-example","last_seen_at":"2026-11-30T12:00:00.000Z","new_field":1}`))
	res, err := newTestClient(t, srv.URL).SendHeartbeat(context.Background(), Heartbeat{Muted: Ptr(false), DiskUsedPct: Ptr(41.0)})
	if err != nil {
		t.Fatal(err)
	}
	if res.DeviceID != "device-1" {
		t.Fatalf("res = %+v", res)
	}
	if got.method != http.MethodPut || got.path != "/v1/device/heartbeat" {
		t.Fatalf("%s %s", got.method, got.path)
	}
	assertHeaders(t, got.header)
	if string(got.body) != `{"muted":false,"disk_used_pct":41}` {
		t.Fatalf("body = %s", got.body)
	}
}

func TestDeviceConfig(t *testing.T) {
	body := `{"device_id":"device-1","hostname":"oz-pi-example","led_mode":"doa","capture_window":"speech_cut",
	"min_window_sec":60,"max_window_sec":300,"chunk_seconds":90,"version":"a1b2c3",
	"profile":{"name":"Example","time_zone":"America/Sao_Paulo",
	"members":[{"id":"m1","name":"Example","nickname":null,"pronouns":"they/them","role":"adult","dob":null,"voice_note":null}],
	"member_relations":[],"visitors":[],"outsiders":[],"mixup_pairs":[{"a":"m1","b":"m2"}]}}`
	srv, got := server(t, 200, "application/json", []byte(body))
	cfg, err := newTestClient(t, srv.URL).DeviceConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || got.path != "/v1/device/config" || len(got.body) != 0 {
		t.Fatalf("%s %s %q", got.method, got.path, got.body)
	}
	assertHeaders(t, got.header)
	if cfg.LEDMode != LEDDOA || cfg.CaptureWindow != CaptureSpeechCut || cfg.ChunkSeconds != 90 {
		t.Fatalf("cfg = %+v", cfg)
	}
	m := cfg.Profile.Members[0]
	if m.Nickname != nil || m.Pronouns == nil || *m.Pronouns != "they/them" {
		t.Fatalf("member = %+v", m)
	}
}

func TestClaimPairing(t *testing.T) {
	srv, got := server(t, 200, "application/json", readFixture(t, "device-pairing-claimed"))
	res, err := ClaimPairing(context.Background(), srv.URL, PairingClaim{Code: "ABCD-1234", Hostname: "oz-pi-example"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Secret != testSecret || res.RuntimeID == "" {
		t.Fatalf("res = %+v", res)
	}
	if got.method != http.MethodPost || got.path != "/device-pairing/claim" {
		t.Fatalf("%s %s", got.method, got.path)
	}
	if got.header.Get("Authorization") != "" {
		t.Fatal("claim sent an Authorization header")
	}
	if got.header.Get("User-Agent") != UserAgent {
		t.Fatalf("User-Agent = %q", got.header.Get("User-Agent"))
	}
	if string(got.body) != `{"code":"ABCD-1234","hostname":"oz-pi-example"}` {
		t.Fatalf("body = %s", got.body)
	}
}

func TestClaimPairingError(t *testing.T) {
	srv, _ := server(t, 404, "application/json", []byte(`{"ok":false,"error":"invalid_or_expired_code"}`))
	_, err := ClaimPairing(context.Background(), srv.URL, PairingClaim{Code: "x", Hostname: "h"})
	var oe *Error
	if !errors.As(err, &oe) || oe.Code != CodeInvalidOrExpiredCode {
		t.Fatalf("err = %#v", err)
	}
}

// A non-problem error body is never quoted: runtime bodies can carry group
// content, and errors end up in logs.
func TestErrorNeverQuotesBody(t *testing.T) {
	srv, _ := server(t, 502, "text/html", []byte("<html>THISISAVERYLONGANDVERYOBVIOUSTESTVALUE</html>"))
	_, err := newTestClient(t, srv.URL).DeviceConfig(context.Background())
	if err == nil || strings.Contains(err.Error(), "OBVIOUS") {
		t.Fatalf("err = %v", err)
	}
	if want := "oz: GET /v1/device/config: HTTP 502"; err.Error() != want {
		t.Fatalf("Error() = %q, want %q", err.Error(), want)
	}
}
