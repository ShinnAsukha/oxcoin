package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"
)

var (
	ErrMissingSigningKey = errors.New("node-agent: command signing key not configured")
	ErrInvalidSignature  = errors.New("node-agent: invalid HMAC signature")
	ErrExpiredTimestamp  = errors.New("node-agent: command timestamp outside +/-300s window")
	ErrReplayDetected    = errors.New("node-agent: command nonce replay detected")
	ErrCommandDisallowed = errors.New("node-agent: command not in strict allowlist")
)

// CommandEnvelope represents a signed, replay-protected management command.
type CommandEnvelope struct {
	Command      string `json:"command"`       // allowlist: "health", "telemetry"
	Nonce        string `json:"nonce"`         // unique per-request nonce
	TimestampUTC string `json:"timestamp_utc"` // RFC3339
	SignatureHex string `json:"signature_hex"` // HMAC-SHA256(command|nonce|timestamp_utc)
}

// SystemTelemetry reports real Go runtime and OS process metrics.
type SystemTelemetry struct {
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	GoVersion    string `json:"go_version"`
	NumCPU       int    `json:"num_cpu"`
	Goroutines   int    `json:"goroutines"`
	HeapAllocMB  uint64 `json:"heap_alloc_mb"`
	UptimeSec    int64  `json:"uptime_sec"`
}

// CommandVerifier validates signed command envelopes with nonce replay protection.
type CommandVerifier struct {
	mu         sync.Mutex
	secret     []byte
	seenNonces map[string]time.Time
	startedAt  time.Time
}

func NewCommandVerifier(secret string) *CommandVerifier {
	return &CommandVerifier{
		secret:     []byte(secret),
		seenNonces: make(map[string]time.Time),
		startedAt:  time.Now(),
	}
}

// SignEnvelope creates a valid HMAC-SHA256 signature for an envelope (for clients/tests).
func SignEnvelope(secret, command, nonce, timestampUTC string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(command + "|" + nonce + "|" + timestampUTC))
	return hex.EncodeToString(mac.Sum(nil))
}

func (v *CommandVerifier) Verify(env CommandEnvelope) error {
	if len(v.secret) == 0 {
		return ErrMissingSigningKey
	}
	if env.Command != "health" && env.Command != "telemetry" {
		return fmt.Errorf("%w: %q", ErrCommandDisallowed, env.Command)
	}
	if env.Nonce == "" {
		return ErrReplayDetected
	}
	ts, err := time.Parse(time.RFC3339, env.TimestampUTC)
	if err != nil {
		return ErrExpiredTimestamp
	}
	diff := time.Since(ts)
	if diff < -5*time.Minute || diff > 5*time.Minute {
		return ErrExpiredTimestamp
	}

	expectedHex := SignEnvelope(string(v.secret), env.Command, env.Nonce, env.TimestampUTC)
	expectedBytes, _ := hex.DecodeString(expectedHex)
	providedBytes, err := hex.DecodeString(env.SignatureHex)
	if err != nil || !hmac.Equal(expectedBytes, providedBytes) {
		return ErrInvalidSignature
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if _, seen := v.seenNonces[env.Nonce]; seen {
		return ErrReplayDetected
	}
	// Evict nonces older than 10 minutes
	if len(v.seenNonces) > 5000 {
		cutoff := time.Now().Add(-10 * time.Minute)
		for k, seenAt := range v.seenNonces {
			if seenAt.Before(cutoff) {
				delete(v.seenNonces, k)
			}
		}
	}
	v.seenNonces[env.Nonce] = time.Now()
	return nil
}

func (v *CommandVerifier) CollectSystemTelemetry() SystemTelemetry {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return SystemTelemetry{
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		GoVersion:   runtime.Version(),
		NumCPU:      runtime.NumCPU(),
		Goroutines:  runtime.NumGoroutine(),
		HeapAllocMB: ms.Alloc / (1024 * 1024),
		UptimeSec:   int64(time.Since(v.startedAt).Seconds()),
	}
}

// HandleCommand serves POST /api/v1/command for signed allowlisted commands.
func (a *Agent) HandleCommand(verifier *CommandVerifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var env CommandEnvelope
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&env); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if err := verifier.Verify(env); err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, ErrCommandDisallowed) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}

		switch env.Command {
		case "health":
			writeJSON(w, http.StatusOK, map[string]any{
				"command": env.Command,
				"result":  a.CollectHealth(r.Context()),
			})
		case "telemetry":
			writeJSON(w, http.StatusOK, map[string]any{
				"command": env.Command,
				"result":  verifier.CollectSystemTelemetry(),
			})
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

