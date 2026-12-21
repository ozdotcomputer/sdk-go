# sdk-go

Go client for the Oz `/v1` device wire. A device (a mic, a desktop app, your
own hardware) talks to one Oz runtime: it sends audio or transcripts and a
heartbeat, and reads its settings.

```sh
go get github.com/ozdotcomputer/sdk-go
```

```go
import oz "github.com/ozdotcomputer/sdk-go"
```

Go 1.26 or later. No dependencies outside the standard library.

## Use

A group admin adds the device in the group's Oz and gets its runtime URL and
a device token. The token is shown once; store it like a password. Then make
a client:

```go
c, err := oz.New(runtimeURL, token)
```

| Call | Route |
|---|---|
| `c.UploadAudio` | `POST /v1/audio`, one recorded chunk; the runtime transcribes it |
| `c.SendTranscripts` | `POST /v1/transcripts`, one chunk you transcribed yourself |
| `c.SendHeartbeat` | `PUT /v1/device/heartbeat` |
| `c.DeviceConfig` | `GET /v1/device/config`, settings and the group roster |

The runtime URL must use https. Plain http is accepted only for localhost.

### Timing

Every chunk carries `capture_start`, when recording began, and each turn
carries `start_ms` and `end_ms` from that start. The runtime never guesses
timing from when a request arrives. Use `oz.InstantAt(t, zone)` for a start
read from a synced clock. Set `ClockSynced` false when the clock was not
synced.

### Retries

The client does not retry. Uploads are safe to retry with the same body: the
runtime matches a repeat on the device, capture start and stream, and answers
`Duplicate: true`. A repeat with a different body is a `409` with code
`conflict`.

### Errors

A non-2xx response is an `*oz.Error`. Branch on `Code` (`oz.CodeConflict`,
`oz.CodeRateLimited`, ...), never on `Title` or `Detail`. `Error()` names the
route, status and code and never quotes the response body, so it is safe to
log.

Some codes carry more: `Errors` on `invalid_request` gives the path of each
invalid field, `MinimumVersion` on `upgrade_required` names the oldest client
version the runtime accepts, and `RetryAfter` on `rate_limited` and
`unavailable` says how long to wait. Each is zero when the body has none.

## What we collect

- What this code sends: only what you pass it, to the runtime URL you give it,
  plus a `User-Agent` of `sdk-go/<version>`. No device, OS or host details go
  in that header.
- What it never sends: no telemetry, no analytics, nothing to third parties,
  nothing to Oz except through the runtime you point it at.
- What happens on our side: server-side metrics only, never transcript text or
  audio.

Full text: <https://oz.computer/what-we-collect>.

## Compatibility

The `/v1` wire is defined in
[sdk-effect](https://github.com/ozdotcomputer/sdk-effect). Inside `v1` changes
are additive only: new endpoints, optional fields, new enum values. This
client ignores unknown response fields, and its enum types accept values it
has no constant for.

The module is `v0` while the wire settles. A `v0` minor version can change the
Go API. The tests check every type against the OpenAPI spec in `openapi/` and
the runtime fixtures in `testdata/contract/`.

Fixes go to the latest release only.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md). Contract changes start with an issue
in sdk-effect. Commits need a DCO sign-off. Security reports go through
[SECURITY.md](SECURITY.md), not public issues.

## License

Apache 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
