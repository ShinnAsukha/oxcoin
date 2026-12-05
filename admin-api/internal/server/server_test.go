package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oxcoin/admin-api/internal/server"
)

type mockProbe struct{}

func (m *mockProbe) FetchJSON(_ context.Context, url string) (map[string]any, error) {
	switch url {
	case "http://node-agent/healthz":
		return map[string]any{"reachable": true, "blocks": float64(250)}, nil
	case "http://public-api/api/v1/chain/info":
		return map[string]any{"tip_height": float64(250)}, nil
	default:
		return nil, errors.New("connection refused")
	}
}

func TestAdminAPIAuthAndOverview(t *testing.T) {
	srv := server.New(server.Config{
		BearerToken:  "test-admin-secret",
		NodeAgentURL: "http://node-agent/healthz",
		PublicAPIURL: "http://public-api/api/v1/chain/info",
		PoolAPIURL:   "http://pool/stats",
	}, &mockProbe{})

	// 1. Unauthenticated /overview -> 401
	req := httptest.NewRequest(http.MethodGet, "/admin/v1/overview", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// 2. Wrong token -> 403
	reqBad := httptest.NewRequest(http.MethodGet, "/admin/v1/overview", nil)
	reqBad.Header.Set("Authorization", "Bearer wrong-token")
	recBad := httptest.NewRecorder()
	srv.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recBad.Code)
	}

	// 3. Valid token -> 200 with real probe results
	reqOK := httptest.NewRequest(http.MethodGet, "/admin/v1/overview", nil)
	reqOK.Header.Set("Authorization", "Bearer test-admin-secret")
	recOK := httptest.NewRecorder()
	srv.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recOK.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(recOK.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if na := body["node_agent"].(map[string]any); na["reachable"] != true {
		t.Fatalf("expected node_agent reachable, got %+v", na)
	}
	if mp := body["mining_pool"].(map[string]any); mp["reachable"] != false {
		t.Fatalf("expected mining_pool unreachable, got %+v", mp)
	}
}

