package network_test

import (
	"errors"
	"testing"

	"github.com/oxcoin/wallet-core/pkg/bech32"
	"github.com/oxcoin/wallet-core/pkg/network"
)

func TestValidateAddressIsolation(t *testing.T) {
	prog := make([]byte, 20)
	for i := range prog {
		prog[i] = byte(i + 1)
	}

	oxcAddr, err := bech32.EncodeSegWitAddress(network.Mainnet.Bech32HRP, 0, prog)
	if err != nil {
		t.Fatalf("encode mainnet: %v", err)
	}
	toxcAddr, err := bech32.EncodeSegWitAddress(network.Testnet.Bech32HRP, 0, prog)
	if err != nil {
		t.Fatalf("encode testnet: %v", err)
	}
	roxcAddr, err := bech32.EncodeSegWitAddress(network.Regtest.Bech32HRP, 0, prog)
	if err != nil {
		t.Fatalf("encode regtest: %v", err)
	}
	btcMainAddr, err := bech32.EncodeSegWitAddress("bc", 0, prog)
	if err != nil {
		t.Fatalf("encode btc: %v", err)
	}

	if err := network.ValidateAddress(oxcAddr, network.Mainnet); err != nil {
		t.Fatalf("expected valid mainnet address: %v", err)
	}
	if err := network.ValidateAddress(toxcAddr, network.Testnet); err != nil {
		t.Fatalf("expected valid testnet address: %v", err)
	}
	if err := network.ValidateAddress(roxcAddr, network.Regtest); err != nil {
		t.Fatalf("expected valid regtest address: %v", err)
	}

	// Cross-network rejection
	if err := network.ValidateAddress(roxcAddr, network.Mainnet); !errors.Is(err, network.ErrWrongNetworkAddress) {
		t.Fatalf("expected ErrWrongNetworkAddress, got: %v", err)
	}

	// Bitcoin address rejection
	if err := network.ValidateAddress(btcMainAddr, network.Mainnet); !errors.Is(err, network.ErrBitcoinAddressRejected) {
		t.Fatalf("expected ErrBitcoinAddressRejected, got: %v", err)
	}
	if err := network.ValidateAddress("bcrt1qw508d6qejxtdg4y5r3zarvary0c5xw7kygt080", network.Regtest); !errors.Is(err, network.ErrBitcoinAddressRejected) {
		t.Fatalf("expected ErrBitcoinAddressRejected for bcrt1, got: %v", err)
	}
}

