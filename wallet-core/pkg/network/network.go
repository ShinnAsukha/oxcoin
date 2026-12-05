package network

import (
	"errors"
	"fmt"
	"strings"

	"github.com/oxcoin/wallet-core/pkg/bech32"
)

// Network defines OXCoin network parameters.
type Network struct {
	Name           string
	Bech32HRP      string
	CoinType       uint32
	HDPrivateKeyID [4]byte
	HDPublicKeyID  [4]byte
}

var (
	// Mainnet is the OXCoin mainnet configuration (oxc1...).
	Mainnet = Network{
		Name:           "mainnet",
		Bech32HRP:      "oxc",
		CoinType:       0,
		HDPrivateKeyID: [4]byte{0x04, 0x88, 0xAD, 0xE4}, // xprv
		HDPublicKeyID:  [4]byte{0x04, 0x88, 0xB2, 0x1E}, // xpub
	}
	// Testnet is the OXCoin testnet configuration (toxc1...).
	Testnet = Network{
		Name:           "testnet",
		Bech32HRP:      "toxc",
		CoinType:       1,
		HDPrivateKeyID: [4]byte{0x04, 0x35, 0x83, 0x94}, // tprv
		HDPublicKeyID:  [4]byte{0x04, 0x35, 0x87, 0xCF}, // tpub
	}
	// Regtest is the OXCoin regtest configuration (roxc1...).
	Regtest = Network{
		Name:           "regtest",
		Bech32HRP:      "roxc",
		CoinType:       1,
		HDPrivateKeyID: [4]byte{0x04, 0x35, 0x83, 0x94}, // tprv
		HDPublicKeyID:  [4]byte{0x04, 0x35, 0x87, 0xCF}, // tpub
	}
)

var (
	ErrUnknownNetwork        = errors.New("network: unknown OXCoin network")
	ErrBitcoinAddressRejected = errors.New("network: bitcoin address rejected on OXCoin")
	ErrWrongNetworkAddress   = errors.New("network: address belongs to a different OXCoin network")
	ErrInvalidAddress        = errors.New("network: invalid OXCoin address")
)

// ByName returns the Network matching mainnet, testnet, or regtest.
func ByName(name string) (Network, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "mainnet", "main":
		return Mainnet, nil
	case "testnet", "test":
		return Testnet, nil
	case "regtest":
		return Regtest, nil
	default:
		return Network{}, fmt.Errorf("%w: %q", ErrUnknownNetwork, name)
	}
}

// ValidateAddress strictly validates that addr is a valid Bech32/Bech32m SegWit
// address for the expected OXCoin network, and explicitly rejects Bitcoin
// (bc1/tb1/bcrt1) and cross-network addresses.
func ValidateAddress(addr string, expected Network) error {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return fmt.Errorf("%w: empty address", ErrInvalidAddress)
	}
	lower := strings.ToLower(trimmed)
	for _, btcPrefix := range []string{"bc1", "tb1", "bcrt1"} {
		if strings.HasPrefix(lower, btcPrefix) {
			return fmt.Errorf("%w: prefix %q is not valid on OXCoin", ErrBitcoinAddressRejected, btcPrefix)
		}
	}

	hrp, _, _, err := bech32.DecodeSegWitAddress(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidAddress, err)
	}
	switch hrp {
	case "bc", "tb", "bcrt":
		return fmt.Errorf("%w: hrp %q", ErrBitcoinAddressRejected, hrp)
	case expected.Bech32HRP:
		return nil
	case Mainnet.Bech32HRP, Testnet.Bech32HRP, Regtest.Bech32HRP:
		return fmt.Errorf("%w: got hrp %q, expected %q (%s)", ErrWrongNetworkAddress, hrp, expected.Bech32HRP, expected.Name)
	default:
		return fmt.Errorf("%w: unsupported hrp %q", ErrInvalidAddress, hrp)
	}
}
