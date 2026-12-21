package oz

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// TurnKind says what a turn is.
type TurnKind string

const (
	// TurnSpeech is a person talking. It is the default when Kind is empty.
	TurnSpeech TurnKind = "speech"
	// TurnMedia is a TV, radio or podcast. Stored and marked as heard
	// through media.
	TurnMedia TurnKind = "media"
	// TurnNoise is not speech. The runtime drops it.
	TurnNoise TurnKind = "noise"
)

// TranscriptWord is one word, with offsets in ms from the chunk's capture start.
type TranscriptWord struct {
	Text       string   `json:"text"`
	StartMs    int      `json:"start_ms"`
	EndMs      int      `json:"end_ms"`
	Confidence *float64 `json:"confidence,omitempty"`
}

// TranscriptTurn is one transcribed turn. StartMs and EndMs are offsets from
// the chunk's capture start and are required: the runtime never guesses timing.
type TranscriptTurn struct {
	// Text is what was said. Must not be blank; at most 10,000 characters.
	Text       string   `json:"text"`
	StartMs    int      `json:"start_ms"`
	EndMs      int      `json:"end_ms"`
	Confidence *float64 `json:"confidence,omitempty"`
	// Language is a BCP 47 tag such as "en" or "pt-BR".
	Language string           `json:"language,omitempty"`
	Words    []TranscriptWord `json:"words,omitempty"`
	Kind     TurnKind         `json:"kind,omitempty"`
	// SpeakerLabel is a chunk-scoped voice label such as "A". It only says
	// whether two turns in this chunk are the same voice.
	SpeakerLabel string `json:"speaker_label,omitempty"`
	// SpeakerName is a hint matched against the group's roster. The runtime
	// decides identity; with no match the turn stays uncertain.
	SpeakerName       string   `json:"speaker_name,omitempty"`
	SpeakerConfidence *float64 `json:"speaker_confidence,omitempty"`
}

// Transcriber names the engine that produced the turns. Stored for debugging
// and cost, never used for logic.
type Transcriber struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
}

// Transcripts is one chunk of turns transcribed by the sender: the body of
// POST /v1/transcripts.
//
// A repeat is the same device, capture start instant and stream. With an
// identical body it is a duplicate; with any other body the runtime answers
// 409 conflict.
type Transcripts struct {
	CaptureStart CaptureStart `json:"capture_start"`
	// DurationMs is the length of the recording the turns came from.
	DurationMs  int64 `json:"duration_ms"`
	ClockSynced bool  `json:"clock_synced"`
	// Stream is a derived stream label, as on /v1/audio. Empty means the
	// primary stream.
	Stream    string `json:"stream,omitempty"`
	DeviceRef string `json:"device_ref,omitempty"`
	// Turns holds 1 to 500 turns.
	Turns       []TranscriptTurn `json:"turns"`
	Transcriber *Transcriber     `json:"transcriber,omitempty"`
}

// TranscriptsAccepted says what the runtime did with the chunk.
type TranscriptsAccepted struct {
	// ChunkID is the runtime chunk id, the same for every repeat of the chunk.
	ChunkID string `json:"chunk_id"`
	// Duplicate is true when the chunk was already stored with this body.
	Duplicate bool `json:"duplicate"`
	// Appended is how many turns this request newly wrote.
	Appended int `json:"appended"`
	// Discarded is true when no turn was left to store (all were noise).
	Discarded bool `json:"discarded"`
	// TurnsCount is how many turns are stored for the chunk.
	TurnsCount int `json:"turns_count"`
}

// MaxTurns is the most turns one Transcripts request may carry.
const MaxTurns = 500

// Validate checks what the client can check before sending. The runtime
// checks the rest and answers invalid_request.
func (t Transcripts) Validate() error {
	if t.CaptureStart.Kind == "" || strings.TrimSpace(t.CaptureStart.At) == "" {
		return fmt.Errorf("oz: capture_start kind and at are required")
	}
	if t.CaptureStart.Kind == CaptureLocal && t.CaptureStart.TimeZone == "" {
		return fmt.Errorf("oz: a local capture_start needs time_zone")
	}
	if t.DurationMs < 1 {
		return fmt.Errorf("oz: duration_ms must be at least 1")
	}
	if len(t.Turns) == 0 || len(t.Turns) > MaxTurns {
		return fmt.Errorf("oz: turns must hold 1 to %d turns, got %d", MaxTurns, len(t.Turns))
	}
	for i, turn := range t.Turns {
		if strings.TrimSpace(turn.Text) == "" {
			return fmt.Errorf("oz: turns[%d]: text is blank", i)
		}
		if turn.StartMs < 0 || turn.EndMs < turn.StartMs {
			return fmt.Errorf("oz: turns[%d]: need 0 <= start_ms <= end_ms", i)
		}
	}
	return nil
}

// SendTranscripts sends one chunk of turns to POST /v1/transcripts. A repeat
// with the same body returns Duplicate true, so a failed send is safe to retry.
func (c *Client) SendTranscripts(ctx context.Context, body Transcripts) (TranscriptsAccepted, error) {
	if err := body.Validate(); err != nil {
		return TranscriptsAccepted{}, err
	}
	var out TranscriptsAccepted
	if err := c.doJSON(ctx, http.MethodPost, "/v1/transcripts", body, &out); err != nil {
		return TranscriptsAccepted{}, err
	}
	return out, nil
}
