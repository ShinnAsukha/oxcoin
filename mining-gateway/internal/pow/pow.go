package pow

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// SHA256d computes Double SHA-256 of data.
func SHA256d(data []byte) [32]byte {
	first := sha256.Sum256(data)
	return sha256.Sum256(first[:])
}

// ReverseBytes returns a reversed copy of b.
func ReverseBytes(b []byte) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[len(b)-1-i]
	}
	return out
}

// HashToBigInt converts a 32-byte internal-order hash (little-endian 256-bit) to a big.Int.
func HashToBigInt(hash [32]byte) *big.Int {
	be := ReverseBytes(hash[:])
	return new(big.Int).SetBytes(be)
}

// DisplayHexFromInternal converts a 32-byte internal hash to big-endian display hex.
func DisplayHexFromInternal(hash [32]byte) string {
	return hex.EncodeToString(ReverseBytes(hash[:]))
}

// CompactToTarget converts Bitcoin/OXCoin compact nBits (e.g. 0x207fffff) to a 256-bit target.
func CompactToTarget(bits uint32) *big.Int {
	exponent := bits >> 24
	mantissa := bits & 0x007fffff
	if bits&0x00800000 != 0 {
		// Negative compact targets are invalid in PoW; return 0.
		return big.NewInt(0)
	}
	target := new(big.Int).SetUint64(uint64(mantissa))
	if exponent <= 3 {
		target.Rsh(target, uint(8*(3-exponent)))
	} else {
		target.Lsh(target, uint(8*(exponent-3)))
	}
	return target
}

// Diff1Target is Bitcoin/OXCoin difficulty-1 target (0x1d00ffff).
var Diff1Target = CompactToTarget(0x1d00ffff)

// DifficultyToTarget converts a positive integer or fractional Stratum share difficulty
// into a 256-bit target. For regtest testing, difficulty can be < 1 (e.g. 0.0001) or >= 1.
// To avoid floating-point in consensus checks, we also provide DifficultyRatioTarget.
func DifficultyRatioTarget(num, den uint64) *big.Int {
	if num == 0 || den == 0 {
		return new(big.Int).Set(Diff1Target)
	}
	t := new(big.Int).Mul(Diff1Target, new(big.Int).SetUint64(den))
	t.Div(t, new(big.Int).SetUint64(num))
	maxTarget := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	if t.Cmp(maxTarget) > 0 {
		return maxTarget
	}
	return t
}

// StratumPrevHash converts a 64-char big-endian display block hash into Stratum V1 prevhash hex
// (each 4-byte word in the internal hash is byte-swapped, i.e., the 8 4-byte words of display hex are reversed in order).
func StratumPrevHash(displayHex string) (string, error) {
	b, err := hex.DecodeString(displayHex)
	if err != nil || len(b) != 32 {
		return "", fmt.Errorf("invalid display block hash: %s", displayHex)
	}
	internal := ReverseBytes(b)
	swapped := make([]byte, 32)
	for i := 0; i < 32; i += 4 {
		swapped[i+0] = internal[i+3]
		swapped[i+1] = internal[i+2]
		swapped[i+2] = internal[i+1]
		swapped[i+3] = internal[i+0]
	}
	return hex.EncodeToString(swapped), nil
}

// InternalPrevHashFromStratum reverses the Stratum V1 4-byte word swap back to internal 32-byte hash.
func InternalPrevHashFromStratum(stratumHex string) ([32]byte, error) {
	var out [32]byte
	b, err := hex.DecodeString(stratumHex)
	if err != nil || len(b) != 32 {
		return out, fmt.Errorf("invalid stratum prevhash: %s", stratumHex)
	}
	for i := 0; i < 32; i += 4 {
		out[i+0] = b[i+3]
		out[i+1] = b[i+2]
		out[i+2] = b[i+1]
		out[i+3] = b[i+0]
	}
	return out, nil
}

// ComputeMerkleRoot computes the 32-byte internal merkle root from a coinbase txid (internal order)
// and a list of Stratum merkle branch hashes (each 32 bytes internal order).
func ComputeMerkleRoot(coinbaseTxID [32]byte, branch [][32]byte) [32]byte {
	cur := coinbaseTxID
	for _, sibling := range branch {
		var buf [64]byte
		copy(buf[:32], cur[:])
		copy(buf[32:], sibling[:])
		cur = SHA256d(buf[:])
	}
	return cur
}

