package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/oxcoin/mining-gateway/internal/rpc"
	"github.com/oxcoin/mining-gateway/internal/stratum"
)

type httpPoolSink struct {
	baseURL string
	client  *http.Client
}

func (h *httpPoolSink) RecordShare(ctx context.Context, ev stratum.ShareEvent) error {
	body, err := json.Marshal(map[string]any{
		"share_id":   ev.ShareID,
		"worker":     ev.Worker,
		"difficulty": ev.Difficulty,
		"job_id":     ev.JobID,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/api/v1/shares", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	if ev.IsBlock && ev.BlockHash != "" {
		blkBody, _ := json.Marshal(map[string]any{
			"block_hash":  ev.BlockHash,
			"height":      ev.Height,
			"reward_sats": ev.RewardSats,
			"finder":      ev.Worker,
		})
		breq, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/api/v1/blocks", bytes.NewReader(blkBody))
		if err != nil {
			return err
		}
		breq.Header.Set("Content-Type", "application/json")
		bresp, err := h.client.Do(breq)
		if err != nil {
			return err
		}
		_ = bresp.Body.Close()
	}
	return nil
}

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:3333", "Stratum V1 TCP listen address")
	rpcURL := flag.String("rpc-url", "http://127.0.0.1:29443", "oxcoind JSON-RPC endpoint")
	rpcUser := flag.String("rpc-user", "oxcdev", "oxcoind RPC username")
	rpcPass := flag.String("rpc-pass", "oxcdev_regtest_only_secret", "oxcoind RPC password")
	payoutAddr := flag.String("payout-address", "", "OXCoin Bech32 payout address (e.g. roxc1...)")
	shareDiffNum := flag.Uint64("diff-num", 1, "Share difficulty numerator")
	shareDiffDen := flag.Uint64("diff-den", 1000000, "Share difficulty denominator (default 1/1000000 for regtest)")
	poolURL := flag.String("pool-url", "", "Optional mining-pool HTTP URL to forward shares/blocks")
	pollSec := flag.Int("poll-sec", 2, "Template poll interval in seconds")
	flag.Parse()

	if *payoutAddr == "" {
		fmt.Fprintln(os.Stderr, "error: -payout-address is required (e.g. roxc1...)")
		os.Exit(2)
	}

	rpcClient := rpc.NewClient(*rpcURL, *rpcUser, *rpcPass)
	var sink stratum.ShareSink = stratum.NoopShareSink{}
	if *poolURL != "" {
		sink = &httpPoolSink{
			baseURL: *poolURL,
			client:  &http.Client{Timeout: 5 * time.Second},
		}
	}

	srv, err := stratum.NewServer(stratum.Config{
		ListenAddr:      *listenAddr,
		PayoutAddress:   *payoutAddr,
		ShareDiffNum:    *shareDiffNum,
		ShareDiffDen:    *shareDiffDen,
		Extranonce2Size: 4,
		PollInterval:    time.Duration(*pollSec) * time.Second,
	}, rpcClient, sink)
	if err != nil {
		log.Fatalf("init stratum server: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Printf("OXCoin Mining Gateway (Stratum V1) listening on %s -> oxcoind %s", *listenAddr, *rpcURL)
	if err := srv.Start(ctx); err != nil {
		log.Fatalf("stratum server error: %v", err)
	}
}

