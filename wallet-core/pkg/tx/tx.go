package tx

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"

	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
)

const (
	Coin      int64 = 100_000_000
	DustLimit int64 = 546
	SighashAll byte = 0x01
)

var (
	ErrInsufficientFunds = errors.New("tx: insufficient funds")
	ErrDustOutput        = errors.New("tx: output amount below dust limit")
	ErrInvalidAmount     = errors.New("tx: amount must be positive")
	ErrInvalidFeeRate    = errors.New("tx: fee rate must be positive")
	ErrInvalidUTXO       = errors.New("tx: invalid UTXO")
)

// UTXO represents an unspent P2WPKH output owned by the wallet.
type UTXO struct {
	TxID     string
	Vout     uint32
	Amount   int64
	Key      *hd.ExtendedKey
	Sequence uint32 // 0 = defaults to 0xfffffffd (RBF enabled)
}

// EstimateP2WPKHVBytes estimates the virtual size of a native SegWit P2WPKH transaction.
// Overhead: ~11 vB, P2WPKH input: ~68 vB, P2WPKH output: ~31 vB.
func EstimateP2WPKHVBytes(numInputs, numOutputs int) int64 {
	return int64(11 + numInputs*68 + numOutputs*31)
}

// SelectCoins deterministically selects UTXOs (largest-first) to cover targetAmount + fee.
func SelectCoins(utxos []UTXO, targetAmount, feeRateSatPerVB int64) (selected []UTXO, fee int64, change int64, err error) {
	if targetAmount < DustLimit {
		return nil, 0, 0, ErrDustOutput
	}
	if feeRateSatPerVB <= 0 {
		return nil, 0, 0, ErrInvalidFeeRate
	}
	if len(utxos) == 0 {
		return nil, 0, 0, ErrInsufficientFunds
	}

	sorted := make([]UTXO, len(utxos))
	copy(sorted, utxos)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Amount != sorted[j].Amount {
			return sorted[i].Amount > sorted[j].Amount
		}
		if sorted[i].TxID != sorted[j].TxID {
			return sorted[i].TxID < sorted[j].TxID
		}
		return sorted[i].Vout < sorted[j].Vout
	})

	var total int64
	for _, u := range sorted {
		if u.Amount <= 0 {
			return nil, 0, 0, fmt.Errorf("%w: non-positive amount", ErrInvalidUTXO)
		}
		selected = append(selected, u)
		total += u.Amount

		// Try with 2 outputs (recipient + change)
		feeWithChange := EstimateP2WPKHVBytes(len(selected), 2) * feeRateSatPerVB
		if total >= targetAmount+feeWithChange {
			rem := total - targetAmount - feeWithChange
			if rem >= DustLimit {
				return selected, feeWithChange, rem, nil
			}
			// Change is dust; absorb into fee with 1 output
			return selected, total - targetAmount, 0, nil
		}

		// Try with 1 output (no change)
		feeNoChange := EstimateP2WPKHVBytes(len(selected), 1) * feeRateSatPerVB
		if total >= targetAmount+feeNoChange {
			return selected, total - targetAmount, 0, nil
		}
	}

	return nil, 0, 0, ErrInsufficientFunds
}

