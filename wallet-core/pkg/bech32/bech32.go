package bech32

import (
	"errors"
	"fmt"
	"strings"
)

const (
	charset     = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
	bech32Const = 1
	bech32mConst = 0x2bc830a3
)

// Encoding identifies Bech32 (BIP173) vs Bech32m (BIP350).
type Encoding int

const (
	EncodingBech32 Encoding = iota + 1
	EncodingBech32m
)

var (
	ErrInvalidChecksum  = errors.New("bech32: invalid checksum")
	ErrInvalidFormat    = errors.New("bech32: invalid format")
	ErrInvalidWitness   = errors.New("bech32: invalid witness program")
	ErrInvalidEncoding  = errors.New("bech32: invalid encoding for witness version")
)

func polymod(values []byte) uint32 {
	gen := [5]uint32{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := uint32(1)
	for _, v := range values {
		top := chk >> 25
		chk = (chk&0x1ffffff)<<5 ^ uint32(v)
		for i := 0; i < 5; i++ {
			if (top>>uint(i))&1 == 1 {
				chk ^= gen[i]
			}
		}
	}
	return chk
}

func hrpExpand(hrp string) []byte {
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

func verifyChecksum(hrp string, data []byte) (Encoding, bool) {
	pm := polymod(append(hrpExpand(hrp), data...))
	switch pm {
	case bech32Const:
		return EncodingBech32, true
	case bech32mConst:
		return EncodingBech32m, true
	default:
		return 0, false
	}
}

func createChecksum(hrp string, data []byte, enc Encoding) []byte {
	values := append(hrpExpand(hrp), data...)
	values = append(values, 0, 0, 0, 0, 0, 0)
	c := uint32(bech32Const)
	if enc == EncodingBech32m {
		c = bech32mConst
	}
	pm := polymod(values) ^ c
	ret := make([]byte, 6)
	for p := 0; p < 6; p++ {
		ret[p] = byte((pm >> uint(5*(5-p))) & 31)
	}
	return ret
}

// Encode encodes an HRP and 5-bit data payload into a Bech32/Bech32m string.
func Encode(hrp string, data []byte, enc Encoding) (string, error) {
	if len(hrp) == 0 {
		return "", ErrInvalidFormat
	}
	hrp = strings.ToLower(hrp)
	combined := make([]byte, 0, len(data)+6)
	combined = append(combined, data...)
	combined = append(combined, createChecksum(hrp, data, enc)...)
	var b strings.Builder
	b.Grow(len(hrp) + 1 + len(combined))
	b.WriteString(hrp)
	b.WriteByte('1')
	for _, p := range combined {
		if int(p) >= len(charset) {
			return "", ErrInvalidFormat
		}
		b.WriteByte(charset[p])
	}
	return b.String(), nil
}

// Decode decodes a Bech32 or Bech32m string into HRP, 5-bit data payload, and encoding.
func Decode(s string) (string, []byte, Encoding, error) {
	if len(s) < 8 || len(s) > 90 {
		return "", nil, 0, ErrInvalidFormat
	}
	if strings.ToLower(s) != s && strings.ToUpper(s) != s {
		return "", nil, 0, ErrInvalidFormat
	}
	s = strings.ToLower(s)
	pos := strings.LastIndexByte(s, '1')
	if pos < 1 || pos+7 > len(s) {
		return "", nil, 0, ErrInvalidFormat
	}
	hrp := s[:pos]
	for i := 0; i < len(hrp); i++ {
		if hrp[i] < 33 || hrp[i] > 126 {
			return "", nil, 0, ErrInvalidFormat
		}
	}
	dataPart := s[pos+1:]
	data := make([]byte, len(dataPart))
	for i := 0; i < len(dataPart); i++ {
		idx := strings.IndexByte(charset, dataPart[i])
		if idx == -1 {
			return "", nil, 0, ErrInvalidFormat
		}
		data[i] = byte(idx)
	}
	enc, ok := verifyChecksum(hrp, data)
	if !ok {
		return "", nil, 0, ErrInvalidChecksum
	}
	return hrp, data[:len(data)-6], enc, nil
}

// ConvertBits converts a byte slice from fromBits to toBits.
func ConvertBits(data []byte, fromBits, toBits uint, pad bool) ([]byte, error) {
	acc := 0
	bits := uint(0)
	maxv := (1 << toBits) - 1
	maxAcc := (1 << (fromBits + toBits - 1)) - 1
	var ret []byte
	for _, value := range data {
		if int(value)>>fromBits != 0 {
			return nil, fmt.Errorf("%w: value out of range", ErrInvalidFormat)
		}
		acc = ((acc << fromBits) | int(value)) & maxAcc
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
		return nil, fmt.Errorf("%w: invalid padding", ErrInvalidFormat)
	}
	return ret, nil
}

// EncodeSegWitAddress encodes a SegWit witness version and program into a Bech32/Bech32m address.
func EncodeSegWitAddress(hrp string, witnessVersion byte, witnessProgram []byte) (string, error) {
	if witnessVersion > 16 {
		return "", ErrInvalidWitness
	}
	if len(witnessProgram) < 2 || len(witnessProgram) > 40 {
		return "", ErrInvalidWitness
	}
	if witnessVersion == 0 && len(witnessProgram) != 20 && len(witnessProgram) != 32 {
		return "", ErrInvalidWitness
	}
	conv, err := ConvertBits(witnessProgram, 8, 5, true)
	if err != nil {
		return "", err
	}
	data := make([]byte, 0, 1+len(conv))
	data = append(data, witnessVersion)
	data = append(data, conv...)
	enc := EncodingBech32
	if witnessVersion > 0 {
		enc = EncodingBech32m
	}
	return Encode(hrp, data, enc)
}

// DecodeSegWitAddress decodes a SegWit Bech32/Bech32m address into HRP, witness version, and program.
func DecodeSegWitAddress(addr string) (string, byte, []byte, error) {
	hrp, data, enc, err := Decode(addr)
	if err != nil {
		return "", 0, nil, err
	}
	if len(data) < 1 {
		return "", 0, nil, ErrInvalidWitness
	}
	version := data[0]
	if version > 16 {
		return "", 0, nil, ErrInvalidWitness
	}
	if version == 0 && enc != EncodingBech32 {
		return "", 0, nil, ErrInvalidEncoding
	}
	if version > 0 && enc != EncodingBech32m {
		return "", 0, nil, ErrInvalidEncoding
	}
	program, err := ConvertBits(data[1:], 5, 8, false)
	if err != nil {
		return "", 0, nil, ErrInvalidWitness
	}
	if len(program) < 2 || len(program) > 40 {
		return "", 0, nil, ErrInvalidWitness
	}
	if version == 0 && len(program) != 20 && len(program) != 32 {
		return "", 0, nil, ErrInvalidWitness
	}
	return hrp, version, program, nil
}
