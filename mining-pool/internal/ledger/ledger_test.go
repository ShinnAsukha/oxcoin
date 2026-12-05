package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPPLNSIntegerMathAndIdempotency(t *testing.T) {
	eng, err := NewEngine("", 10, 100) // 1% fee (100 bps)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}

	// 3 shares: alice=2, bob=1 (total weight=3)
	ins, err := eng.RecordShare("s1", "alice", "j1", 2)
	if err != nil || !ins {
		t.Fatalf("expected s1 inserted, got ins=%v err=%v", ins, err)
	}
	// Duplicate share must be idempotent
	insDup, err := eng.RecordShare("s1", "alice", "j1", 2)
	if err != nil || insDup {
		t.Fatalf("expected duplicate share s1 to be idempotent, got ins=%v err=%v", insDup, err)
	}
	_, _ = eng.RecordShare("s2", "bob", "j1", 1)

	// Block reward = 50 OXC = 5,000,000,000 sats
	// Pool fee = 1% = 50,000,000 sats
	// Distributable = 4,950,000,000 sats
	// Alice (2/3) = 3,300,000,000; Bob (1/3) = 1,650,000,000
	blk, created, err := eng.RecordBlock("blkhash_1", 1, 5_000_000_000, "alice")
	if err != nil || !created {
		t.Fatalf("RecordBlock: created=%v err=%v", created, err)
	}
	if blk.Status != StatusPending {
		t.Fatalf("expected Pending, got %s", blk.Status)
	}

	// Idempotent block recording
	_, created2, err := eng.RecordBlock("blkhash_1", 1, 5_000_000_000, "alice")
	if err != nil || created2 {
		t.Fatalf("expected idempotent RecordBlock, got created=%v err=%v", created2, err)
	}

	aliceBal := eng.GetWorkerBalance("alice")
	bobBal := eng.GetWorkerBalance("bob")
	feePend, feeAvail := eng.GetPoolFeeBalance()

	if aliceBal.PendingSats != 3_300_000_000 || aliceBal.AvailableSats != 0 {
		t.Fatalf("unexpected alice balance: %+v", aliceBal)
	}
	if bobBal.PendingSats != 1_650_000_000 || bobBal.AvailableSats != 0 {
		t.Fatalf("unexpected bob balance: %+v", bobBal)
	}
	if feePend != 50_000_000 || feeAvail != 0 {
		t.Fatalf("unexpected pool fee: pending=%d avail=%d", feePend, feeAvail)
	}
	if err := eng.VerifyTrialBalance(); err != nil {
		t.Fatalf("trial balance failed: %v", err)
	}
}

func TestPPLNSRemainderConservation(t *testing.T) {
	// Test indivisible reward (e.g. 1000 sats split 1:1:1)
	eng, _ := NewEngine("", 10, 0)
	_, _ = eng.RecordShare("s1", "w1", "j1", 1)
	_, _ = eng.RecordShare("s2", "w2", "j1", 1)
	_, _ = eng.RecordShare("s3", "w3", "j1", 1)

	blk, _, err := eng.RecordBlock("blk_rem", 1, 1000, "w1")
	if err != nil {
		t.Fatalf("RecordBlock: %v", err)
	}
	var sum int64
	for _, v := range blk.MinerShares {
		sum += v
	}
	if sum != 1000 {
		t.Fatalf("exact satoshi conservation violated: sum=%d want=1000", sum)
	}
	if err := eng.VerifyTrialBalance(); err != nil {
		t.Fatalf("trial balance failed: %v", err)
	}
}

func TestCoinbaseMaturityAndReorgOrphan(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "pool-ledger.json")

	eng, err := NewEngine(statePath, 100, 0)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	if err := eng.RegisterWorkerPayoutAddress("alice", "roxc1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq22c6a6"); err != nil {
		t.Fatalf("RegisterWorkerPayoutAddress: %v", err)
	}

	_, _ = eng.RecordShare("s1", "alice", "j1", 1)
	_, _, _ = eng.RecordBlock("hash_at_10", 10, 5_000_000_000, "alice")
	_, _, _ = eng.RecordBlock("hash_at_11", 11, 5_000_000_000, "alice")

	// At height 109: block 10 has 99 confirmations -> still Pending
	conf, orph, err := eng.UpdateChainTip(109, func(h int64) (string, error) {
		if h == 10 {
			return "hash_at_10", nil
		}
		return "hash_at_11", nil
	})
	if err != nil || len(conf) != 0 || len(orph) != 0 {
		t.Fatalf("expected 0 confirmed/orphaned at 109, got conf=%v orph=%v err=%v", conf, orph, err)
	}

	// At height 110: block 10 reaches 100 confirmations -> Confirmed;
	// suppose block 11 was reorged out -> canonical hash is "other_hash_11" -> Orphaned!
	conf, orph, err = eng.UpdateChainTip(110, func(h int64) (string, error) {
		if h == 10 {
			return "hash_at_10", nil
		}
		return "other_hash_11", nil
	})
	if err != nil {
		t.Fatalf("UpdateChainTip: %v", err)
	}
	if len(conf) != 1 || conf[0] != "hash_at_10" {
		t.Fatalf("expected hash_at_10 confirmed, got %v", conf)
	}
	if len(orph) != 1 || orph[0] != "hash_at_11" {
		t.Fatalf("expected hash_at_11 orphaned, got %v", orph)
	}

	bal := eng.GetWorkerBalance("alice")
	if bal.PendingSats != 0 || bal.AvailableSats != 5_000_000_000 {
		t.Fatalf("unexpected alice balance after confirm+orphan: %+v", bal)
	}
	if err := eng.VerifyTrialBalance(); err != nil {
		t.Fatalf("trial balance failed: %v", err)
	}

	// Verify JSON persistence & that no private key fields exist on disk
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read statePath: %v", err)
	}
	lower := strings.ToLower(string(raw))
	for _, forbidden := range []string{"private_key", "privkey", "xprv", "mnemonic", "wif"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("forbidden key material field %q found in persisted state", forbidden)
		}
	}

	// Reload from disk and verify balances
	eng2, err := NewEngine(statePath, 100, 0)
	if err != nil {
		t.Fatalf("reload NewEngine: %v", err)
	}
	bal2 := eng2.GetWorkerBalance("alice")
	if bal2.AvailableSats != 5_000_000_000 || bal2.PendingSats != 0 {
		t.Fatalf("reloaded balance mismatch: %+v", bal2)
	}
}

