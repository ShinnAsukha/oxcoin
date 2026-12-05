package hd

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
	"github.com/tyler-smith/go-bip39"
	"golang.org/x/crypto/ripemd160"
)

const HardenedOffset = uint32(0x80000000)

var (
	ErrInvalidEntropyBits = errors.New("hd: entropy bits must be 128 or 256")
	ErrInvalidMnemonic    = errors.New("hd: invalid BIP39 mnemonic")
	ErrInvalidSeed        = errors.New("hd: invalid BIP39 seed")
	ErrInvalidPath        = errors.New("hd: invalid BIP32 derivation path")
	ErrPublicKeyOnly      = errors.New("hd: cannot derive hardened child or sign from public-only key")
	ErrInvalidKey         = errors.New("hd: invalid secp256k1 key")
)

// GenerateMnemonic generates a cryptographically random BIP39 mnemonic wrapped in SecretString.
func GenerateMnemonic(bits int) (secrets.SecretString, error) {
	if bits != 128 && bits != 256 {
		return secrets.SecretString{}, ErrInvalidEntropyBits
	}
	entropy, err := bip39.NewEntropy(bits)
	if err != nil {
		return secrets.SecretString{}, err
	}
	defer secrets.ZeroBytes(entropy)

	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return secrets.SecretString{}, err
	}
	return secrets.NewSecretString(mnemonic), nil
}

// ValidateMnemonic checks that a BIP39 mnemonic has valid words and checksum.
func ValidateMnemonic(mnemonic secrets.SecretString) error {
	if !bip39.IsMnemonicValid(mnemonic.Expose()) {
		return ErrInvalidMnemonic
	}
	return nil
}

// MnemonicToSeed derives a 64-byte BIP39 seed wrapped in SecretBytes.
func MnemonicToSeed(mnemonic, passphrase secrets.SecretString) (*secrets.SecretBytes, error) {
	if err := ValidateMnemonic(mnemonic); err != nil {
		return nil, err
	}
	seed := bip39.NewSeed(mnemonic.Expose(), passphrase.Expose())
	sb := secrets.NewSecretBytes(seed)
	secrets.ZeroBytes(seed)
	return sb, nil
}

// ExtendedKey represents a BIP32 hierarchical deterministic key.
type ExtendedKey struct {
	key        *secrets.SecretBytes // 32-byte private key (nil if neutered)
	pubKey     []byte               // 33-byte compressed secp256k1 public key
	chainCode  []byte               // 32-byte chain code
	depth      uint8
	parentFP   [4]byte
	childIndex uint32
}

// NewMasterKey derives the BIP32 master key from a BIP39 seed.
func NewMasterKey(seed *secrets.SecretBytes) (*ExtendedKey, error) {
	if seed == nil {
		return nil, ErrInvalidSeed
	}
	rawSeed := seed.Bytes()
	defer secrets.ZeroBytes(rawSeed)
	if len(rawSeed) < 16 || len(rawSeed) > 64 {
		return nil, ErrInvalidSeed
	}

	mac := hmac.New(sha512.New, []byte("Bitcoin seed"))
	mac.Write(rawSeed)
	I := mac.Sum(nil)
	defer secrets.ZeroBytes(I)

	privBytes := I[:32]
	chainCode := make([]byte, 32)
	copy(chainCode, I[32:])

	privKey, pubKey := btcec.PrivKeyFromBytes(privBytes)
	if privKey == nil || !isValidCurveScalar(privBytes) {
		return nil, ErrInvalidKey
	}

	return &ExtendedKey{
		key:       secrets.NewSecretBytes(privBytes),
		pubKey:    pubKey.SerializeCompressed(),
		chainCode: chainCode,
		depth:     0,
	}, nil
}

// Zero wipes the private key material from memory.
func (k *ExtendedKey) Zero() {
	if k != nil && k.key != nil {
		k.key.Zero()
		k.key = nil
	}
}

// IsPrivate reports whether this key holds private key material.
func (k *ExtendedKey) IsPrivate() bool {
	return k != nil && k.key != nil
}