// BuildMerkleBranches builds the Stratum V1 merkle branch for the coinbase transaction (index 0)
// given all transaction IDs in internal byte order (txids[0] is coinbase, omitted or placeholder).
func BuildMerkleBranches(otherTxIDs [][32]byte) [][32]byte {
	if len(otherTxIDs) == 0 {
		return nil
	}
	// Standard Stratum merkle branch: at each level, take sibling of index 0 (which is level[1]),
	// then pair remaining elements (starting at index 2) to build the next level.
	var branches [][32]byte
	level := make([][32]byte, len(otherTxIDs))
	copy(level, otherTxIDs)
	for len(level) > 0 {
		branches = append(branches, level[0])
		if len(level) == 1 {
			break
		}
		var next [][32]byte
		// Pair elements from index 1 onwards (since index 0 was paired with coinbase)
		rest := level[1:]
		for i := 0; i < len(rest); i += 2 {
			left := rest[i]
			right := left
			if i+1 < len(rest) {
				right = rest[i+1]
			}
			var buf [64]byte
			copy(buf[:32], left[:])
			copy(buf[32:], right[:])
			next = append(next, SHA256d(buf[:]))
		}
		level = next
	}
	return branches
}

// BuildBlockHeader serializes an 80-byte OXCoin/Bitcoin block header.
func BuildBlockHeader(version uint32, prevHash [32]byte, merkleRoot [32]byte, ntime, nbits, nonce uint32) [80]byte {
	var hdr [80]byte
	binary.LittleEndian.PutUint32(hdr[0:4], version)
	copy(hdr[4:36], prevHash[:])
	copy(hdr[36:68], merkleRoot[:])
	binary.LittleEndian.PutUint32(hdr[68:72], ntime)
	binary.LittleEndian.PutUint32(hdr[72:76], nbits)
	binary.LittleEndian.PutUint32(hdr[76:80], nonce)
	return hdr
}

// WriteVarInt appends a Bitcoin CompactSize varint to buf.
func WriteVarInt(buf *bytes.Buffer, n uint64) {
	switch {
	case n < 0xfd:
		buf.WriteByte(byte(n))
	case n <= 0xffff:
		buf.WriteByte(0xfd)
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], uint16(n))
		buf.Write(b[:])
	case n <= 0xffffffff:
		buf.WriteByte(0xfe)
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], uint32(n))
		buf.Write(b[:])
	default:
		buf.WriteByte(0xff)
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], n)
		buf.Write(b[:])
	}
}

// EncodeBIP34Height encodes block height as a minimally-encoded CScriptNum push for BIP34 coinbase scriptSig.
func EncodeBIP34Height(height int64) []byte {
	if height == 0 {
		return []byte{0x01, 0x00}
	}
	var raw []byte
	v := height
	for v > 0 {
		raw = append(raw, byte(v&0xff))
		v >>= 8
	}
	if raw[len(raw)-1]&0x80 != 0 {
		raw = append(raw, 0x00)
	}
	out := make([]byte, 1+len(raw))
	out[0] = byte(len(raw))
	copy(out[1:], raw)
	return out
}

// BuildCoinbaseParts builds Stratum coinb1 and coinb2 for a coinbase transaction.
// extranonce1 + extranonce2 must total extranonceSize bytes (typically 8 bytes).
func BuildCoinbaseParts(height int64, extranonceSize int, coinbaseValue int64, payoutScript []byte, witnessCommitment []byte) (coinb1 []byte, coinb2 []byte) {
	bip34 := EncodeBIP34Height(height)
	tag := []byte("/OXC/")
	scriptSigLen := len(bip34) + len(tag) + extranonceSize

	var b1 bytes.Buffer
	// Version 2
	binary.Write(&b1, binary.LittleEndian, uint32(2))
	// Input count = 1
	b1.WriteByte(0x01)
	// Prevout hash (32 zero bytes) + prevout index (0xffffffff)
	b1.Write(make([]byte, 32))
	binary.Write(&b1, binary.LittleEndian, uint32(0xffffffff))
	// scriptSig length + prefix
	WriteVarInt(&b1, uint64(scriptSigLen))
	b1.Write(bip34)
	b1.Write(tag)

	var b2 bytes.Buffer
	// Sequence
	binary.Write(&b2, binary.LittleEndian, uint32(0xffffffff))
	// Outputs
	outCount := uint64(1)
	if len(witnessCommitment) > 0 {
		outCount = 2
	}
	WriteVarInt(&b2, outCount)
	// Output 0: miner/pool payout
	binary.Write(&b2, binary.LittleEndian, uint64(coinbaseValue))
	WriteVarInt(&b2, uint64(len(payoutScript)))
	b2.Write(payoutScript)
	// Output 1: SegWit witness commitment (if present)
	if len(witnessCommitment) > 0 {
		binary.Write(&b2, binary.LittleEndian, uint64(0))
		WriteVarInt(&b2, uint64(len(witnessCommitment)))
		b2.Write(witnessCommitment)
	}
	// Locktime = 0
	binary.Write(&b2, binary.LittleEndian, uint32(0))

	return b1.Bytes(), b2.Bytes()
}

