package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/oxcoin/mining-pool/internal/api"
	"github.com/oxcoin/mining-pool/internal/ledger"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:8085", "Pool HTTP API listen address")
	statePath := flag.String("state", "data/pool-ledger.json", "Path to JSON-backed ledger state")
	pplnsWindow := flag.Int("pplns-window", 1000, "PPLNS share window size N")
	feeBps := flag.Int64("fee-bps", 100, "Pool fee in basis points (100 = 1%)")
	flag.Parse()

	eng, err := ledger.NewEngine(*statePath, *pplnsWindow, *feeBps)
	if err != nil {
		log.Fatalf("init ledger: %v", err)
	}

	srv := &http.Server{
		Addr:    *listenAddr,
		Handler: api.NewServer(eng),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	log.Printf("OXCoin Mining Pool (PPLNS=%d, fee=%dbps) listening on %s", *pplnsWindow, *feeBps, *listenAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("pool server error: %v", err)
	}
}

