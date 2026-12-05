package miner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oxcoin/mining-gateway/internal/pow"
)

// Config configures the SHA-256d Development CPU Miner (for regtest testing only).
type Config struct {
	ServerAddr string
	Worker     string
	MaxShares  int // Stop after this many accepted shares (0 = unlimited)
}

// Stats holds miner counters.
type Stats struct {
	HashesAttempted uint64
	SharesSubmitted uint64
	SharesAccepted  uint64
	SharesRejected  uint64
}

type jobWork struct {
	jobID          string
	prevHash       [32]byte
	coinb1         []byte
	coinb2         []byte
	merkleBranches [][32]byte
	version        uint32
	nbits          uint32
	ntime          uint32
	ntimeHex       string
	cleanJobs      bool
}

// Run connects to a Stratum V1 server and mines using real Double SHA-256 PoW.
func Run(ctx context.Context, cfg Config) (Stats, error) {
	var stats Stats
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", cfg.ServerAddr)
	if err != nil {
		return stats, fmt.Errorf("dial stratum %s: %w", cfg.ServerAddr, err)
	}
	defer conn.Close()

	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	var writeMu sync.Mutex
	send := func(msg any) error {
		b, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		b = append(b, '\n')
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = conn.Write(b)
		return err
	}

	// 1. mining.subscribe
	if err := send(map[string]any{
		"id":     1,
		"method": "mining.subscribe",
		"params": []any{"oxc-dev-cpu-miner/0.1"},
	}); err != nil {
		return stats, err
	}

	// 2. mining.authorize
	if err := send(map[string]any{
		"id":     2,
		"method": "mining.authorize",
		"params": []any{cfg.Worker, "x"},
	}); err != nil {
		return stats, err
	}

	var (
		en1Hex       string
		en2Size      int
		shareTarget  = new(big.Int).Set(pow.Diff1Target)
		mu           sync.Mutex
		currentJob   *jobWork
		jobSerial    atomic.Uint64
		submitIDSeq  atomic.Int64
		pendingSubs  = make(map[int64]chan bool)
		subsMu       sync.Mutex
		readyCh      = make(chan struct{})
		readyOnce    sync.Once
		authorizedCh = make(chan struct{})
		authOnce     sync.Once
	)
	submitIDSeq.Store(10)

	// Reader goroutine
	readErrCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(conn)
		scanner.Buffer(make([]byte, 0, 16*1024), 64*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal([]byte(line), &raw); err != nil {
				continue
			}

			// Server notification?
			if methodRaw, hasMethod := raw["method"]; hasMethod {
				var method string
				_ = json.Unmarshal(methodRaw, &method)
				var params []json.RawMessage
				_ = json.Unmarshal(raw["params"], &params)

				switch method {
				case "mining.set_difficulty":
					if len(params) >= 1 {
						var diff float64
						if err := json.Unmarshal(params[0], &diff); err == nil && diff > 0 {
							// Scale Diff1Target using integer numerator/denominator
							den := uint64(1_000_000_000)
							num := uint64(math.Round(diff * float64(den)))
							if num == 0 {
								num = 1
							}
							mu.Lock()
							shareTarget = pow.DifficultyRatioTarget(num, den)
							mu.Unlock()
						}
					}
				case "mining.notify":
					if len(params) >= 9 {
						jw, err := parseNotify(params)
						if err == nil {
							mu.Lock()
							currentJob = jw
							mu.Unlock()
							jobSerial.Add(1)
						}
					}
				}
				continue
			}

			// Response to our request
			var idFloat float64
			if err := json.Unmarshal(raw["id"], &idFloat); err != nil {
				continue
			}
			id := int64(idFloat)
			switch id {
			case 1:
				var res []json.RawMessage
				if err := json.Unmarshal(raw["result"], &res); err == nil && len(res) >= 3 {
					_ = json.Unmarshal(res[1], &en1Hex)
					_ = json.Unmarshal(res[2], &en2Size)
					readyOnce.Do(func() { close(readyCh) })
				}
			case 2:
				var ok bool
				if err := json.Unmarshal(raw["result"], &ok); err == nil && ok {
					authOnce.Do(func() { close(authorizedCh) })
				}
			default:
				var ok bool
				_ = json.Unmarshal(raw["result"], &ok)
				subsMu.Lock()
				ch, exists := pendingSubs[id]
				if exists {
					delete(pendingSubs, id)
				}
				subsMu.Unlock()
				if exists {
					ch <- ok
					close(ch)
				}
			}
		}
		readErrCh <- scanner.Err()
	}()

	select {
	case <-readyCh:
	case err := <-readErrCh:
		return stats, fmt.Errorf("stratum closed before subscribe: %v", err)
	case <-ctx.Done():
		return stats, ctx.Err()
	}

	select {
	case <-authorizedCh:
	case err := <-readErrCh:
		return stats, fmt.Errorf("stratum closed before authorize: %v", err)
	case <-ctx.Done():
		return stats, ctx.Err()
	}

	en1Bytes, err := hex.DecodeString(en1Hex)
	if err != nil {
		return stats, fmt.Errorf("invalid extranonce1 %q: %w", en1Hex, err)
	}

	var en2Counter uint64
	for {
		if ctx.Err() != nil {
			return stats, nil
		}
		if cfg.MaxShares > 0 && int(stats.SharesAccepted) >= cfg.MaxShares {
			return stats, nil
		}

		mu.Lock()
		job := currentJob
		target := new(big.Int).Set(shareTarget)
		mu.Unlock()

		if job == nil {
			select {
			case <-time.After(20 * time.Millisecond):
				continue
			case <-ctx.Done():
				return stats, nil
			}
		}

		mySerial := jobSerial.Load()
		en2Counter++
		var en2Buf [8]byte
		binary.BigEndian.PutUint64(en2Buf[:], en2Counter)
		en2Bytes := make([]byte, en2Size)
		if en2Size >= 8 {
			copy(en2Bytes[en2Size-8:], en2Buf[:])
		} else {
			copy(en2Bytes, en2Buf[8-en2Size:])
		}
		en2Hex := hex.EncodeToString(en2Bytes)

		var legacyCoinbase bytes.Buffer
		legacyCoinbase.Write(job.coinb1)
		legacyCoinbase.Write(en1Bytes)
		legacyCoinbase.Write(en2Bytes)
		legacyCoinbase.Write(job.coinb2)

		cbTxID := pow.SHA256d(legacyCoinbase.Bytes())
		merkleRoot := pow.ComputeMerkleRoot(cbTxID, job.merkleBranches)

		for nonce := uint32(0); ; nonce++ {
			if ctx.Err() != nil {
				return stats, nil
			}
			if jobSerial.Load() != mySerial {
				break
			}
			hdr := pow.BuildBlockHeader(job.version, job.prevHash, merkleRoot, job.ntime, job.nbits, nonce)
			h := pow.SHA256d(hdr[:])
			stats.HashesAttempted++

			if pow.HashToBigInt(h).Cmp(target) <= 0 {
				subID := submitIDSeq.Add(1)
				respCh := make(chan bool, 1)
				subsMu.Lock()
				pendingSubs[subID] = respCh
				subsMu.Unlock()

				nonceHex := fmt.Sprintf("%08x", nonce)
				stats.SharesSubmitted++
				if err := send(map[string]any{
					"id":     subID,
					"method": "mining.submit",
					"params": []any{cfg.Worker, job.jobID, en2Hex, job.ntimeHex, nonceHex},
				}); err != nil {
					return stats, err
				}

				select {
				case accepted := <-respCh:
					if accepted {
						stats.SharesAccepted++
					} else {
						stats.SharesRejected++
					}
				case <-time.After(5 * time.Second):
					stats.SharesRejected++
				case <-ctx.Done():
					return stats, nil
				}

				if cfg.MaxShares > 0 && int(stats.SharesAccepted) >= cfg.MaxShares {
					return stats, nil
				}
				break // move to next extranonce2 / job
			}
			if nonce == math.MaxUint32 {
				break
			}
		}
	}
}

