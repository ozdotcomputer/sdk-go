package oz_test

import (
	"context"
	"errors"
	"log"
	"time"

	oz "github.com/ozdotcomputer/sdk-go"
)

func ExampleClient_SendTranscripts() {
	ctx := context.Background()
	c, err := oz.New("https://runtime.example.test", "device-token")
	if err != nil {
		log.Fatal(err)
	}
	start := time.Date(2026, 12, 8, 9, 15, 0, 0, time.FixedZone("-03", -3*3600))
	res, err := c.SendTranscripts(ctx, oz.Transcripts{
		CaptureStart: oz.InstantAt(start, "America/Sao_Paulo"),
		DurationMs:   8400,
		ClockSynced:  true,
		Turns: []oz.TranscriptTurn{
			{Text: "Example line one.", StartMs: 0, EndMs: 2900, SpeakerLabel: "A"},
		},
		Transcriber: &oz.Transcriber{Provider: "whisper.cpp", Model: "base.en"},
	})
	var apiErr *oz.Error
	if errors.As(err, &apiErr) && apiErr.Code == oz.CodeConflict {
		// Same capture start and stream as an earlier chunk, different body.
		log.Fatal(err)
	}
	if err != nil {
		// Network failure or 5xx: safe to retry the same body.
		log.Fatal(err)
	}
	log.Printf("chunk %s: %d new turns, duplicate %v", res.ChunkID, res.Appended, res.Duplicate)
}

func ExampleClient_UploadAudio() {
	ctx := context.Background()
	c, err := oz.New("https://runtime.example.test", "device-token")
	if err != nil {
		log.Fatal(err)
	}
	opus := []byte{ /* one Opus chunk */ }
	ack, err := c.UploadAudio(ctx, oz.Audio{Filename: "chunk.opus", Data: opus}, oz.AudioMeta{
		CaptureStart: oz.InstantAt(time.Now().Add(-90*time.Second), "America/Sao_Paulo"),
		DurationMs:   90000,
		ClockSynced:  true,
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("stored as %s", ack.ChunkID)
}
