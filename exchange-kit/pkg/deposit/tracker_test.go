package deposit_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/oxcoin/exchange-kit/pkg/deposit"
	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/network"
)

func TestDepositTrackerMultiOutputDuplicateAndReorg(t *testing.T) {
	prog := make([]byte, 20)
	prog[0] = 0x11
	toxcAddr, _ := bech32.EncodeSegWitAddress(network.Testnet.Bech32HRP, 0, prog)

	tr := deposit.NewTracker(network.Testnet, 6)
	txid := strings.Repeat("aa", 32)

	// Multi-output in same txid: vout 0 and vout 1 must be tracked separately
	r0, err := tr.ObserveOutput("u1", toxcAddr, txid, 0, 100_000_000, 100, "blk100", 105)
	if err != nil || r0.Status != deposit.StatusConfirmed || r0.Confirmations != 6 {
		t.Fatalf("expected CONFIRMED at 6 confs, got %+v (%v)", r0, err)
	}
	r1, err := tr.ObserveOutput("u2", toxcAddr, txid, 1, 200_000_000, 100, "blk100", 102)
	if err != nil || r1.Status != deposit.StatusPending {
		t.Fatalf("expected PENDING at 3 confs, got %+v (%v)", r1, err)
	}

	// Duplicate txid:vout must fail
	if _, err := tr.ObserveOutput("u1", toxcAddr, txid, 0, 100_000_000, 100, "blk100", 105); !errors.Is(err, deposit.ErrDuplicateOutpoint) {
		t.Fatalf("expected ErrDuplicateOutpoint, got %v", err)
	}

	// Bitcoin address must be rejected
	if _, err := tr.ObserveOutput("u1", "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", txid, 2, 100_000_000, 100, "blk100", 105); err == nil {
		t.Fatalf("expected error for bc1 address")
	}

	// Reorg of blk100 must revert records to REORGED
	tr.HandleReorg("blk100", 104)
	got, _ := tr.Get(txid, 0)
	if got.Status != deposit.StatusReorged || got.Confirmations != 0 {
		t.Fatalf("expected REORGED after orphan, got %+v", got)
	}
}

