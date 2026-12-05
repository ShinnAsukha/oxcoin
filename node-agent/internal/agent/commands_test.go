package agent_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/oxcoin/node-agent/internal/agent"
)

func TestSignedCommandEnvelopeAndReplayProtection(t *testing.T) {
	ag := agent.New(&mockRPC{})
	verifier := agent.NewCommandVerifier("agent-hmac-secret")
	handler := ag.HandlerWithVerifier(verifier)

	now := time.Now().UTC().Format(time.RFC3339)
	sig := agent.SignEnvelope("agent-hmac-secret", "telemetry", "nonce-001", now)
	body, _ := json.Marshal(agent.CommandEnvelope{
		Command:      "telemetry",
		Nonce:        "nonce-001",
		TimestampUTC: now,
		SignatureHex: sig,
	})

	// 1. Valid signed telemetry command -> 200
	req := httptest.NewRequest(http.MethodPost, "/api/v1/command", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Replay of same nonce must be rejected -> 401
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/command", bytes.NewReader(body))
	recReplay := httptest.NewRecorder()
	handler.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on nonce replay, got %d", recReplay.Code)
	}

	// 3. Disallowed shell command must be rejected -> 403
	sigBad := agent.SignEnvelope("agent-hmac-secret", "rm -rf /", "nonce-002", now)
	bodyBad, _ := json.Marshal(agent.CommandEnvelope{
		Command:      "rm -rf /",
		Nonce:        "nonce-002",
		TimestampUTC: now,
		SignatureHex: sigBad,
	})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/command", bytes.NewReader(bodyBad))
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed command, got %d", recBad.Code)
	}
}

