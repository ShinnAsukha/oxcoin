package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
	"github.com/oxcoin/public-api/internal/ratelimit"
	"github.com/oxcoin/wallet-core/pkg/network"
)

// Broadcaster abstracts raw transaction broadcasting and mempool lookup for testability.
type Broadcaster interface {
	SendRawTransaction(ctx context.Context, hexTx string) (string, error)
	GetRawMempool(ctx context.Context) ([]string, error)
}

// Server exposes rate-limited read-only OXCoin explorer/public REST endpoints.
type Server struct {
	net         network.Network
	store       *store.Store
	broadcaster Broadcaster
	limiter     *ratelimit.IPLimiter
	mux         *http.ServeMux
}

// New creates a configured Public API HTTP server.
func New(netCfg network.Network, st *store.Store, bc Broadcaster, limiter *ratelimit.IPLimiter) *Server {
	s := &Server{
		net:         netCfg,
		store:       st,
		broadcaster: bc,
		limiter:     limiter,
		mux:         http.NewServeMux(),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/chain/info", s.handleChainInfo)
	s.mux.HandleFunc("GET /api/v1/blocks", s.handleRecentBlocks)
	s.mux.HandleFunc("GET /api/v1/blocks/{id}", s.handleBlock)
	s.mux.HandleFunc("GET /api/v1/mempool", s.handleMempool)
	s.mux.HandleFunc("GET /api/v1/tx/{txid}", s.handleTx)
	s.mux.HandleFunc("GET /api/v1/address/{addr}", s.handleAddress)
	s.mux.HandleFunc("POST /api/v1/tx/broadcast", s.handleBroadcast)

	// Supply & Network Reporting
	s.mux.HandleFunc("GET /api/v1/supply/max", s.handleSupplyMax)
	s.mux.HandleFunc("GET /api/v1/supply/total", s.handleSupplyTotal)
	s.mux.HandleFunc("GET /api/v1/supply/circulating", s.handleSupplyCirculating)
	s.mux.HandleFunc("GET /api/v1/supply/immature", s.handleSupplyImmature)
	s.mux.HandleFunc("GET /api/v1/supply/unspendable", s.handleSupplyUnspendable)
	s.mux.HandleFunc("GET /api/v1/network/status", s.handleNetworkStatus)
	s.mux.HandleFunc("GET /api/v1/network/height", s.handleNetworkHeight)
	s.mux.HandleFunc("GET /api/v1/network/halving", s.handleNetworkHalving)

	// Market Integrity (strictly NOT_LISTED / PRICE_UNAVAILABLE until verified exchange data exists)
	s.mux.HandleFunc("GET /api/v1/market/price", s.handleMarketUnavailable)
	s.mux.HandleFunc("GET /api/v1/market/tickers", s.handleMarketUnavailable)
	s.mux.HandleFunc("GET /api/v1/market/exchanges", s.handleMarketExchanges)
}

// ServeHTTP enforces rate limiting, CORS headers, and JSON security headers.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.limiter != nil {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !s.limiter.Allow(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"network": s.net.Name,
		"hrp":     s.net.Bech32HRP,
	})
}

func (s *Server) handleChainInfo(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"network":     s.net.Name,
		"tip_height":  st.TipHeight,
		"tip_hash":    st.TipHash,
		"block_count": st.BlockCount,
		"tx_count":    st.TxCount,
		"utxo_count":  st.UTXOCount,
		"reorg_count": st.ReorgCount,
	})
}

func (s *Server) handleRecentBlocks(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	blocks := s.store.GetRecentBlocks(limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"count":  len(blocks),
		"blocks": blocks,
	})
}

func (s *Server) handleMempool(w http.ResponseWriter, r *http.Request) {
	if s.broadcaster == nil {
		writeJSON(w, http.StatusOK, map[string]any{"count": 0, "txids": []string{}, "source": "unavailable"})
		return
	}
	txids, err := s.broadcaster.GetRawMempool(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if txids == nil {
		txids = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(txids), "txids": txids})
}

func (s *Server) handleBlock(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var (
		blk *store.IndexedBlock
		err error
	)
	if h, parseErr := strconv.ParseInt(id, 10, 64); parseErr == nil && h >= 0 {
		blk, err = s.store.GetBlockByHeight(h)
	} else {
		blk, err = s.store.GetBlockByHash(id)
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrBlockNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, blk)
}

func (s *Server) handleTx(w http.ResponseWriter, r *http.Request) {
	txid := strings.TrimSpace(r.PathValue("txid"))
	tx, err := s.store.GetTx(txid)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrTxNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, tx)
}

