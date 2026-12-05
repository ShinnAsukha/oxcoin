package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/node-agent/internal/agent"
)

func main() {
	rpcURL := flag.String("rpc-url", "http://127.0.0.1:29443", "oxcoind JSON-RPC URL")
	rpcUser := flag.String("rpc-user", "oxcdev", "oxcoind RPC user")
	rpcPass := flag.String("rpc-pass", "oxcdev_regtest_only_secret", "oxcoind RPC password")
	listenAddr := flag.String("listen", "127.0.0.1:19420", "node-agent listen address")
	tlsCert := flag.String("tls-cert", "", "optional mTLS server cert PEM")
	tlsKey := flag.String("tls-key", "", "optional mTLS server key PEM")
	tlsCA := flag.String("tls-client-ca", "", "optional mTLS client CA PEM")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ag := agent.New(rpc.NewClient(*rpcURL, *rpcUser, *rpcPass))
	srv := &http.Server{
		Addr:    *listenAddr,
		Handler: ag.Handler(),
	}

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	if *tlsCert != "" && *tlsKey != "" && *tlsCA != "" {
		tlsCfg, err := agent.LoadMTLSConfig(*tlsCert, *tlsKey, *tlsCA)
		if err != nil {
			log.Fatalf("mTLS config error: %v", err)
		}
		srv.TLSConfig = tlsCfg
		log.Printf("OXCoin Node Agent (mTLS) listening on %s", *listenAddr)
		if err := srv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
		return
	}

	log.Printf("OXCoin Node Agent (loopback HTTP) listening on %s", *listenAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

