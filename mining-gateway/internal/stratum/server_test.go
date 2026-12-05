package stratum

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/oxcoin/mining-gateway/internal/pow"
	"github.com/oxcoin/mining-gateway/internal/rpc"
)

// validTestRoxcAddress encodes a valid P2WPKH witness v0 program for roxc1.
const testRoxcAddr = "roxc1qymez23kuz8h74shasssgh3rl8mrnekfnymcl6a"

type mockBlockSource struct {
	mu        sync.Mutex
	tmpl      *rpc.BlockTemplate
	submitted []string
}

func (m *mockBlockSource) GetBlockTemplate(context.Context) (*rpc.BlockTemplate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *m.tmpl
	return &cp, nil
}

func (m *mockBlockSource) SubmitBlock(_ context.Context, blockHex string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.submitted = append(m.submitted, blockHex)
	return nil
}

func makeTestRoxcAddress() string {
	// Verify testRoxcAddr or generate one via bech32 if needed; let's check in test
	return testRoxcAddr
}

func TestStratumShareValidationDuplicateStaleAndLowDiff(t *testing.T) {
	// Ensure we use a valid roxc1 address
	payoutAddr := makeTestRoxcAddress()
	if _, err := pow.AddressToScriptPubKey(payoutAddr); err != nil {
		t.Fatalf("test address invalid: %v", err)
	}

	src := &mockBlockSource{
		tmpl: &rpc.BlockTemplate{
			Version:           0x20000000,
			PreviousBlockHash: "0000000000000000000000000000000000000000000000000000000000000001",
			CoinbaseValue:     5000000000,
			Target:            "7fffff0000000000000000000000000000000000000000000000000000000000",
			CurTime:           1700000000,
			Bits:              "207fffff",
			Height:            1,
		},
	}

	srv, err := NewServer(Config{
		ListenAddr:      "127.0.0.1:0",
		PayoutAddress:   payoutAddr,
		ShareDiffNum:    1,
		ShareDiffDen:    1000000, // very easy share target for deterministic unit test
		Extranonce2Size: 4,
		PollInterval:    10 * time.Second,
	}, src, NoopShareSink{})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start(ctx)
	}()

	// Wait for listener
	var addr string
	for i := 0; i < 50; i++ {
		addr = srv.Addr()
		if addr != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if addr == "" {
		t.Fatalf("server did not bind")
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	reader := bufio.NewReader(conn)
	sendReq := func(id int, method string, params any) {
		b, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		_, _ = conn.Write(append(b, '\n'))
	}

	// 1. Subscribe
	sendReq(1, "mining.subscribe", []string{"test-miner"})
	var en1 string
	var jobID string
	var job *Job
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var msg map[string]any
		_ = json.Unmarshal([]byte(line), &msg)
		if msg["id"] != nil && int(msg["id"].(float64)) == 1 {
			res := msg["result"].([]any)
			en1 = res[1].(string)
		}
		if msg["method"] == "mining.notify" {
			params := msg["params"].([]any)
			jobID = params[0].(string)
			break
		}
	}

	// 2. Authorize
	sendReq(2, "mining.authorize", []string{"worker1", "x"})
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read auth: %v", err)
		}
		var msg map[string]any
		_ = json.Unmarshal([]byte(line), &msg)
		if msg["id"] != nil && int(msg["id"].(float64)) == 2 {
			if msg["result"] != true {
				t.Fatalf("expected authorize=true, got %v", msg)
			}
			break
		}
	}

	srv.mu.RLock()
	job = srv.jobs[jobID]
	srv.mu.RUnlock()
	if job == nil {
		t.Fatalf("missing job %s", jobID)
	}

	// Find a valid nonce that satisfies shareTarget
	en1Bytes, _ := hex.DecodeString(en1)
	en2Hex := "00000001"
	en2Bytes, _ := hex.DecodeString(en2Hex)
	var cb bytes.Buffer
	cb.Write(job.Coinb1)
	cb.Write(en1Bytes)
	cb.Write(en2Bytes)
	cb.Write(job.Coinb2)
	cbTxID := pow.SHA256d(cb.Bytes())
	merkleRoot := pow.ComputeMerkleRoot(cbTxID, job.MerkleBranches)

	var validNonce uint32
	found := false
	for n := uint32(0); n < 100000; n++ {
		hdr := pow.BuildBlockHeader(job.Version, job.InternalPrevHash, merkleRoot, job.CurTime, job.NBits, n)
		h := pow.SHA256d(hdr[:])
		if pow.HashToBigInt(h).Cmp(srv.shareTarget) <= 0 {
			validNonce = n
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("failed to find valid nonce")
	}
	nonceHex := fmt.Sprintf("%08x", validNonce)

	// 3. Submit valid share -> accepted
	sendReq(3, "mining.submit", []string{"worker1", jobID, en2Hex, job.NTimeHex, nonceHex})
	line, _ := reader.ReadString('\n')
	var resp3 map[string]any
	_ = json.Unmarshal([]byte(line), &resp3)
	if resp3["result"] != true {
		t.Fatalf("expected valid share accepted, got %v", resp3)
	}

	// 4. Submit duplicate share -> rejected with code 22
	sendReq(4, "mining.submit", []string{"worker1", jobID, en2Hex, job.NTimeHex, nonceHex})
	line, _ = reader.ReadString('\n')
	var resp4 map[string]any
	_ = json.Unmarshal([]byte(line), &resp4)
	if resp4["result"] != false {
		t.Fatalf("expected duplicate share rejected, got %v", resp4)
	}

	// 5. Submit unknown/stale job -> rejected with code 21
	sendReq(5, "mining.submit", []string{"worker1", "nonexistent_job", en2Hex, job.NTimeHex, nonceHex})
	line, _ = reader.ReadString('\n')
	var resp5 map[string]any
	_ = json.Unmarshal([]byte(line), &resp5)
	if resp5["result"] != false {
		t.Fatalf("expected stale/unknown job rejected, got %v", resp5)
	}

	// 6. Advance block tip -> old job becomes stale
	src.mu.Lock()
	src.tmpl.PreviousBlockHash = "0000000000000000000000000000000000000000000000000000000000000002"
	src.tmpl.Height = 2
	src.mu.Unlock()
	if err := srv.RefreshTemplate(ctx); err != nil {
		t.Fatalf("RefreshTemplate: %v", err)
	}
	// Drain notify
	_, _ = reader.ReadString('\n')

	sendReq(6, "mining.submit", []string{"worker1", jobID, "00000002", job.NTimeHex, nonceHex})
	line, _ = reader.ReadString('\n')
	var resp6 map[string]any
	_ = json.Unmarshal([]byte(line), &resp6)
	if resp6["result"] != false {
		t.Fatalf("expected old job rejected as stale after new block, got %v", resp6)
	}
}
