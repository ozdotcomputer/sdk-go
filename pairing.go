package oz

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// PairingClaim is the body of POST /device-pairing/claim.
type PairingClaim struct {
	// Code is the one-time pairing code from the group's Oz.
	Code string `json:"code"`
	// Hostname is the device's host name. It must match the name the code
	// was minted for.
	Hostname string `json:"hostname"`
}

// PairingClaimed is the device credential. Store Secret like a password: it
// is the bearer token for every /v1 call and is never shown again.
type PairingClaimed struct {
	OK        bool   `json:"ok"`
	Secret    string `json:"secret"`
	RuntimeID string `json:"runtime_id"`
	Hostname  string `json:"hostname"`
}

// ClaimPairing redeems a one-time pairing code at the runtime at baseURL and
// returns the device secret. Pass the same baseURL and the secret to New.
// Codes are single use: a failed claim answers an *Error with Code
// CodeInvalidOrExpiredCode, CodeHostnameMismatch or CodeTooManyAttempts.
func ClaimPairing(ctx context.Context, baseURL string, claim PairingClaim, opts ...Option) (PairingClaimed, error) {
	base, err := checkBaseURL(baseURL)
	if err != nil {
		return PairingClaimed{}, err
	}
	if strings.TrimSpace(claim.Code) == "" || strings.TrimSpace(claim.Hostname) == "" {
		return PairingClaimed{}, fmt.Errorf("oz: pairing code and hostname are required")
	}
	o := buildOptions(opts)
	c := &Client{baseURL: base, http: o.http}
	req, err := c.jsonRequest(ctx, http.MethodPost, "/device-pairing/claim", claim)
	if err != nil {
		return PairingClaimed{}, err
	}
	var out PairingClaimed
	if err := do(c.http, req, &out); err != nil {
		return PairingClaimed{}, err
	}
	if out.Secret == "" {
		return PairingClaimed{}, fmt.Errorf("oz: POST /device-pairing/claim: response has no secret")
	}
	return out, nil
}
