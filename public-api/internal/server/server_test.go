package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
	"github.com/oxcoin/public-api/internal/ratelimit"
	"github.com/oxcoin/public-api/internal/server"
	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/network"
)

func TestPublicAPIAddressIsolationAndRateLimit(t *testing.T) {
	st := store.NewStore()
	prog := make([]byte, 20)
	prog[0] = 0x42
	roxcAddr, err := bech32.EncodeSegWitAddress(network.Regtest.Bech32HRP, 0, prog)
	if err != nil {
		t.Fatalf("encode address: %v", err)
	}

	var cb rpc.TxVerbose
	cb.TxID = "cb1"
	cb.Vin = []struct {
		TxID     string `json:"txid"`
		Vout     uint32 `json:"vout"`
		Coinbase string `json:"coinbase,omitempty"`
	}{{Coinbase: "0100"}}
	cb.Vout = []struct {
		Value        float64 `json:"value"`
		N            uint32  `json:"n"`
		ScriptPubKey struct {
			Address string `json:"address"`
			Type    string `json:"type"`
		} `json:"scriptPubKey"`
	}{{Value: 50.0, N: 0}}
	cb.Vout[0].ScriptPubKey.Address = roxcAddr

	_ = st.ApplyBlock(&rpc.BlockVerbose{Hash: "h0", Height: 0, Tx: []rpc.TxVerbose{cb}})
	_ = st.ApplyBlock(&rpc.BlockVerbose{Hash: "h1", Height: 1, PreviousBlockHash: "h0", Tx: []rpc.TxVerbose{cb}})

	limiter := ratelimit.NewIPLimiter(10, 3)
	srv := server.New(network.Regtest, st, nil, limiter)

	// 1. Valid regtest address
	req := httptest.NewRequest(http.MethodGet, "/api/v1/address/"+roxcAddr, nil)
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var summary store.AddressSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	if summary.BalanceSat != 50_0000_0000 {
		t.Fatalf("expected 5000000000 sat, got %d", summary.BalanceSat)
	}

	// 2. Bitcoin bc1 address must be rejected with 400
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/address/bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", nil)
	req2.RemoteAddr = "127.0.0.1:50000"
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bc1 address, got %d", rec2.Code)
	}

	// 3. Burst=3, 3rd request passes, 4th request must be 429
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req3.RemoteAddr = "127.0.0.1:50000"
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 on 3rd request, got %d", rec3.Code)
	}

	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req4.RemoteAddr = "127.0.0.1:50000"
	rec4 := httptest.NewRecorder()
	srv.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 4th request, got %d", rec4.Code)
	}

	// 4. Supply & Market endpoints (use separate IP so rate limit is fresh)
	reqSup := httptest.NewRequest(http.MethodGet, "/api/v1/supply/max", nil)
	reqSup.RemoteAddr = "127.0.0.2:50001"
	recSup := httptest.NewRecorder()
	srv.ServeHTTP(recSup, reqSup)
	if recSup.Code != http.StatusOK {
		t.Fatalf("expected 200 supply/max, got %d", recSup.Code)
	}
	var sup map[string]any
	_ = json.Unmarshal(recSup.Body.Bytes(), &sup)
	if sup["max_supply_oxc"] != "20999999.97690000" {
		t.Fatalf("unexpected max_supply_oxc: %v", sup["max_supply_oxc"])
	}

	reqMkt := httptest.NewRequest(http.MethodGet, "/api/v1/market/price", nil)
	reqMkt.RemoteAddr = "127.0.0.2:50001"
	recMkt := httptest.NewRecorder()
	srv.ServeHTTP(recMkt, reqMkt)
	var mkt map[string]any
	_ = json.Unmarshal(recMkt.Body.Bytes(), &mkt)
	if mkt["status"] != "NOT_LISTED" || mkt["price_usd"] != nil {
		t.Fatalf("expected NOT_LISTED and nil price, got %+v", mkt)
	}
}