// BuildAndSignP2WPKH constructs, signs (BIP143), and serializes a SegWit v0 transaction.
func BuildAndSignP2WPKH(
	net network.Network,
	utxos []UTXO,
	toAddr string,
	amount int64,
	changeAddr string,
	feeRateSatPerVB int64,
) (rawHex string, txid string, fee int64, err error) {
	if amount <= 0 {
		return "", "", 0, ErrInvalidAmount
	}
	if err := network.ValidateAddress(toAddr, net); err != nil {
		return "", "", 0, err
	}
	toScriptPubKey, err := segwitScriptPubKey(toAddr)
	if err != nil {
		return "", "", 0, err
	}

	selected, fee, change, err := SelectCoins(utxos, amount, feeRateSatPerVB)
	if err != nil {
		return "", "", 0, err
	}

	type txOut struct {
		value        int64
		scriptPubKey []byte
	}
	outputs := []txOut{{value: amount, scriptPubKey: toScriptPubKey}}
	if change > 0 {
		if err := network.ValidateAddress(changeAddr, net); err != nil {
			return "", "", 0, fmt.Errorf("invalid change address: %w", err)
		}
		changeScript, err := segwitScriptPubKey(changeAddr)
		if err != nil {
			return "", "", 0, err
		}
		outputs = append(outputs, txOut{value: change, scriptPubKey: changeScript})
	}

	type parsedIn struct {
		txidLE   [32]byte
		vout     uint32
		sequence uint32
		amount   int64
		key      *hd.ExtendedKey
	}
	inputs := make([]parsedIn, len(selected))
	for i, u := range selected {
		if u.Key == nil || !u.Key.IsPrivate() {
			return "", "", 0, fmt.Errorf("%w: input %d missing private key", ErrInvalidUTXO, i)
		}
		txidBytes, err := hex.DecodeString(u.TxID)
		if err != nil || len(txidBytes) != 32 {
			return "", "", 0, fmt.Errorf("%w: input %d invalid txid", ErrInvalidUTXO, i)
		}
		var le [32]byte
		for b := 0; b < 32; b++ {
			le[b] = txidBytes[31-b]
		}
		seq := u.Sequence
		if seq == 0 {
			seq = 0xfffffffd // RBF enabled
		}
		inputs[i] = parsedIn{
			txidLE:   le,
			vout:     u.Vout,
			sequence: seq,
			amount:   u.Amount,
			key:      u.Key,
		}
	}

	// BIP143 precomputed hashes
	var prevoutsBuf bytes.Buffer
	var seqBuf bytes.Buffer
	for _, in := range inputs {
		prevoutsBuf.Write(in.txidLE[:])
		_ = binary.Write(&prevoutsBuf, binary.LittleEndian, in.vout)
		_ = binary.Write(&seqBuf, binary.LittleEndian, in.sequence)
	}
	hashPrevouts := doubleSHA256(prevoutsBuf.Bytes())
	hashSequence := doubleSHA256(seqBuf.Bytes())

	var outsBuf bytes.Buffer
	for _, out := range outputs {
		_ = binary.Write(&outsBuf, binary.LittleEndian, out.value)
		writeVarInt(&outsBuf, uint64(len(out.scriptPubKey)))
		outsBuf.Write(out.scriptPubKey)
	}
	hashOutputs := doubleSHA256(outsBuf.Bytes())

	const version uint32 = 2
	const locktime uint32 = 0

	// Sign each P2WPKH input via BIP143
	witnesses := make([][][]byte, len(inputs))
	for i, in := range inputs {
		pkh := in.key.PublicKeyHash160()
		scriptCode := make([]byte, 0, 25)
		scriptCode = append(scriptCode, 0x76, 0xa9, 0x14) // OP_DUP OP_HASH160 PUSH20
		scriptCode = append(scriptCode, pkh...)
		scriptCode = append(scriptCode, 0x88, 0xac) // OP_EQUALVERIFY OP_CHECKSIG

		var preimage bytes.Buffer
		_ = binary.Write(&preimage, binary.LittleEndian, version)
		preimage.Write(hashPrevouts[:])
		preimage.Write(hashSequence[:])
		preimage.Write(in.txidLE[:])
		_ = binary.Write(&preimage, binary.LittleEndian, in.vout)
		writeVarInt(&preimage, uint64(len(scriptCode)))
		preimage.Write(scriptCode)
		_ = binary.Write(&preimage, binary.LittleEndian, in.amount)
		_ = binary.Write(&preimage, binary.LittleEndian, in.sequence)
		preimage.Write(hashOutputs[:])
		_ = binary.Write(&preimage, binary.LittleEndian, locktime)
		_ = binary.Write(&preimage, binary.LittleEndian, uint32(SighashAll))

		sighash := doubleSHA256(preimage.Bytes())
		derSig, err := in.key.SignHash(sighash[:])
		if err != nil {
			return "", "", 0, err
		}
		sigWithType := append(derSig, SighashAll)
		witnesses[i] = [][]byte{sigWithType, in.key.PublicKeyBytes()}
	}

	// Legacy (non-witness) serialization for txid
	var legacy bytes.Buffer
	_ = binary.Write(&legacy, binary.LittleEndian, version)
	writeVarInt(&legacy, uint64(len(inputs)))
	for _, in := range inputs {
		legacy.Write(in.txidLE[:])
		_ = binary.Write(&legacy, binary.LittleEndian, in.vout)
		writeVarInt(&legacy, 0) // empty scriptSig for native SegWit
		_ = binary.Write(&legacy, binary.LittleEndian, in.sequence)
	}
	writeVarInt(&legacy, uint64(len(outputs)))
	legacy.Write(outsBuf.Bytes())
	_ = binary.Write(&legacy, binary.LittleEndian, locktime)

	txidHash := doubleSHA256(legacy.Bytes())
	var txidBE [32]byte
	for b := 0; b < 32; b++ {
		txidBE[b] = txidHash[31-b]
	}

	// Full SegWit serialization (marker=0x00, flag=0x01)
	var full bytes.Buffer
	_ = binary.Write(&full, binary.LittleEndian, version)
	full.WriteByte(0x00)
	full.WriteByte(0x01)
	writeVarInt(&full, uint64(len(inputs)))
	for _, in := range inputs {
		full.Write(in.txidLE[:])
		_ = binary.Write(&full, binary.LittleEndian, in.vout)
		writeVarInt(&full, 0)
		_ = binary.Write(&full, binary.LittleEndian, in.sequence)
	}
	writeVarInt(&full, uint64(len(outputs)))
	full.Write(outsBuf.Bytes())
	for _, w := range witnesses {
		writeVarInt(&full, uint64(len(w)))
		for _, item := range w {
			writeVarInt(&full, uint64(len(item)))
			full.Write(item)
		}
	}
	_ = binary.Write(&full, binary.LittleEndian, locktime)

	return hex.EncodeToString(full.Bytes()), hex.EncodeToString(txidBE[:]), fee, nil
}

func segwitScriptPubKey(addr string) ([]byte, error) {
	_, ver, prog, err := bech32.DecodeSegWitAddress(addr)
	if err != nil {
		return nil, err
	}
	opVer := byte(0x00)
	if ver > 0 {
		opVer = 0x50 + ver
	}
	script := make([]byte, 0, 2+len(prog))
	script = append(script, opVer, byte(len(prog)))
	script = append(script, prog...)
	return script, nil
}

func doubleSHA256(data []byte) [32]byte {
	first := sha256.Sum256(data)
	return sha256.Sum256(first[:])
}

func writeVarInt(buf *bytes.Buffer, v uint64) {
	switch {
	case v < 0xfd:
		buf.WriteByte(byte(v))
	case v <= 0xffff:
		buf.WriteByte(0xfd)
		_ = binary.Write(buf, binary.LittleEndian, uint16(v))
	case v <= 0xffffffff:
		buf.WriteByte(0xfe)
		_ = binary.Write(buf, binary.LittleEndian, uint32(v))
	default:
		buf.WriteByte(0xff)
		_ = binary.Write(buf, binary.LittleEndian, v)
	}
}
