package store_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
)

func TestIncrementalWALReplayAndRollback(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "blocks.wal")

	b0 := makeBlock(0, "h0", "", []rpc.TxVerbose{coinbaseTx("cb0", "roxc1qgen", 50.0)})
	b1 := makeBlock(1, "h1", "h0", []rpc.TxVerbose{coinbaseTx("cb1", "roxc1qalice", 50.0)})
	b2 := makeBlock(2, "h2", "h1", []rpc.TxVerbose{coinbaseTx("cb2", "roxc1qbob", 50.0)})
	b2New := makeBlock(2, "h2b", "h1", []rpc.TxVerbose{coinbaseTx("cb2b", "roxc1qcarol", 50.0)})

	for _, b := range []*rpc.BlockVerbose{b0, b1, b2} {
		if err := store.AppendBlockWAL(walPath, b); err != nil {
			t.Fatalf("AppendBlockWAL: %v", err)
		}
	}
	if err := store.AppendRollbackWAL(walPath); err != nil {
		t.Fatalf("AppendRollbackWAL: %v", err)
	}
	if err := store.AppendBlockWAL(walPath, b2New); err != nil {
		t.Fatalf("AppendBlockWAL b2New: %v", err)
	}

	s, err := store.ReplayWAL(walPath)
	if err != nil {
		t.Fatalf("ReplayWAL: %v", err)
	}
	if st := s.Status(); st.TipHeight != 2 || st.TipHash != "h2b" || st.ReorgCount != 1 {
		t.Fatalf("unexpected WAL replay status: %+v", st)
	}
	if s.GetAddressSummary("roxc1qbob").BalanceSat != 0 {
		t.Fatalf("expected orphaned bob balance 0")
	}
	if s.GetAddressSummary("roxc1qcarol").BalanceSat != 50_0000_0000 {
		t.Fatalf("expected carol 50 OXC")
	}
}

func BenchmarkIncrementalWAL500Blocks(b *testing.B) {
	for i := 0; i < b.N; i++ {
		walPath := filepath.Join(b.TempDir(), "bench.wal")
		prev := ""
		for h := int64(0); h < 500; h++ {
			hash := fmt.Sprintf("h%d", h)
			blk := makeBlock(h, hash, prev, []rpc.TxVerbose{coinbaseTx(fmt.Sprintf("cb%d", h), "roxc1qalice", 50.0)})
			if err := store.AppendBlockWAL(walPath, blk); err != nil {
				b.Fatal(err)
			}
			prev = hash
		}
	}
}

