package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
)

func main() {
	rpcURL := flag.String("rpc-url", "http://127.0.0.1:29443", "oxcoind JSON-RPC URL")
	rpcUser := flag.String("rpc-user", "oxcdev", "oxcoind RPC user")
	rpcPass := flag.String("rpc-pass", "oxcdev_regtest_only_secret", "oxcoind RPC password")
	listenAddr := flag.String("listen", "127.0.0.1:19400", "indexer HTTP status listen address")
	snapshotPath := flag.String("snapshot", "data/indexer-snapshot.json", "path to persistent indexer snapshot JSON")
	pollInterval := flag.Duration("poll", 5*time.Second, "block sync poll interval")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := rpc.NewClient(*rpcURL, *rpcUser, *rpcPass)
	idx := store.NewStore()
	if err := idx.LoadSnapshot(*snapshotPath); err != nil {
		log.Printf("snapshot load warning: %v", err)
	}

	if err := idx.SyncToTip(ctx, client); err != nil {
		log.Printf("initial sync warning: %v", err)
	} else {
		_ = idx.SaveSnapshot(*snapshotPath)
	}

	go func() {
		ticker := time.NewTicker(*pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				_ = idx.SaveSnapshot(*snapshotPath)
				return
			case <-ticker.C:
				if err := idx.SyncToTip(ctx, client); err != nil {
					log.Printf("sync error: %v", err)
				} else {
					_ = idx.SaveSnapshot(*snapshotPath)
				}
			}
		}
	}()

	if *snapshotPath != "" {
		go func() {
			snapTicker := time.NewTicker(2 * time.Second)
			defer snapTicker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-snapTicker.C:
					_ = idx.SaveSnapshot(*snapshotPath)
				}
			}
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(idx.Status())
	})

	srv := &http.Server{Addr: *listenAddr, Handler: mux}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Printf("OXCoin Indexer listening on %s", *listenAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