func parseNotify(params []json.RawMessage) (*jobWork, error) {
	var jobID, prevHex, cb1Hex, cb2Hex, verHex, nbitsHex, ntimeHex string
	var branchesHex []string
	var cleanJobs bool
	if err := json.Unmarshal(params[0], &jobID); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[1], &prevHex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[2], &cb1Hex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[3], &cb2Hex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[4], &branchesHex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[5], &verHex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[6], &nbitsHex); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(params[7], &ntimeHex); err != nil {
		return nil, err
	}
	_ = json.Unmarshal(params[8], &cleanJobs)

	prevHash, err := pow.InternalPrevHashFromStratum(prevHex)
	if err != nil {
		return nil, err
	}
	cb1, err := hex.DecodeString(cb1Hex)
	if err != nil {
		return nil, err
	}
	cb2, err := hex.DecodeString(cb2Hex)
	if err != nil {
		return nil, err
	}
	branches := make([][32]byte, 0, len(branchesHex))
	for _, bh := range branchesHex {
		b, err := hex.DecodeString(bh)
		if err != nil || len(b) != 32 {
			return nil, fmt.Errorf("invalid merkle branch: %s", bh)
		}
		var arr [32]byte
		copy(arr[:], b)
		branches = append(branches, arr)
	}
	ver, err := strconv.ParseUint(verHex, 16, 32)
	if err != nil {
		return nil, err
	}
	nbits, err := strconv.ParseUint(nbitsHex, 16, 32)
	if err != nil {
		return nil, err
	}
	ntime, err := strconv.ParseUint(ntimeHex, 16, 32)
	if err != nil {
		return nil, err
	}
	return &jobWork{
		jobID:          jobID,
		prevHash:       prevHash,
		coinb1:         cb1,
		coinb2:         cb2,
		merkleBranches: branches,
		version:        uint32(ver),
		nbits:          uint32(nbits),
		ntime:          uint32(ntime),
		ntimeHex:       ntimeHex,
		cleanJobs:      cleanJobs,
	}, nil
}
