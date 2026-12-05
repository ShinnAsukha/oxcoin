package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	walletdesktop "github.com/oxcoin/wallet-desktop"
	"github.com/oxcoin/wallet-desktop/internal/app"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:19440", "wallet-desktop loopback listen address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:    *listenAddr,
		Handler: app.New(walletdesktop.WebFS),
	}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	log.Printf("OXCoin Desktop Wallet listening on http://%s", *listenAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
