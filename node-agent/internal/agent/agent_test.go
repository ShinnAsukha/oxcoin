package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oxcoin/node-agent/internal/agent"
)

type mockRPC struct {
	fail bool
}

func (m *mockRPC) Call(_ context.Context, method string, _ ...any) (json.RawMessage, error) {
	if m.fail {
		return nil, errors.New("connection refused")
	}
	switch method {
	case "getblockchaininfo":
		return json.RawMessage(`{"chain":"regtest","blocks":210,"headers":210,"bestblockhash":"abc123"}`), nil
	case "getnetworkinfo":
		return json.RawMessage(`{"connections":2}`), nil
	case "getmempoolinfo":
		return json.RawMessage(`{"size":3}`), nil
	default:
		return nil, errors.New("unknown method")
	}
}

func TestCollectHealthAndHandler(t *testing.T) {
	ag := agent.New(&mockRPC{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	ag.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var h agent.NodeHealth
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !h.Reachable || h.Chain != "regtest" || h.Blocks != 210 || h.Connections != 2 || h.MempoolTxs != 3 {
		t.Fatalf("unexpected health: %+v", h)
	}

	// Unreachable node -> 503
	agDown := agent.New(&mockRPC{fail: true})
	rec2 := httptest.NewRecorder()
	agDown.Handler().ServeHTTP(rec2, req)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when node unreachable, got %d", rec2.Code)
	}
}

