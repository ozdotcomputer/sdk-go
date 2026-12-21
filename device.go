package oz

import (
	"context"
	"net/http"
)

// Ptr returns a pointer to v, for the optional fields of Heartbeat.
func Ptr[T any](v T) *T { return &v }

// Heartbeat is the body of PUT /v1/device/heartbeat. Every field is optional:
// leave one nil and the runtime keeps its prior value.
type Heartbeat struct {
	Muted       *bool    `json:"muted,omitempty"`
	DiskUsedPct *float64 `json:"disk_used_pct,omitempty"`
	DiskFreeGB  *float64 `json:"disk_free_gb,omitempty"`
	// LastChunkAgeS is whole seconds since capture last stored a chunk. An age,
	// not a timestamp, because a device clock can be wrong before it syncs.
	LastChunkAgeS *int64 `json:"last_chunk_age_s,omitempty"`
	MicPresent    *bool  `json:"mic_present,omitempty"`
	ClockSynced   *bool  `json:"clock_synced,omitempty"`
	ClockOffsetMs *int64 `json:"clock_offset_ms,omitempty"`
	ClockSyncAgeS *int64 `json:"clock_sync_age_s,omitempty"`
	// TZ is the device's IANA zone.
	TZ             string                   `json:"tz,omitempty"`
	Running        *HeartbeatRunning        `json:"running,omitempty"`
	Watchdog       *HeartbeatWatchdog       `json:"watchdog,omitempty"`
	AudioRetention *HeartbeatAudioRetention `json:"audio_retention,omitempty"`
}

// HeartbeatRunning is a snapshot of what the device runs, by file and binary
// hash. Values are at most 128 characters.
type HeartbeatRunning struct {
	ReportedAt string            `json:"reported_at,omitempty"`
	Files      map[string]string `json:"files,omitempty"`
	Binaries   map[string]string `json:"binaries,omitempty"`
}

// HeartbeatWatchdog is a device watchdog's last state and recovery action.
type HeartbeatWatchdog struct {
	Stage             int     `json:"stage"`
	UpdatedAgeS       int64   `json:"updated_age_s"`
	Reason            *string `json:"reason,omitempty"`
	LastAction        *string `json:"last_action,omitempty"`
	LastActionOK      *bool   `json:"last_action_ok,omitempty"`
	LastActionReason  *string `json:"last_action_reason,omitempty"`
	LastActionAgeS    *int64  `json:"last_action_age_s,omitempty"`
	LastRebootAgeS    *int64  `json:"last_reboot_age_s,omitempty"`
	LastRecoveredAgeS *int64  `json:"last_recovered_age_s,omitempty"`
}

// HeartbeatAudioRetention is the device's last local audio prune and its
// unsent queue.
type HeartbeatAudioRetention struct {
	KeepHours         int    `json:"keep_hours"`
	LastDeletedBytes  int64  `json:"last_deleted_bytes"`
	LastDeletedChunks int    `json:"last_deleted_chunks"`
	UnsentChunks      int    `json:"unsent_chunks"`
	LastDeletedAgeS   *int64 `json:"last_deleted_age_s,omitempty"`
	OldestUnsentAgeS  *int64 `json:"oldest_unsent_age_s,omitempty"`
}

// HeartbeatAccepted is the runtime's ack.
type HeartbeatAccepted struct {
	DeviceID   string `json:"device_id"`
	Hostname   string `json:"hostname"`
	LastSeenAt string `json:"last_seen_at"`
}

// SendHeartbeat sends PUT /v1/device/heartbeat.
func (c *Client) SendHeartbeat(ctx context.Context, hb Heartbeat) (HeartbeatAccepted, error) {
	var out HeartbeatAccepted
	if err := c.doJSON(ctx, http.MethodPut, "/v1/device/heartbeat", hb, &out); err != nil {
		return HeartbeatAccepted{}, err
	}
	return out, nil
}

// LEDMode is how the mic ring shows activity. New values can appear inside v1.
type LEDMode string

const (
	LEDDOA   LEDMode = "doa"
	LEDOff   LEDMode = "off"
	LEDBeams LEDMode = "beams"
)

// CaptureWindow is how capture cuts chunks. New values can appear inside v1.
type CaptureWindow string

const (
	CaptureFixed     CaptureWindow = "fixed"
	CaptureSpeechCut CaptureWindow = "speech_cut"
)

// DeviceConfig is this device's settings and the group profile, from
// GET /v1/device/config.
type DeviceConfig struct {
	DeviceID      string        `json:"device_id"`
	Hostname      string        `json:"hostname"`
	LEDMode       LEDMode       `json:"led_mode"`
	CaptureWindow CaptureWindow `json:"capture_window"`
	MinWindowSec  int           `json:"min_window_sec"`
	MaxWindowSec  int           `json:"max_window_sec"`
	ChunkSeconds  int           `json:"chunk_seconds"`
	// Version changes whenever any setting changes.
	Version string       `json:"version"`
	Profile GroupProfile `json:"profile"`
}

// GroupProfile is the group roster a device can use when it transcribes.
type GroupProfile struct {
	Name            string         `json:"name"`
	TimeZone        string         `json:"time_zone"`
	Members         []GroupMember  `json:"members"`
	MemberRelations []string       `json:"member_relations"`
	Visitors        []GroupVisitor `json:"visitors"`
	Outsiders       []Outsider     `json:"outsiders"`
	// MixupPairs are pairs of member ids whose voices get confused.
	MixupPairs []MixupPair `json:"mixup_pairs"`
}

// GroupMember is one person in the group. Nil means not set.
type GroupMember struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Nickname  *string `json:"nickname"`
	Pronouns  *string `json:"pronouns"`
	Role      string  `json:"role"`
	DOB       *string `json:"dob"`
	VoiceNote *string `json:"voice_note"`
}

// GroupVisitor is a regular visitor.
type GroupVisitor struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Relationship *string `json:"relationship"`
}

// Outsider is a person the group names in conversation. Never a speaker.
type Outsider struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Ties    []string `json:"ties"`
}

// MixupPair is two member ids, A and B, whose voices get confused.
type MixupPair struct {
	A string `json:"a"`
	B string `json:"b"`
}

// DeviceConfig fetches GET /v1/device/config.
func (c *Client) DeviceConfig(ctx context.Context) (DeviceConfig, error) {
	var out DeviceConfig
	if err := c.doJSON(ctx, http.MethodGet, "/v1/device/config", nil, &out); err != nil {
		return DeviceConfig{}, err
	}
	return out, nil
}
