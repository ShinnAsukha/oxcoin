package auxpow

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

const OXCoinAuxPoWChainID uint32 = 0x4F58 // "OX"

var (
	ErrInvalidChainID      = errors.New("auxpow: invalid OXCoin chain ID")
	ErrInvalidMerkleBranch = errors.New("auxpow: merkle branch verification failed")
)

// Proof represents a minimal AuxPoW (Merged Mining) Merkle proof linking an
// OXCoin block hash to a parent chain's coinbase commitment and block header.
type Proof struct {
	ChainID       uint32
	AuxBlockHash  [32]byte
	CoinbaseBranch [][32]byte
	CoinbaseIndex uint32
	CoinbaseRoot  [32]byte
}

// ComputeMerkleRoot folds leafHash up through branch using index bit-order (Double SHA-256).
func ComputeMerkleRoot(leafHash [32]byte, branch [][32]byte, index uint32) [32]byte {
	curr := leafHash
	for i, sibling := range branch {
		var buf [64]byte
		if (index>>uint(i))&1 == 1 {
			copy(buf[:32], sibling[:])
			copy(buf[32:], curr[:])
		} else {
			copy(buf[:32], curr[:])
			copy(buf[32:], sibling[:])
		}
		first := sha256.Sum256(buf[:])
		curr = sha256.Sum256(first[:])
	}
	return curr
}

// Verify checks the OXCoin AuxPoW chain ID and verifies that AuxBlockHash
// commits cleanly into CoinbaseRoot via CoinbaseBranch.
func Verify(p Proof) error {
	if p.ChainID != OXCoinAuxPoWChainID {
		return ErrInvalidChainID
	}
	root := ComputeMerkleRoot(p.AuxBlockHash, p.CoinbaseBranch, p.CoinbaseIndex)
	if root != p.CoinbaseRoot {
		return ErrInvalidMerkleBranch
	}
	return nil
}

// EncodeHeaderVersionWithAuxPoW sets the AuxPoW bit (0x00000100) and ChainID in a block version.
func EncodeHeaderVersionWithAuxPoW(baseVersion int32, chainID uint32) uint32 {
	v := uint32(baseVersion) & 0x000000ff
	v |= 0x00000100
	v |= (chainID << 16)
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return binary.LittleEndian.Uint32(b[:])
}

