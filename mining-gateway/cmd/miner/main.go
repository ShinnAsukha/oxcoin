package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/oxcoin/mining-gateway/internal/miner"
)

func main() {
	serverAddr := flag.String("server", "127.0.0.1:3333", "Stratum V1 gateway address")
	worker := flag.String("worker", "roxc_dev.worker1", "Worker name")
	maxShares := flag.Int("max-shares", 1, "Stop after N accepted shares (0 = run continuously)")
	timeoutSec := flag.Int("timeout-sec", 30, "Maximum runtime in seconds (0 = unlimited)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *timeoutSec > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(*timeoutSec)*time.Second)
		defer cancel()
	}

	log.Printf("OXCoin SHA-256d Dev CPU Miner (REGTEST ONLY) -> %s (worker=%s)", *serverAddr, *worker)
	stats, err := miner.Run(ctx, miner.Config{
		ServerAddr: *serverAddr,
		Worker:     *worker,
		MaxShares:  *maxShares,
	})
	if err != nil {
		log.Fatalf("miner error: %v", err)
	}
	log.Printf("Miner finished: hashes=%d submitted=%d accepted=%d rejected=%d",
		stats.HashesAttempted, stats.SharesSubmitted, stats.SharesAccepted, stats.SharesRejected)
}

