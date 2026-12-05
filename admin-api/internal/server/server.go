package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// AuditEntry records an administrative API access event without sensitive tokens.
type AuditEntry struct {
	TimestampUTC string `json:"timestamp_utc"`
	Path         string `json:"path"`
	RemoteAddr   string `json:"remote_addr"`
	Outcome      string `json:"outcome"` // authorized, unauthorized, forbidden
}

// UpstreamProbe fetches JSON from an internal OXCoin service (node-agent, public-api, mining-pool).
type UpstreamProbe interface {
	FetchJSON(ctx context.Context, url string) (map[string]any, error)
}

// HTTPProbe is the default UpstreamProbe using net/http.
type HTTPProbe struct {
	Client *http.Client
}

func (p *HTTPProbe) FetchJSON(ctx context.Context, url string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// Config configures the isolated non-consensus admin-api.
type Config struct {
	BearerToken  string
	NodeAgentURL string
	PublicAPIURL string
	PoolAPIURL   string
}

// Server exposes authenticated, read-only operational endpoints for OXCoin operators.
// Consensus mutations, admin minting, and private key custody are structurally disabled.
type Server struct {
	cfg      Config
	probe    UpstreamProbe
	mux      *http.ServeMux
	auditMu  sync.Mutex
	auditLog []AuditEntry
}

func New(cfg Config, probe UpstreamProbe) *Server {
	if probe == nil {
		probe = &HTTPProbe{}
	}
	s := &Server{
		cfg:   cfg,
		probe: probe,
		mux:   http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /admin/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /admin/v1/overview", s.requireAuth(s.handleOverview))
	s.mux.HandleFunc("GET /admin/v1/invariants", s.requireAuth(s.handleInvariants))
	s.mux.HandleFunc("GET /admin/v1/audit-log", s.requireAuth(s.handleAuditLog))
	s.mux.HandleFunc("GET /admin/v1/launch-readiness", s.requireAuth(s.handleLaunchReadiness))
	s.mux.HandleFunc("GET /admin/v1/exchanges", s.requireAuth(s.handleExchanges))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) recordAudit(r *http.Request, outcome string) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	s.auditLog = append(s.auditLog, AuditEntry{
		TimestampUTC: time.Now().UTC().Format(time.RFC3339),
		Path:         r.URL.Path,
		RemoteAddr:   r.RemoteAddr,
		Outcome:      outcome,
	})
	if len(s.auditLog) > 500 {
		s.auditLog = s.auditLog[len(s.auditLog)-500:]
	}
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.BearerToken == "" {
			s.recordAudit(r, "unavailable")
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "admin token not configured"})
			return
		}
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(auth, prefix) {
			s.recordAudit(r, "unauthorized")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing bearer token"})
			return
		}
		provided := strings.TrimPrefix(auth, prefix)
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.cfg.BearerToken)) != 1 {
			s.recordAudit(r, "forbidden")
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid bearer token"})
			return
		}
		s.recordAudit(r, "authorized")
		next(w, r)
	}
}

func (s *Server) handleAuditLog(w http.ResponseWriter, _ *http.Request) {
	s.auditMu.Lock()
	cp := make([]AuditEntry, len(s.auditLog))
	copy(cp, s.auditLog)
	s.auditMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"count": len(cp), "entries": cp})
}

func (s *Server) handleLaunchReadiness(w http.ResponseWriter, _ *http.Request) {
	items := []map[string]string{
		{"component": "Core Consensus & Upstream v32.1", "status": "VERIFIED", "blocker": ""},
		{"component": "Genesis Parameters (3 Networks)", "status": "VERIFIED", "blocker": ""},
		{"component": "DAA (aserti3-2d Reference & Sim)", "status": "IN_PROGRESS", "blocker": "C++ differential + owner approval"},
		{"component": "Wallet Core, Keystore & PSBT", "status": "VERIFIED", "blocker": ""},
		{"component": "Mining Gateway & PPLNS Pool", "status": "VERIFIED", "blocker": ""},
		{"component": "AuxPoW Consensus Integration", "status": "NOT_TESTED", "blocker": "C++ integration disabled by default"},
		{"component": "Exchange Integration Kit", "status": "VERIFIED", "blocker": ""},
		{"component": "Public Testnet (Multi-Provider)", "status": "BLOCKED", "blocker": "External VPS + DNS seed domains"},
		{"component": "Independent Security Audit", "status": "BLOCKED", "blocker": "EXTERNAL_SECURITY_AUDIT_PENDING"},
		{"component": "Legal & Regulatory Review", "status": "BLOCKED", "blocker": "LEGAL_REVIEW_PENDING"},
		{"component": "Mainnet Launch Authorization", "status": "EXTERNAL_APPROVAL_REQUIRED", "blocker": "Explicit owner Go/No-Go"},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"program_state": "TECHNICAL_MAINNET_CANDIDATE",
		"launch_state":  "MAINNET_LAUNCH_BLOCKED_EXTERNAL_GATES",
		"components":    items,
	})
}

func (s *Server) handleExchanges(w http.ResponseWriter, _ *http.Request) {
	platforms := []map[string]string{
		{"exchange": "Binance", "application_status": "NOT_APPLIED", "listing_status": "NOT_LISTED", "mode": "draft_tracking_only"},
		{"exchange": "Coinbase", "application_status": "NOT_APPLIED", "listing_status": "NOT_LISTED", "mode": "draft_tracking_only"},
		{"exchange": "Kraken", "application_status": "NOT_APPLIED", "listing_status": "NOT_LISTED", "mode": "draft_tracking_only"},
		{"exchange": "CoinMarketCap", "application_status": "NOT_APPLIED", "listing_status": "NOT_LISTED", "mode": "draft_tracking_only"},
		{"exchange": "CoinGecko", "application_status": "NOT_APPLIED", "listing_status": "NOT_LISTED", "mode": "draft_tracking_only"},
	}
	writeJSON(w, http.StatusOK, map[string]any{"exchanges": platforms})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":           "oxcoin-admin-api",
		"status":            "ok",
		"consensus_control": false,
		"custody_keys":      false,
	})
}

func (s *Server) handleInvariants(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"admin_mint":           false,
		"premine":              0,
		"dev_tax":              0,
		"private_keys_stored":  false,
		"consensus_override":   false,
		"oxbtc_module_enabled": false,
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	overview := map[string]any{
		"checked_at_utc": time.Now().UTC().Format(time.RFC3339),
	}

	probeService := func(name, url string) map[string]any {
		if url == "" {
			return map[string]any{"configured": false}
		}
		data, err := s.probe.FetchJSON(ctx, url)
		if err != nil {
			return map[string]any{"configured": true, "reachable": false, "error": err.Error()}
		}
		return map[string]any{"configured": true, "reachable": true, "data": data}
	}

	overview["node_agent"] = probeService("node_agent", s.cfg.NodeAgentURL)
	overview["public_api"] = probeService("public_api", s.cfg.PublicAPIURL)
	overview["mining_pool"] = probeService("mining_pool", s.cfg.PoolAPIURL)
	writeJSON(w, http.StatusOK, overview)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