// LegacyCoinbaseToSegwit converts a legacy coinbase tx (coinb1 + en1 + en2 + coinb2)
// into a SegWit-serialized coinbase tx by inserting marker+flag (0x00, 0x01) and
// the 32-byte zero witness reserved value before locktime.
func LegacyCoinbaseToSegwit(legacy []byte) ([]byte, error) {
	if len(legacy) < 10 {
		return nil, errors.New("coinbase too short")
	}
	var out bytes.Buffer
	// Version (4 bytes)
	out.Write(legacy[:4])
	// SegWit marker & flag
	out.WriteByte(0x00)
	out.WriteByte(0x01)
	// Inputs + Outputs (everything except version[0:4] and locktime[len-4:])
	out.Write(legacy[4 : len(legacy)-4])
	// Witness stack for 1st input: 1 item of 32 zero bytes
	out.WriteByte(0x01)
	out.WriteByte(0x20)
	out.Write(make([]byte, 32))
	// Locktime (4 bytes)
	out.Write(legacy[len(legacy)-4:])
	return out.Bytes(), nil
}

// --- Bech32 / Bech32m Address Decoding (BIP173 / BIP350) ---

const bech32Charset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

func bech32Polymod(values []byte) uint32 {
	gen := [5]uint32{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := uint32(1)
	for _, v := range values {
		b := chk >> 25
		chk = ((chk & 0x1ffffff) << 5) ^ uint32(v)
		for i := 0; i < 5; i++ {
			if (b>>uint(i))&1 != 0 {
				chk ^= gen[i]
			}
		}
	}
	return chk
}

func bech32HRPExpand(hrp string) []byte {
	ret := make([]byte, 0, len(hrp)*2+1)
	for i := 0; i < len(hrp); i++ {
		ret = append(ret, hrp[i]>>5)
	}
	ret = append(ret, 0)
	for i := 0; i < len(hrp); i++ {
		ret = append(ret, hrp[i]&31)
	}
	return ret
}

func convertBits(data []byte, fromBits, toBits uint, pad bool) ([]byte, error) {
	acc := uint(0)
	bits := uint(0)
	var ret []byte
	maxv := uint((1 << toBits) - 1)
	for _, value := range data {
		acc = (acc << fromBits) | uint(value)
		bits += fromBits
		for bits >= toBits {
			bits -= toBits
			ret = append(ret, byte((acc>>bits)&maxv))
		}
	}
	if pad {
		if bits > 0 {
			ret = append(ret, byte((acc<<(toBits-bits))&maxv))
		}
	} else if bits >= fromBits || ((acc<<(toBits-bits))&maxv) != 0 {
		return nil, errors.New("invalid padding bits")
	}
	return ret, nil
}

// AddressToScriptPubKey decodes an OXCoin Bech32/Bech32m address (oxc1.../toxc1.../roxc1...)
// into its witness scriptPubKey bytes.
func AddressToScriptPubKey(addr string) ([]byte, error) {
	lower := strings.ToLower(addr)
	if addr != lower && addr != strings.ToUpper(addr) {
		return nil, errors.New("mixed case bech32 address")
	}
	pos := strings.LastIndexByte(lower, '1')
	if pos < 1 || pos+7 > len(lower) {
		return nil, errors.New("invalid bech32 separator position")
	}
	hrp := lower[:pos]
	if hrp != "oxc" && hrp != "toxc" && hrp != "roxc" {
		return nil, fmt.Errorf("unsupported OXCoin HRP: %s", hrp)
	}
	dataPart := lower[pos+1:]
	vals := make([]byte, len(dataPart))
	for i := 0; i < len(dataPart); i++ {
		idx := strings.IndexByte(bech32Charset, dataPart[i])
		if idx < 0 {
			return nil, fmt.Errorf("invalid bech32 character: %c", dataPart[i])
		}
		vals[i] = byte(idx)
	}
	polymod := bech32Polymod(append(bech32HRPExpand(hrp), vals...))
	if polymod != 1 && polymod != 0x2bc830a3 {
		return nil, errors.New("invalid bech32 checksum")
	}
	witVer := vals[0]
	if witVer > 16 {
		return nil, fmt.Errorf("invalid witness version: %d", witVer)
	}
	if witVer == 0 && polymod != 1 {
		return nil, errors.New("witness v0 requires bech32 checksum")
	}
	if witVer > 0 && polymod != 0x2bc830a3 {
		return nil, errors.New("witness v1+ requires bech32m checksum")
	}
	prog, err := convertBits(vals[1:len(vals)-6], 5, 8, false)
	if err != nil {
		return nil, err
	}
	if len(prog) < 2 || len(prog) > 40 {
		return nil, fmt.Errorf("invalid witness program length: %d", len(prog))
	}
	if witVer == 0 && len(prog) != 20 && len(prog) != 32 {
		return nil, fmt.Errorf("invalid v0 witness program length: %d", len(prog))
	}
	opVer := byte(0x00)
	if witVer > 0 {
		opVer = 0x50 + witVer
	}
	script := make([]byte, 0, 2+len(prog))
	script = append(script, opVer, byte(len(prog)))
	script = append(script, prog...)
	return script, nil
}