// PublicKeyBytes returns a copy of the 33-byte compressed secp256k1 public key.
func (k *ExtendedKey) PublicKeyBytes() []byte {
	cp := make([]byte, len(k.pubKey))
	copy(cp, k.pubKey)
	return cp
}

// PublicKeyHash160 returns the Hash160 (RIPEMD160(SHA256(pubKey))) of the compressed public key.
func (k *ExtendedKey) PublicKeyHash160() []byte {
	return Hash160(k.pubKey)
}

// Fingerprint returns the first 4 bytes of Hash160(pubKey).
func (k *ExtendedKey) Fingerprint() [4]byte {
	h := k.PublicKeyHash160()
	var fp [4]byte
	copy(fp[:], h[:4])
	return fp
}

// P2WPKHAddress encodes the key's compressed public key as a native SegWit v0 Bech32 address.
func (k *ExtendedKey) P2WPKHAddress(net network.Network) (string, error) {
	return bech32.EncodeSegWitAddress(net.Bech32HRP, 0, k.PublicKeyHash160())
}

// Neuter returns a public-only copy of the ExtendedKey.
func (k *ExtendedKey) Neuter() *ExtendedKey {
	cc := make([]byte, len(k.chainCode))
	copy(cc, k.chainCode)
	return &ExtendedKey{
		key:        nil,
		pubKey:     k.PublicKeyBytes(),
		chainCode:  cc,
		depth:      k.depth,
		parentFP:   k.parentFP,
		childIndex: k.childIndex,
	}
}

// DeriveChild derives a child ExtendedKey at index (use index >= HardenedOffset for hardened).
func (k *ExtendedKey) DeriveChild(index uint32) (*ExtendedKey, error) {
	hardened := index >= HardenedOffset
	if hardened && !k.IsPrivate() {
		return nil, ErrPublicKeyOnly
	}

	var data []byte
	if hardened {
		privBytes := k.key.Bytes()
		defer secrets.ZeroBytes(privBytes)
		data = make([]byte, 1+32+4)
		data[0] = 0x00
		copy(data[1:33], privBytes)
		binary.BigEndian.PutUint32(data[33:], index)
	} else {
		data = make([]byte, 33+4)
		copy(data[:33], k.pubKey)
		binary.BigEndian.PutUint32(data[33:], index)
	}
	defer secrets.ZeroBytes(data)

	mac := hmac.New(sha512.New, k.chainCode)
	mac.Write(data)
	I := mac.Sum(nil)
	defer secrets.ZeroBytes(I)

	il := I[:32]
	childChain := make([]byte, 32)
	copy(childChain, I[32:])

	ilNum := new(big.Int).SetBytes(il)
	curveN := btcec.S256().N
	if ilNum.Cmp(curveN) >= 0 {
		return nil, ErrInvalidKey
	}

	fp := k.Fingerprint()

	if k.IsPrivate() {
		privBytes := k.key.Bytes()
		defer secrets.ZeroBytes(privBytes)
		kPar := new(big.Int).SetBytes(privBytes)
		childNum := new(big.Int).Add(ilNum, kPar)
		childNum.Mod(childNum, curveN)
		if childNum.Sign() == 0 {
			return nil, ErrInvalidKey
		}
		childPriv := make([]byte, 32)
		childNum.FillBytes(childPriv)
		defer secrets.ZeroBytes(childPriv)

		_, childPub := btcec.PrivKeyFromBytes(childPriv)
		return &ExtendedKey{
			key:        secrets.NewSecretBytes(childPriv),
			pubKey:     childPub.SerializeCompressed(),
			chainCode:  childChain,
			depth:      k.depth + 1,
			parentFP:   fp,
			childIndex: index,
		}, nil
	}

	// Non-hardened public key derivation: point(il) + parentPub
	_, ilPub := btcec.PrivKeyFromBytes(il)
	parentPub, err := btcec.ParsePubKey(k.pubKey)
	if err != nil {
		return nil, err
	}
	var ilJ, parentJ, sumJ btcec.JacobianPoint
	ilPub.AsJacobian(&ilJ)
	parentPub.AsJacobian(&parentJ)
	btcec.AddNonConst(&ilJ, &parentJ, &sumJ)
	sumJ.ToAffine()
	childPub := btcec.NewPublicKey(&sumJ.X, &sumJ.Y)

	return &ExtendedKey{
		key:        nil,
		pubKey:     childPub.SerializeCompressed(),
		chainCode:  childChain,
		depth:      k.depth + 1,
		parentFP:   fp,
		childIndex: index,
	}, nil
}

