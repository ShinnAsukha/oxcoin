package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/oxcoin/mining-pool/internal/ledger"
)

// Server exposes the mining-pool HTTP JSON API.
// Security invariant: payout private keys are NEVER stored or accepted by this API.
type Server struct {
	engine *ledger.Engine
	mux    *http.ServeMux
}

// NewServer creates a new mining-pool HTTP API server.
func NewServer(engine *ledger.Engine) *Server {
	s := &Server{
		engine: engine,
		mux:    http.NewServeMux(),
	}
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/api/v1/shares", s.handleShares)
	s.mux.HandleFunc("/api/v1/blocks", s.handleBlocks)
	s.mux.HandleFunc("/api/v1/workers/", s.handleWorker)
	s.mux.HandleFunc("/api/v1/ledger", s.handleLedger)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.VerifyTrialBalance(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"status": "error", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"shares": s.engine.ShareCount(),
	})
}

func (s *Server) handleShares(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		ShareID    string `json:"share_id"`
		Worker     string `json:"worker"`
		JobID      string `json:"job_id"`
		Difficulty uint64 `json:"difficulty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	inserted, err := s.engine.RecordShare(req.ShareID, req.Worker, req.JobID, req.Difficulty)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"accepted":  true,
		"duplicate": !inserted,
	})
}

func (s *Server) handleBlocks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req struct {
		BlockHash  string `json:"block_hash"`
		Height     int64  `json:"height"`
		RewardSats int64  `json:"reward_sats"`
		Finder     string `json:"finder"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	blk, created, err := s.engine.RecordBlock(req.BlockHash, req.Height, req.RewardSats, req.Finder)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created": created,
		"block":   blk,
	})
}

func (s *Server) handleWorker(w http.ResponseWriter, r *http.Request) {
	worker := strings.TrimPrefix(r.URL.Path, "/api/v1/workers/")
	if worker == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "worker required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.engine.GetWorkerBalance(worker))
	case http.MethodPut:
		var req struct {
			PayoutAddress string `json:"payout_address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if err := s.engine.RegisterWorkerPayoutAddress(worker, req.PayoutAddress); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, s.engine.GetWorkerBalance(worker))
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	feePending, feeAvail := s.engine.GetPoolFeeBalance()
	writeJSON(w, http.StatusOK, map[string]any{
		"pool_fee_pending_sats":   feePending,
		"pool_fee_available_sats": feeAvail,
		"entries":                 s.engine.JournalEntries(),
	})
}

