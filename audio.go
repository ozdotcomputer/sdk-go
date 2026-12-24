package oz

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"time"
)

// CaptureStartKind says how CaptureStart.At is read.
type CaptureStartKind string

const (
	// CaptureInstant: At is RFC 3339 with an offset or Z. TimeZone is optional.
	CaptureInstant CaptureStartKind = "instant"
	// CaptureLocal: At is a bare wall time read in TimeZone, which is required.
	CaptureLocal CaptureStartKind = "local"
)

// CaptureStart is when recording began. The runtime places every turn at this
// instant plus its offset, so it never guesses timing from receipt time.
type CaptureStart struct {
	Kind CaptureStartKind `json:"kind"`
	At   string           `json:"at"`
	// TimeZone is an IANA zone such as "America/Sao_Paulo".
	TimeZone string `json:"time_zone,omitempty"`
}

// InstantAt is a CaptureInstant start at t. timeZone may be empty.
func InstantAt(t time.Time, timeZone string) CaptureStart {
	return CaptureStart{Kind: CaptureInstant, At: t.Format(time.RFC3339Nano), TimeZone: timeZone}
}

// AudioMeta is the meta part of POST /v1/audio.
type AudioMeta struct {
	// ContentSHA256 is the hex SHA-256 of the audio. UploadAudio fills it.
	ContentSHA256 string       `json:"content_sha256"`
	CaptureStart  CaptureStart `json:"capture_start"`
	DurationMs    int64        `json:"duration_ms"`
	// ClockSynced is false when the device clock was not synced when capture
	// began.
	ClockSynced bool `json:"clock_synced"`
	// Stream is a derived stream label. Empty means the primary stream.
	Stream string `json:"stream,omitempty"`
	// DeviceRef is the device's own name for the chunk, for support only.
	DeviceRef string `json:"device_ref,omitempty"`
	// Session is the capture session this chunk belongs to, for a client that
	// lines up several streams. Nil sends none. A session another device holds
	// is a 409.
	Session *AudioSession `json:"session,omitempty"`
}

// AudioSession is a client capture session shared by a device's streams.
type AudioSession struct {
	// ID is the client's own session id, 1 to 128 characters.
	ID string `json:"id"`
	// StartedAt is RFC 3339 with an offset or Z.
	StartedAt string `json:"started_at"`
}

// AudioUploaded is the runtime's ack. The runtime mints the chunk id and
// transcribes later.
type AudioUploaded struct {
	ChunkID   string `json:"chunk_id"`
	Duplicate bool   `json:"duplicate"`
}

// Audio is one recorded chunk.
type Audio struct {
	// Filename is sent in the multipart header. Default "audio.opus".
	Filename string
	// ContentType defaults to "audio/opus".
	ContentType string
	Data        []byte
}

// UploadAudio sends one chunk to POST /v1/audio. It sets meta.ContentSHA256
// from the data. A repeat of the same chunk returns Duplicate true, so a
// failed upload is safe to retry.
func (c *Client) UploadAudio(ctx context.Context, audio Audio, meta AudioMeta) (AudioUploaded, error) {
	if len(audio.Data) == 0 {
		return AudioUploaded{}, fmt.Errorf("oz: empty audio")
	}
	sum := sha256.Sum256(audio.Data)
	meta.ContentSHA256 = hex.EncodeToString(sum[:])
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return AudioUploaded{}, err
	}
	filename := audio.Filename
	if filename == "" {
		filename = "audio.opus"
	}
	contentType := audio.ContentType
	if contentType == "" {
		contentType = "audio/opus"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	audioHdr := textproto.MIMEHeader{}
	audioHdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="audio"; filename=%q`, filename))
	audioHdr.Set("Content-Type", contentType)
	part, err := mw.CreatePart(audioHdr)
	if err != nil {
		return AudioUploaded{}, err
	}
	if _, err := part.Write(audio.Data); err != nil {
		return AudioUploaded{}, err
	}
	// application/json makes the runtime read meta as a field, not a file.
	metaHdr := textproto.MIMEHeader{}
	metaHdr.Set("Content-Disposition", `form-data; name="meta"`)
	metaHdr.Set("Content-Type", "application/json")
	part, err = mw.CreatePart(metaHdr)
	if err != nil {
		return AudioUploaded{}, err
	}
	if _, err := part.Write(metaJSON); err != nil {
		return AudioUploaded{}, err
	}
	if err := mw.Close(); err != nil {
		return AudioUploaded{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/audio", &buf)
	if err != nil {
		return AudioUploaded{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var ack AudioUploaded
	if err := c.send(req, &ack); err != nil {
		return AudioUploaded{}, err
	}
	if ack.ChunkID == "" {
		return AudioUploaded{}, fmt.Errorf("oz: POST /v1/audio: ack has no chunk_id")
	}
	return ack, nil
}