func (s *Server) handleAddress(w http.ResponseWriter, r *http.Request) {
	addr := strings.TrimSpace(r.PathValue("addr"))
	if err := network.ValidateAddress(addr, s.net); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	summary := s.store.GetAddressSummary(addr)
	writeJSON(w, http.StatusOK, summary)
}

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	if s.broadcaster == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "broadcaster unavailable"})
		return
	}
	var req struct {
		RawHex string `json:"raw_hex"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	cleanHex := strings.TrimSpace(req.RawHex)
	if cleanHex == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "raw_hex is required"})
		return
	}
	if _, err := hex.DecodeString(cleanHex); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "raw_hex must be valid hex"})
		return
	}
	txid, err := s.broadcaster.SendRawTransaction(r.Context(), cleanHex)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"txid": txid})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

const (
	coinUnit           int64 = 100_000_000
	halvingInterval    int64 = 210_000
	coinbaseMaturity   int64 = 100
	maxTheoreticalSats int64 = 2_099_999_997_690_000
)

func blockSubsidySats(height int64) int64 {
	if height < 0 {
		return 0
	}
	halvings := height / halvingInterval
	if halvings >= 64 {
		return 0
	}
	return (50 * coinUnit) >> uint(halvings)
}

func cumulativeSubsidySats(fromHeight, toHeight int64) int64 {
	if toHeight < fromHeight || toHeight < 0 {
		return 0
	}
	if fromHeight < 0 {
		fromHeight = 0
	}
	var total int64
	for h := fromHeight; h <= toHeight; h++ {
		total += blockSubsidySats(h)
	}
	return total
}

func formatOXC(sats int64) string {
	whole := sats / coinUnit
	frac := sats % coinUnit
	if frac < 0 {
		frac = -frac
	}
	return strconv.FormatInt(whole, 10) + "." + strings.Repeat("0", 8-len(strconv.FormatInt(frac, 10))) + strconv.FormatInt(frac, 10)
}

func (s *Server) supplyMeta(st store.Status) map[string]any {
	return map[string]any{
		"network":       s.net.Name,
		"data_source":   "oxcoin-indexer",
		"timestamp_utc": time.Now().UTC().Format(time.RFC3339),
		"block_height":  st.TipHeight,
		"block_hash":    st.TipHash,
	}
}

func (s *Server) handleSupplyMax(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	res := s.supplyMeta(st)
	res["max_supply_sat"] = maxTheoreticalSats
	res["max_supply_oxc"] = formatOXC(maxTheoreticalSats)
	res["methodology"] = "Sum of 210000 * (50*1e8 >> h) for h=0..63"
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSupplyTotal(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	total := cumulativeSubsidySats(0, st.TipHeight)
	res := s.supplyMeta(st)
	res["total_issued_sat"] = total
	res["total_issued_oxc"] = formatOXC(total)
	res["methodology"] = "Cumulative block subsidies from genesis height 0 to tip_height"
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSupplyCirculating(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	matureEnd := st.TipHeight - coinbaseMaturity
	circ := cumulativeSubsidySats(1, matureEnd) // exclude genesis unspendable (height 0) & immature last 100 blocks
	res := s.supplyMeta(st)
	res["circulating_supply_sat"] = circ
	res["circulating_supply_oxc"] = formatOXC(circ)
	res["methodology"] = "Spendable matured subsidies (heights 1 .. tip_height-100); excludes genesis and immature coinbases"
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSupplyImmature(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	start := st.TipHeight - coinbaseMaturity + 1
	if start < 1 {
		start = 1
	}
	immature := cumulativeSubsidySats(start, st.TipHeight)
	res := s.supplyMeta(st)
	res["immature_supply_sat"] = immature
	res["immature_supply_oxc"] = formatOXC(immature)
	res["maturity_blocks"] = coinbaseMaturity
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSupplyUnspendable(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	unspendable := int64(0)
	if st.TipHeight >= 0 {
		unspendable = blockSubsidySats(0)
	}
	res := s.supplyMeta(st)
	res["unspendable_sat"] = unspendable
	res["unspendable_oxc"] = formatOXC(unspendable)
	res["methodology"] = "Provably unspendable genesis coinbase output (height 0)"
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleNetworkStatus(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	res := s.supplyMeta(st)
	res["status"] = "ok"
	res["premine"] = 0
	res["admin_mint"] = false
	res["reorg_count"] = st.ReorgCount
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleNetworkHeight(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"network":      s.net.Name,
		"block_height": st.TipHeight,
		"block_hash":   st.TipHash,
	})
}

func (s *Server) handleNetworkHalving(w http.ResponseWriter, _ *http.Request) {
	st := s.store.Status()
	h := st.TipHeight
	if h < 0 {
		h = 0
	}
	nextHalving := ((h / halvingInterval) + 1) * halvingInterval
	writeJSON(w, http.StatusOK, map[string]any{
		"network":               s.net.Name,
		"current_height":        st.TipHeight,
		"current_subsidy_sat":   blockSubsidySats(h),
		"next_halving_height":   nextHalving,
		"blocks_until_halving":  nextHalving - h,
		"halving_interval":      halvingInterval,
	})
}

func (s *Server) handleMarketUnavailable(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"network":       s.net.Name,
		"status":        "NOT_LISTED",
		"price_status":  "PRICE_UNAVAILABLE",
		"price_usd":     nil,
		"timestamp_utc": time.Now().UTC().Format(time.RFC3339),
		"note":          "No verified external exchange market exists; synthetic prices are strictly disabled",
	})
}

func (s *Server) handleMarketExchanges(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"network":   s.net.Name,
		"status":    "NOT_LISTED",
		"exchanges": []any{},
	})
}

var _ Broadcaster = (*rpc.Client)(nil)
