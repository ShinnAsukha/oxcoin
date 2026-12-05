package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/oxcoin/indexer/pkg/rpc"
)

// NodeHealth summarizes real-time oxcoind node telemetry without exposing private keys.
type NodeHealth struct {
	CheckedAtUTC string `json:"checked_at_utc"`
	Reachable    bool   `json:"reachable"`
	Chain        string `json:"chain,omitempty"`
	Blocks       int64  `json:"blocks,omitempty"`
	Headers      int64  `json:"headers,omitempty"`
	BestHash     string `json:"best_block_hash,omitempty"`
	Connections  int    `json:"connections,omitempty"`
	MempoolTxs   int    `json:"mempool_txs,omitempty"`
	Error        string `json:"error,omitempty"`
}

// RPCCaller abstracts oxcoind JSON-RPC calls for testing.
type RPCCaller interface {
	Call(ctx context.Context, method string, params ...any) (json.RawMessage, error)
}

// Agent monitors a local oxcoind node and serves health telemetry.
type Agent struct {
	rpc RPCCaller
}

// New creates a new node agent bound to an RPC caller.
func New(caller RPCCaller) *Agent {
	return &Agent{rpc: caller}
}

// CollectHealth queries getblockchaininfo, getnetworkinfo, and getmempoolinfo from oxcoind.
func (a *Agent) CollectHealth(ctx context.Context) NodeHealth {
	out := NodeHealth{
		CheckedAtUTC: time.Now().UTC().Format(time.RFC3339),
	}

	rawChain, err := a.rpc.Call(ctx, "getblockchaininfo")
	if err != nil {
		out.Error = err.Error()
		return out
	}
	var chainInfo struct {
		Chain         string `json:"chain"`
		Blocks        int64  `json:"blocks"`
		Headers       int64  `json:"headers"`
		BestBlockHash string `json:"bestblockhash"`
	}
	if err := json.Unmarshal(rawChain, &chainInfo); err != nil {
		out.Error = err.Error()
		return out
	}

	out.Reachable = true
	out.Chain = chainInfo.Chain
	out.Blocks = chainInfo.Blocks
	out.Headers = chainInfo.Headers
	out.BestHash = chainInfo.BestBlockHash

	if rawNet, err := a.rpc.Call(ctx, "getnetworkinfo"); err == nil {
		var netInfo struct {
			Connections int `json:"connections"`
		}
		if json.Unmarshal(rawNet, &netInfo) == nil {
			out.Connections = netInfo.Connections
		}
	}

	if rawMem, err := a.rpc.Call(ctx, "getmempoolinfo"); err == nil {
		var memInfo struct {
			Size int `json:"size"`
		}
		if json.Unmarshal(rawMem, &memInfo) == nil {
			out.MempoolTxs = memInfo.Size
		}
	}

	return out
}

// Handler returns an HTTP handler exposing /healthz (read-only).
func (a *Agent) Handler() http.Handler {
	return a.HandlerWithVerifier(nil)
}

// HandlerWithVerifier exposes /healthz and optional signed /api/v1/command endpoint.
func (a *Agent) HandlerWithVerifier(verifier *CommandVerifier) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		health := a.CollectHealth(r.Context())
		status := http.StatusOK
		if !health.Reachable {
			status = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(health)
	})
	if verifier != nil {
		mux.HandleFunc("POST /api/v1/command", a.HandleCommand(verifier))
	}
	return mux
}

// LoadMTLSConfig loads a strict TLS 1.3 mutual-TLS configuration from PEM files.
func LoadMTLSConfig(certFile, keyFile, clientCAFile string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	caPEM, err := os.ReadFile(clientCAFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("node-agent: failed to parse client CA PEM")
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}, nil
}

var _ RPCCaller = (*rpc.Client)(nil)