// DerivePath derives a key along a BIP32 path such as "m/84'/1'/0'/0/0".
func (k *ExtendedKey) DerivePath(path string) (*ExtendedKey, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || trimmed == "m" {
		return k, nil
	}
	parts := strings.Split(trimmed, "/")
	if parts[0] != "m" {
		return nil, fmt.Errorf("%w: must start with m", ErrInvalidPath)
	}

	curr := k
	for i := 1; i < len(parts); i++ {
		seg := parts[i]
		if seg == "" {
			return nil, fmt.Errorf("%w: empty segment", ErrInvalidPath)
		}
		hardened := false
		if strings.HasSuffix(seg, "'") || strings.HasSuffix(seg, "h") {
			hardened = true
			seg = seg[:len(seg)-1]
		}
		idx, err := strconv.ParseUint(seg, 10, 31)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidPath, err)
		}
		childIdx := uint32(idx)
		if hardened {
			childIdx += HardenedOffset
		}
		next, err := curr.DeriveChild(childIdx)
		if err != nil {
			if curr != k {
				curr.Zero()
			}
			return nil, err
		}
		if curr != k {
			curr.Zero()
		}
		curr = next
	}
	return curr, nil
}

// DeriveBIP84AddressKey derives m/84'/coinType'/account'/change/index for native SegWit P2WPKH.
func DeriveBIP84AddressKey(master *ExtendedKey, net network.Network, account, change, index uint32) (*ExtendedKey, error) {
	path := fmt.Sprintf("m/84'/%d'/%d'/%d/%d", net.CoinType, account, change, index)
	return master.DerivePath(path)
}

// WatchOnlyDescriptor returns a BIP380 wpkh(...) descriptor string for an account's external chain.
func WatchOnlyDescriptor(master *ExtendedKey, net network.Network, account uint32) (string, error) {
	acctPath := fmt.Sprintf("m/84'/%d'/%d'", net.CoinType, account)
	acctKey, err := master.DerivePath(acctPath)
	if err != nil {
		return "", err
	}
	defer acctKey.Zero()

	fp := master.Fingerprint()
	pubHex := hex.EncodeToString(acctKey.pubKey)
	return fmt.Sprintf("wpkh([%s/84'/%d'/%d']%s/0/*)", hex.EncodeToString(fp[:]), net.CoinType, account, pubHex), nil
}

// SignHash signs a 32-byte digest using RFC6979 deterministic ECDSA (low-S) and returns DER bytes.
func (k *ExtendedKey) SignHash(digest32 []byte) ([]byte, error) {
	if !k.IsPrivate() {
		return nil, ErrPublicKeyOnly
	}
	if len(digest32) != 32 {
		return nil, fmt.Errorf("hd: digest must be 32 bytes, got %d", len(digest32))
	}
	privBytes := k.key.Bytes()
	defer secrets.ZeroBytes(privBytes)

	privKey, _ := btcec.PrivKeyFromBytes(privBytes)
	sig := ecdsa.Sign(privKey, digest32)
	return sig.Serialize(), nil
}

// Hash160 computes RIPEMD160(SHA256(data)).
func Hash160(data []byte) []byte {
	sha := sha256.Sum256(data)
	r := ripemd160.New()
	_, _ = r.Write(sha[:])
	return r.Sum(nil)
}

func isValidCurveScalar(b []byte) bool {
	if len(b) != 32 {
		return false
	}
	v := new(big.Int).SetBytes(b)
	return v.Sign() > 0 && v.Cmp(btcec.S256().N) < 0
}

