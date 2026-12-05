package tx_test

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

func TestBuildAndSignP2WPKH(t *testing.T) {
	mnemonic, err := hd.GenerateMnemonic(128)
	if err != nil {
		t.Fatalf("GenerateMnemonic: %v", err)
	}
	seed, err := hd.MnemonicToSeed(mnemonic, secrets.NewSecretString(""))
	if err != nil {
		t.Fatalf("MnemonicToSeed: %v", err)
	}
	defer seed.Zero()

	master, err := hd.NewMasterKey(seed)
	if err != nil {
		t.Fatalf("NewMasterKey: %v", err)
	}
	defer master.Zero()

	k0, err := hd.DeriveBIP84AddressKey(master, network.Regtest, 0, 0, 0)
	if err != nil {
		t.Fatalf("derive k0: %v", err)
	}
	defer k0.Zero()

	k1, err := hd.DeriveBIP84AddressKey(master, network.Regtest, 0, 0, 1)
	if err != nil {
		t.Fatalf("derive k1: %v", err)
	}
	defer k1.Zero()

	toAddr, err := k1.P2WPKHAddress(network.Regtest)
	if err != nil {
		t.Fatalf("toAddr: %v", err)
	}
	changeAddr, err := k0.P2WPKHAddress(network.Regtest)
	if err != nil {
		t.Fatalf("changeAddr: %v", err)
	}

	utxos := []tx.UTXO{
		{
			TxID:   strings.Repeat("ab", 32),
			Vout:   0,
			Amount: 50 * tx.Coin,
			Key:    k0,
		},
	}

	rawHex, txid, fee, err := tx.BuildAndSignP2WPKH(network.Regtest, utxos, toAddr, 10*tx.Coin, changeAddr, 1)
	if err != nil {
		t.Fatalf("BuildAndSignP2WPKH: %v", err)
	}
	if fee <= 0 {
		t.Fatalf("expected positive fee, got %d", fee)
	}
	if len(txid) != 64 {
		t.Fatalf("expected 64-char txid, got %d", len(txid))
	}
	rawBytes, err := hex.DecodeString(rawHex)
	if err != nil || len(rawBytes) < 100 {
		t.Fatalf("invalid raw tx hex: %v", err)
	}
	// Version 2 LE (02000000) + SegWit marker/flag (0001)
	if !strings.HasPrefix(rawHex, "020000000001") {
		t.Fatalf("expected SegWit v2 prefix, got %s", rawHex[:16])
	}
}

func TestSelectCoinsInsufficientAndDust(t *testing.T) {
	utxos := []tx.UTXO{{TxID: strings.Repeat("01", 32), Vout: 0, Amount: 1000}}
	_, _, _, err := tx.SelectCoins(utxos, 5000, 1)
	if !errors.Is(err, tx.ErrInsufficientFunds) {
		t.Fatalf("expected ErrInsufficientFunds, got %v", err)
	}
	_, _, _, err = tx.SelectCoins(utxos, 100, 1)
	if !errors.Is(err, tx.ErrDustOutput) {
		t.Fatalf("expected ErrDustOutput, got %v", err)
	}
}

