package psbt

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

var (
	psbtMagic = []byte{0x70, 0x73, 0x62, 0x74, 0xff}
	ErrInvalidPSBT   = errors.New("psbt: invalid BIP174 format")
	ErrIncompleteSig = errors.New("psbt: missing partial signature for input")
)

// Input holds BIP174 witness UTXO and partial signature state for one input.
type Input struct {
	TxID         string
	Vout         uint32
	AmountSat    int64
	ScriptPubKey []byte
	Sequence     uint32
	PubKey       []byte // 33-byte compressed pubkey
	Signature    []byte // DER + sighash byte
}

// Output holds one transaction output.
type Output struct {
	AmountSat    int64
	ScriptPubKey []byte
}

// Packet represents a minimal BIP174 PSBT v0 packet for P2WPKH transactions.
type Packet struct {
	Version  uint32
	Locktime uint32
	Inputs   []Input
	Outputs  []Output
}

// CreateP2WPKH creates an unsigned BIP174 PSBT packet for OXCoin P2WPKH inputs/outputs.
func CreateP2WPKH(net network.Network, utxos []tx.UTXO, toAddr string, amountSat int64, changeAddr string, feeRate int64) (*Packet, int64, error) {
	if amountSat <= 0 {
		return nil, 0, tx.ErrInvalidAmount
	}
	if err := network.ValidateAddress(toAddr, net); err != nil {
		return nil, 0, err
	}
	selected, fee, change, err := tx.SelectCoins(utxos, amountSat, feeRate)
	if err != nil {
		return nil, 0, err
	}

	toSPK, err := segwitSPK(toAddr)
	if err != nil {
		return nil, 0, err
	}
	outs := []Output{{AmountSat: amountSat, ScriptPubKey: toSPK}}
	if change > 0 {
		if err := network.ValidateAddress(changeAddr, net); err != nil {
			return nil, 0, err
		}
		chSPK, err := segwitSPK(changeAddr)
		if err != nil {
			return nil, 0, err
		}
		outs = append(outs, Output{AmountSat: change, ScriptPubKey: chSPK})
	}

	ins := make([]Input, len(selected))
	for i, u := range selected {
		if u.Key == nil {
			return nil, 0, fmt.Errorf("%w: input %d missing key for scriptPubKey", tx.ErrInvalidUTXO, i)
		}
		spk := make([]byte, 0, 22)
		spk = append(spk, 0x00, 0x14)
		spk = append(spk, u.Key.PublicKeyHash160()...)
		seq := u.Sequence
		if seq == 0 {
			seq = 0xfffffffd
		}
		ins[i] = Input{
			TxID:         u.TxID,
			Vout:         u.Vout,
			AmountSat:    u.Amount,
			ScriptPubKey: spk,
			Sequence:     seq,
		}
	}

	return &Packet{
		Version:  2,
		Locktime: 0,
		Inputs:   ins,
		Outputs:  outs,
	}, fee, nil
}

// SignInput signs input idx using BIP143 sighash and records the partial signature in the PSBT.
func (p *Packet) SignInput(idx int, key *hd.ExtendedKey) error {
	if idx < 0 || idx >= len(p.Inputs) {
		return fmt.Errorf("psbt: input index %d out of range", idx)
	}
	if key == nil || !key.IsPrivate() {
		return hd.ErrPublicKeyOnly
	}

	var prevouts, seqs bytes.Buffer
	for _, in := range p.Inputs {
		le, err := txidToLE(in.TxID)
		if err != nil {
			return err
		}
		prevouts.Write(le[:])
		_ = binary.Write(&prevouts, binary.LittleEndian, in.Vout)
		_ = binary.Write(&seqs, binary.LittleEndian, in.Sequence)
	}
	hashPrevouts := dsha256(prevouts.Bytes())
	hashSequence := dsha256(seqs.Bytes())

	var outs bytes.Buffer
	for _, out := range p.Outputs {
		_ = binary.Write(&outs, binary.LittleEndian, out.AmountSat)
		writeVarInt(&outs, uint64(len(out.ScriptPubKey)))
		outs.Write(out.ScriptPubKey)
	}
	hashOutputs := dsha256(outs.Bytes())

	in := &p.Inputs[idx]
	le, err := txidToLE(in.TxID)
	if err != nil {
		return err
	}
	pkh := key.PublicKeyHash160()
	scriptCode := make([]byte, 0, 25)
	scriptCode = append(scriptCode, 0x76, 0xa9, 0x14)
	scriptCode = append(scriptCode, pkh...)
	scriptCode = append(scriptCode, 0x88, 0xac)

	var pre bytes.Buffer
	_ = binary.Write(&pre, binary.LittleEndian, p.Version)
	pre.Write(hashPrevouts[:])
	pre.Write(hashSequence[:])
	pre.Write(le[:])
	_ = binary.Write(&pre, binary.LittleEndian, in.Vout)
	writeVarInt(&pre, uint64(len(scriptCode)))
	pre.Write(scriptCode)
	_ = binary.Write(&pre, binary.LittleEndian, in.AmountSat)
	_ = binary.Write(&pre, binary.LittleEndian, in.Sequence)
	pre.Write(hashOutputs[:])
	_ = binary.Write(&pre, binary.LittleEndian, p.Locktime)
	_ = binary.Write(&pre, binary.LittleEndian, uint32(tx.SighashAll))

	sighash := dsha256(pre.Bytes())
	derSig, err := key.SignHash(sighash[:])
	if err != nil {
		return err
	}
	in.PubKey = key.PublicKeyBytes()
	in.Signature = append(derSig, tx.SighashAll)
	return nil
}

