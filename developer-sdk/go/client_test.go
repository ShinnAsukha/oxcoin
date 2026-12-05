package oxcoinsdk_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	oxcoinsdk "github.com/oxcoin/sdk-go"
)

func TestGoSDKClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/health":
			_, _ = w.Write([]byte(`{"status":"ok","network":"regtest"}`))
		case "/api/v1/mempool":
			_, _ = w.Write([]byte(`{"count":0,"txids":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	defer srv.Close()

	c := oxcoinsdk.NewClient(srv.URL)
	h, err := c.Health(context.Background())
	if err != nil || h["status"] != "ok" {
		t.Fatalf("Health failed: %v %+v", err, h)
	}
	m, err := c.Mempool(context.Background())
	if err != nil || m["count"] != float64(0) {
		t.Fatalf("Mempool failed: %v %+v", err, m)
	}
}

