package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
	"github.com/oxcoin/public-api/internal/ratelimit"
	"github.com/oxcoin/public-api/internal/server"
	"github.com/oxcoin/wallet-core/pkg/network"
)

func main() {
	netName := flag.String("network", "regtest", "OXCoin network (mainnet, testnet, regtest)")
	rpcURL := flag.String("rpc-url", "http://127.0.0.1:29443", "oxcoind JSON-RPC URL")
	rpcUser := flag.String("rpc-user", "oxcdev", "oxcoind RPC user")
	rpcPass := flag.String("rpc-pass", "oxcdev_regtest_only_secret", "oxcoind RPC password")
	listenAddr := flag.String("listen", "127.0.0.1:19410", "public-api HTTP listen address")
	snapshotPath := flag.String("snapshot", "", "optional path to persistent indexer snapshot JSON")
	rps := flag.Float64("rps", 20, "rate limit requests per second per IP")
	burst := flag.Float64("burst", 40, "rate limit burst per IP")
	flag.Parse()

	netCfg, err := network.ByName(*netName)
	if err != nil {
		log.Fatalf("invalid network: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := rpc.NewClient(*rpcURL, *rpcUser, *rpcPass)
	idx := store.NewStore()
	if err := idx.LoadSnapshot(*snapshotPath); err != nil {
		log.Printf("snapshot load warning: %v", err)
	}

	go func() {
		if err := idx.SyncToTip(ctx, client); err != nil {
			log.Printf("initial sync warning: %v", err)
		} else {
			_ = idx.SaveSnapshot(*snapshotPath)
		}
		ticker := time.NewTicker(3 * time.Second)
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

	srv := server.New(netCfg, idx, client, ratelimit.NewIPLimiter(*rps, *burst))
	httpSrv := &http.Server{Addr: *listenAddr, Handler: srv}
	go func() {
		<-ctx.Done()
		_ = httpSrv.Close()
	}()

	log.Printf("OXCoin Public API (%s) listening on %s", netCfg.Name, *listenAddr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