// EncodeBase64 serializes the PSBT into standard BIP174 base64 format.
func (p *Packet) EncodeBase64() (string, error) {
	var buf bytes.Buffer
	buf.Write(psbtMagic)

	// Global map: key 0x00 = unsigned legacy tx
	unsignedTx, err := p.serializeUnsignedTx()
	if err != nil {
		return "", err
	}
	writeKV(&buf, []byte{0x00}, unsignedTx)
	buf.WriteByte(0x00) // global separator

	// Per-input maps
	for _, in := range p.Inputs {
		// 0x01 = WITNESS_UTXO
		var wutxo bytes.Buffer
		_ = binary.Write(&wutxo, binary.LittleEndian, in.AmountSat)
		writeVarInt(&wutxo, uint64(len(in.ScriptPubKey)))
		wutxo.Write(in.ScriptPubKey)
		writeKV(&buf, []byte{0x01}, wutxo.Bytes())

		// 0x02<pubkey> = PARTIAL_SIG
		if len(in.PubKey) > 0 && len(in.Signature) > 0 {
			k := append([]byte{0x02}, in.PubKey...)
			writeKV(&buf, k, in.Signature)
		}
		buf.WriteByte(0x00) // input separator
	}

	// Per-output maps (empty separators)
	for range p.Outputs {
		buf.WriteByte(0x00)
	}

	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// FinalizeAndExtractRawHex finalizes all signed P2WPKH inputs and returns the broadcastable SegWit hex.
func (p *Packet) FinalizeAndExtractRawHex() (string, error) {
	for i, in := range p.Inputs {
		if len(in.Signature) == 0 || len(in.PubKey) == 0 {
			return "", fmt.Errorf("%w: %d", ErrIncompleteSig, i)
		}
	}

	var full bytes.Buffer
	_ = binary.Write(&full, binary.LittleEndian, p.Version)
	full.WriteByte(0x00)
	full.WriteByte(0x01)
	writeVarInt(&full, uint64(len(p.Inputs)))
	for _, in := range p.Inputs {
		le, err := txidToLE(in.TxID)
		if err != nil {
			return "", err
		}
		full.Write(le[:])
		_ = binary.Write(&full, binary.LittleEndian, in.Vout)
		writeVarInt(&full, 0)
		_ = binary.Write(&full, binary.LittleEndian, in.Sequence)
	}
	writeVarInt(&full, uint64(len(p.Outputs)))
	for _, out := range p.Outputs {
		_ = binary.Write(&full, binary.LittleEndian, out.AmountSat)
		writeVarInt(&full, uint64(len(out.ScriptPubKey)))
		full.Write(out.ScriptPubKey)
	}
	for _, in := range p.Inputs {
		writeVarInt(&full, 2)
		writeVarInt(&full, uint64(len(in.Signature)))
		full.Write(in.Signature)
		writeVarInt(&full, uint64(len(in.PubKey)))
		full.Write(in.PubKey)
	}
	_ = binary.Write(&full, binary.LittleEndian, p.Locktime)
	return hex.EncodeToString(full.Bytes()), nil
}

func (p *Packet) serializeUnsignedTx() ([]byte, error) {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, p.Version)
	writeVarInt(&b, uint64(len(p.Inputs)))
	for _, in := range p.Inputs {
		le, err := txidToLE(in.TxID)
		if err != nil {
			return nil, err
		}
		b.Write(le[:])
		_ = binary.Write(&b, binary.LittleEndian, in.Vout)
		writeVarInt(&b, 0)
		_ = binary.Write(&b, binary.LittleEndian, in.Sequence)
	}
	writeVarInt(&b, uint64(len(p.Outputs)))
	for _, out := range p.Outputs {
		_ = binary.Write(&b, binary.LittleEndian, out.AmountSat)
		writeVarInt(&b, uint64(len(out.ScriptPubKey)))
		b.Write(out.ScriptPubKey)
	}
	_ = binary.Write(&b, binary.LittleEndian, p.Locktime)
	return b.Bytes(), nil
}

func writeKV(buf *bytes.Buffer, key, val []byte) {
	writeVarInt(buf, uint64(len(key)))
	buf.Write(key)
	writeVarInt(buf, uint64(len(val)))
	buf.Write(val)
}

func segwitSPK(addr string) ([]byte, error) {
	_, ver, prog, err := bech32.DecodeSegWitAddress(addr)
	if err != nil {
		return nil, err
	}
	opVer := byte(0x00)
	if ver > 0 {
		opVer = 0x50 + ver
	}
	spk := make([]byte, 0, 2+len(prog))
	spk = append(spk, opVer, byte(len(prog)))
	spk = append(spk, prog...)
	return spk, nil
}

func txidToLE(txid string) ([32]byte, error) {
	raw, err := hex.DecodeString(txid)
	if err != nil || len(raw) != 32 {
		return [32]byte{}, fmt.Errorf("%w: invalid txid", tx.ErrInvalidUTXO)
	}
	var le [32]byte
	for i := 0; i < 32; i++ {
		le[i] = raw[31-i]
	}
	return le, nil
}

func dsha256(b []byte) [32]byte {
	f := sha256.Sum256(b)
	return sha256.Sum256(f[:])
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

