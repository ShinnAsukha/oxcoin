package withdrawal_test

import (
	"strings"
	"testing"

	"github.com/oxcoin/exchange-kit/pkg/withdrawal"
	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

func TestIdempotentWithdrawalPSBT(t *testing.T) {
	m, _ := hd.GenerateMnemonic(128)
	seed, _ := hd.MnemonicToSeed(m, secrets.NewSecretString(""))
	defer seed.Zero()
	master, _ := hd.NewMasterKey(seed)
	defer master.Zero()
	k0, _ := hd.DeriveBIP84AddressKey(master, network.Testnet, 0, 0, 0)
	defer k0.Zero()
	k1, _ := hd.DeriveBIP84AddressKey(master, network.Testnet, 0, 0, 1)
	defer k1.Zero()

	addr0, _ := k0.P2WPKHAddress(network.Testnet)
	addr1, _ := k1.P2WPKHAddress(network.Testnet)

	planner := withdrawal.NewPlanner(network.Testnet)
	utxos := []tx.UTXO{{TxID: strings.Repeat("ef", 32), Vout: 0, Amount: 10 * tx.Coin, Key: k0}}

	p1, err := planner.PrepareUnsignedPSBT("wd-req-001", utxos, addr1, 2*tx.Coin, addr0, 2)
	if err != nil {
		t.Fatalf("PrepareUnsignedPSBT: %v", err)
	}
	// Duplicate request ID must return identical idempotent plan
	p2, err := planner.PrepareUnsignedPSBT("wd-req-001", utxos, addr1, 2*tx.Coin, addr0, 2)
	if err != nil || p2.PSBTBase64 != p1.PSBTBase64 {
		t.Fatalf("idempotency mismatch: %v", err)
	}
}

