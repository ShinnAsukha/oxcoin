package auxpow_test

import (
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/oxcoin/merged-mining/pkg/auxpow"
)

func dsha(b []byte) [32]byte {
	f := sha256.Sum256(b)
	return sha256.Sum256(f[:])
}

func TestAuxPoWMerkleVerification(t *testing.T) {
	leaf := dsha([]byte("oxcoin-aux-block-header"))
	sib0 := dsha([]byte("sibling-0"))
	sib1 := dsha([]byte("sibling-1"))

	// index = 2 (binary 10): level 0 -> leaf on left (bit 0 = 0), level 1 -> sib1 on left (bit 1 = 1)
	h0 := dsha(append(leaf[:], sib0[:]...))
	expectedRoot := dsha(append(sib1[:], h0[:]...))

	proof := auxpow.Proof{
		ChainID:        auxpow.OXCoinAuxPoWChainID,
		AuxBlockHash:   leaf,
		CoinbaseBranch: [][32]byte{sib0, sib1},
		CoinbaseIndex:  2,
		CoinbaseRoot:   expectedRoot,
	}

	if err := auxpow.Verify(proof); err != nil {
		t.Fatalf("expected valid AuxPoW proof, got %v", err)
	}

	// Wrong chain ID must be rejected
	badChain := proof
	badChain.ChainID = 0x1234
	if err := auxpow.Verify(badChain); !errors.Is(err, auxpow.ErrInvalidChainID) {
		t.Fatalf("expected ErrInvalidChainID, got %v", err)
	}

	// Tampered root must be rejected
	badRoot := proof
	badRoot.CoinbaseRoot[0] ^= 0xff
	if err := auxpow.Verify(badRoot); !errors.Is(err, auxpow.ErrInvalidMerkleBranch) {
		t.Fatalf("expected ErrInvalidMerkleBranch, got %v", err)
	}
}

