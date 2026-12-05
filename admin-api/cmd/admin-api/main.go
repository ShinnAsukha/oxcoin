package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/oxcoin/admin-api/internal/server"
)

func main() {
	listenAddr := flag.String("listen", "127.0.0.1:19430", "admin-api listen address")
	token := flag.String("token", os.Getenv("OXC_ADMIN_TOKEN"), "bearer token (or OXC_ADMIN_TOKEN env)")
	nodeAgent := flag.String("node-agent", "http://127.0.0.1:19420/healthz", "node-agent healthz URL")
	publicAPI := flag.String("public-api", "http://127.0.0.1:19410/api/v1/chain/info", "public-api chain info URL")
	poolAPI := flag.String("pool-api", "http://127.0.0.1:19350/api/v1/stats", "mining-pool stats URL")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := server.New(server.Config{
		BearerToken:  *token,
		NodeAgentURL: *nodeAgent,
		PublicAPIURL: *publicAPI,
		PoolAPIURL:   *poolAPI,
	}, nil)

	httpSrv := &http.Server{Addr: *listenAddr, Handler: srv}
	go func() {
		<-ctx.Done()
		_ = httpSrv.Close()
	}()

	log.Printf("OXCoin Admin API (non-consensus, read-only) listening on %s", *listenAddr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

