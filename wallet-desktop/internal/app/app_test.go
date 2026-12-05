package app_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	walletdesktop "github.com/oxcoin/wallet-desktop"
	"github.com/oxcoin/wallet-desktop/internal/app"
)

func TestWalletDesktopSecurityAndDerive(t *testing.T) {
	srv := app.New(walletdesktop.WebFS)

	// 1. Root UI on 127.0.0.1 must return 200 with CSP + session meta
	reqUI := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:19440/", nil)
	recUI := httptest.NewRecorder()
	srv.ServeHTTP(recUI, reqUI)
	if recUI.Code != http.StatusOK || !strings.Contains(recUI.Body.String(), "oxc-session") {
		t.Fatalf("expected 200 UI with session meta, got %d", recUI.Code)
	}
	if recUI.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options: DENY")
	}

	// 2. DNS rebinding host must be rejected with 403
	reqRebind := httptest.NewRequest(http.MethodGet, "http://evil.example.com/", nil)
	reqRebind.Host = "evil.example.com"
	recRebind := httptest.NewRecorder()
	srv.ServeHTTP(recRebind, reqRebind)
	if recRebind.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-loopback host, got %d", recRebind.Code)
	}

	// 3. Derive without session token must return 401
	reqNoTok := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19440/api/v1/wallet/derive", bytes.NewBufferString(`{"network":"regtest","index":0}`))
	recNoTok := httptest.NewRecorder()
	srv.ServeHTTP(recNoTok, reqNoTok)
	if recNoTok.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session token, got %d", recNoTok.Code)
	}

	// 4. Derive with valid session token returns roxc1q address
	reqDer := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19440/api/v1/wallet/derive", bytes.NewBufferString(`{"network":"regtest","index":0}`))
	reqDer.Header.Set("X-OXC-Session", srv.SessionToken())
	recDer := httptest.NewRecorder()
	srv.ServeHTTP(recDer, reqDer)
	if recDer.Code != http.StatusOK {
		t.Fatalf("expected 200 derive, got %d: %s", recDer.Code, recDer.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(recDer.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	addr, _ := out["address"].(string)
	if !strings.HasPrefix(addr, "roxc1q") {
		t.Fatalf("expected roxc1q address, got %q", addr)
	}
}
