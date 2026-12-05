package store_test

import (
	"testing"

	"github.com/oxcoin/indexer/pkg/rpc"
	"github.com/oxcoin/indexer/pkg/store"
)

func makeBlock(height int64, hash, prevHash string, txs []rpc.TxVerbose) *rpc.BlockVerbose {
	return &rpc.BlockVerbose{
		Hash:              hash,
		Height:            height,
		PreviousBlockHash: prevHash,
		Time:              1700000000 + height*600,
		Tx:                txs,
	}
}

func coinbaseTx(txid, addr string, val float64) rpc.TxVerbose {
	var tx rpc.TxVerbose
	tx.TxID = txid
	tx.Vin = []struct {
		TxID     string `json:"txid"`
		Vout     uint32 `json:"vout"`
		Coinbase string `json:"coinbase,omitempty"`
	}{{Coinbase: "0100"}}
	tx.Vout = []struct {
		Value        float64 `json:"value"`
		N            uint32  `json:"n"`
		ScriptPubKey struct {
			Address string `json:"address"`
			Type    string `json:"type"`
		} `json:"scriptPubKey"`
	}{{Value: val, N: 0}}
	tx.Vout[0].ScriptPubKey.Address = addr
	return tx
}

func TestReorgRollbackRestoresUTXOs(t *testing.T) {
	s := store.NewStore()

	// Genesis (coinbase unspendable)
	if err := s.ApplyBlock(makeBlock(0, "h0", "", []rpc.TxVerbose{coinbaseTx("cb0", "roxc1qgen", 50.0)})); err != nil {
		t.Fatalf("genesis: %v", err)
	}
	if bal := s.GetAddressSummary("roxc1qgen").BalanceSat; bal != 0 {
		t.Fatalf("expected genesis coinbase unspendable (0 sat), got %d", bal)
	}

	// Block 1: cb1 pays 50 OXC to Alice
	if err := s.ApplyBlock(makeBlock(1, "h1", "h0", []rpc.TxVerbose{coinbaseTx("cb1", "roxc1qalice", 50.0)})); err != nil {
		t.Fatalf("block 1: %v", err)
	}
	if bal := s.GetAddressSummary("roxc1qalice").BalanceSat; bal != 50_0000_0000 {
		t.Fatalf("expected 5000000000 sat, got %d", bal)
	}

	// Block 2a: Alice spends cb1:0 -> Bob (30 OXC) + Alice change (19.9999 OXC)
	spendTx := rpc.TxVerbose{TxID: "tx2a"}
	spendTx.Vin = []struct {
		TxID     string `json:"txid"`
		Vout     uint32 `json:"vout"`
		Coinbase string `json:"coinbase,omitempty"`
	}{{TxID: "cb1", Vout: 0}}
	spendTx.Vout = make([]struct {
		Value        float64 `json:"value"`
		N            uint32  `json:"n"`
		ScriptPubKey struct {
			Address string `json:"address"`
			Type    string `json:"type"`
		} `json:"scriptPubKey"`
	}, 2)
	spendTx.Vout[0].Value = 30.0
	spendTx.Vout[0].N = 0
	spendTx.Vout[0].ScriptPubKey.Address = "roxc1qbob"
	spendTx.Vout[1].Value = 19.9999
	spendTx.Vout[1].N = 1
	spendTx.Vout[1].ScriptPubKey.Address = "roxc1qalice"

	if err := s.ApplyBlock(makeBlock(2, "h2a", "h1", []rpc.TxVerbose{coinbaseTx("cb2a", "roxc1qminer", 50.0), spendTx})); err != nil {
		t.Fatalf("block 2a: %v", err)
	}
	if bal := s.GetAddressSummary("roxc1qbob").BalanceSat; bal != 30_0000_0000 {
		t.Fatalf("bob balance = %d", bal)
	}

	// Reorg: rollback block 2a -> Alice must get her 50 OXC UTXO back, Bob must have 0
	if err := s.RollbackTip(); err != nil {
		t.Fatalf("RollbackTip: %v", err)
	}
	if bal := s.GetAddressSummary("roxc1qalice").BalanceSat; bal != 50_0000_0000 {
		t.Fatalf("expected Alice 50 OXC restored, got %d", bal)
	}
	if bal := s.GetAddressSummary("roxc1qbob").BalanceSat; bal != 0 {
		t.Fatalf("expected Bob 0 after reorg, got %d", bal)
	}
	if st := s.Status(); st.TipHeight != 1 || st.ReorgCount != 1 {
		t.Fatalf("unexpected status after rollback: %+v", st)
	}
}

func TestSnapshotPersistenceAndRecentBlocks(t *testing.T) {
	s := store.NewStore()
	_ = s.ApplyBlock(makeBlock(0, "h0", "", []rpc.TxVerbose{coinbaseTx("cb0", "roxc1qgen", 50.0)}))
	_ = s.ApplyBlock(makeBlock(1, "h1", "h0", []rpc.TxVerbose{coinbaseTx("cb1", "roxc1qalice", 50.0)}))

	recent := s.GetRecentBlocks(5)
	if len(recent) != 2 || recent[0].Height != 1 || recent[1].Height != 0 {
		t.Fatalf("unexpected recent blocks: %+v", recent)
	}
	alice := s.GetAddressSummary("roxc1qalice")
	if len(alice.TxIDs) != 1 || alice.TxIDs[0] != "cb1" {
		t.Fatalf("expected cb1 in alice txids, got %+v", alice.TxIDs)
	}

	snapPath := t.TempDir() + "/indexer-snapshot.json"
	if err := s.SaveSnapshot(snapPath); err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}

	s2 := store.NewStore()
	if err := s2.LoadSnapshot(snapPath); err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	if st := s2.Status(); st.TipHeight != 1 || st.TipHash != "h1" {
		t.Fatalf("unexpected restored status: %+v", st)
	}
	if bal := s2.GetAddressSummary("roxc1qalice").BalanceSat; bal != 50_0000_0000 {
		t.Fatalf("expected 50 OXC after LoadSnapshot, got %d", bal)
	}
}
