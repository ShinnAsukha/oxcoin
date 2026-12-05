package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"runtime"
	"sync"
	"sync/atomic"
)

func doubleSHA256(b []byte) [32]byte {
	h1 := sha256.Sum256(b)
	return sha256.Sum256(h1[:])
}

func reverseBytes(b []byte) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[len(b)-1-i]
	}
	return out
}

func compactToTarget(bits uint32) *big.Int {
	exponent := bits >> 24
	mantissa := bits & 0x007fffff
	target := big.NewInt(int64(mantissa))
	if exponent <= 3 {
		target.Rsh(target, uint(8*(3-exponent)))
	} else {
		target.Lsh(target, uint(8*(exponent-3)))
	}
	return target
}

func pushBytes(data []byte) []byte {
	var buf bytes.Buffer
	if len(data) < 76 {
		buf.WriteByte(byte(len(data)))
	} else {
		buf.WriteByte(0x4c)
		buf.WriteByte(byte(len(data)))
	}
	buf.Write(data)
	return buf.Bytes()
}

func writeVarInt(buf *bytes.Buffer, v uint64) {
	if v < 0xfd {
		buf.WriteByte(byte(v))
	} else if v <= 0xffff {
		buf.WriteByte(0xfd)
		binary.Write(buf, binary.LittleEndian, uint16(v))
	} else {
		buf.WriteByte(0xfe)
		binary.Write(buf, binary.LittleEndian, uint32(v))
	}
}

func buildMerkleRoot(pszTimestamp string, reward int64) [32]byte {
	var scriptSig bytes.Buffer
	// CScript() << 486604799 << CScriptNum(4) << pszTimestamp
	scriptSig.Write([]byte{0x04, 0xff, 0xff, 0x00, 0x1d})
	scriptSig.Write([]byte{0x01, 0x04})
	scriptSig.Write(pushBytes([]byte(pszTimestamp)))

	// Output script: 33 zero bytes + OP_CHECKSIG (provably unspendable, original)
	var scriptPubKey bytes.Buffer
	scriptPubKey.WriteByte(0x21)
	scriptPubKey.Write(make([]byte, 33))
	scriptPubKey.WriteByte(0xac)

	var tx bytes.Buffer
	binary.Write(&tx, binary.LittleEndian, int32(1)) // version
	writeVarInt(&tx, 1)                              // vin count
	tx.Write(make([]byte, 32))                       // prevout hash
	binary.Write(&tx, binary.LittleEndian, uint32(0xffffffff))
	writeVarInt(&tx, uint64(scriptSig.Len()))
	tx.Write(scriptSig.Bytes())
	binary.Write(&tx, binary.LittleEndian, uint32(0xffffffff)) // sequence
	writeVarInt(&tx, 1)                                        // vout count
	binary.Write(&tx, binary.LittleEndian, reward)
	writeVarInt(&tx, uint64(scriptPubKey.Len()))
	tx.Write(scriptPubKey.Bytes())
	binary.Write(&tx, binary.LittleEndian, uint32(0)) // locktime

	return doubleSHA256(tx.Bytes())
}

type GenesisSpec struct {
	Name      string
	Timestamp string
	Time      uint32
	Bits      uint32
	Version   int32
	Reward    int64
}

func mine(spec GenesisSpec) {
	merkle := buildMerkleRoot(spec.Timestamp, spec.Reward)
	target := compactToTarget(spec.Bits)

	var baseHeader [80]byte
	binary.LittleEndian.PutUint32(baseHeader[0:4], uint32(spec.Version))
	// prevBlock = 32 zero bytes [4:36]
	copy(baseHeader[36:68], merkle[:])
	binary.LittleEndian.PutUint32(baseHeader[68:72], spec.Time)
	binary.LittleEndian.PutUint32(baseHeader[72:76], spec.Bits)

	var found atomic.Bool
	var winNonce uint32
	var winHash [32]byte
	var mu sync.Mutex

	workers := runtime.NumCPU()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(start uint32) {
			defer wg.Done()
			hdr := baseHeader
			var hashInt big.Int
			for n := uint64(start); n <= 0xffffffff && !found.Load(); n += uint64(workers) {
				binary.LittleEndian.PutUint32(hdr[76:80], uint32(n))
				h := doubleSHA256(hdr[:])
				hashInt.SetBytes(reverseBytes(h[:]))
				if hashInt.Cmp(target) <= 0 {
					if found.CompareAndSwap(false, true) {
						mu.Lock()
						winNonce = uint32(n)
						winHash = h
						mu.Unlock()
					}
					return
				}
			}
		}(uint32(w))
	}
	wg.Wait()

	fmt.Printf("[%s]\n", spec.Name)
	fmt.Printf("  timestamp   = %q\n", spec.Timestamp)
	fmt.Printf("  nTime       = %d\n", spec.Time)
	fmt.Printf("  nBits       = 0x%08x\n", spec.Bits)
	fmt.Printf("  nNonce      = %d\n", winNonce)
	fmt.Printf("  merkleRoot  = %s\n", hex.EncodeToString(reverseBytes(merkle[:])))
	fmt.Printf("  genesisHash = %s\n\n", hex.EncodeToString(reverseBytes(winHash[:])))
}

func main() {
	const coin = int64(100000000)
	specs := []GenesisSpec{
		{
			Name:      "MAIN",
			Timestamp: "OXCoin Genesis 2026-12-05 — Independent Proof-of-Work Layer 1",
			Time:      1796428800,
			Bits:      0x1e0377ae,
			Version:   1,
			Reward:    50 * coin,
		},
		{
			Name:      "TESTNET",
			Timestamp: "OXCoin Testnet Genesis 2026-12-05",
			Time:      1796428801,
			Bits:      0x1e0377ae,
			Version:   1,
			Reward:    50 * coin,
		},
		{
			Name:      "REGTEST",
			Timestamp: "OXCoin Regtest Genesis 2026-12-05",
			Time:      1796428802,
			Bits:      0x207fffff,
			Version:   1,
			Reward:    50 * coin,
		},
	}
	for _, s := range specs {
		mine(s)
	}
}

