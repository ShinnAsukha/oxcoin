package psbt_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/psbt"
	"github.com/oxcoin/wallet-core/pkg/secrets"
	"github.com/oxcoin/wallet-core/pkg/tx"
)

func TestPSBTCreateSignEncodeFinalize(t *testing.T) {
	m, _ := hd.GenerateMnemonic(128)
	seed, _ := hd.MnemonicToSeed(m, secrets.NewSecretString(""))
	defer seed.Zero()
	master, _ := hd.NewMasterKey(seed)
	defer master.Zero()

	k0, _ := hd.DeriveBIP84AddressKey(master, network.Regtest, 0, 0, 0)
	defer k0.Zero()
	k1, _ := hd.DeriveBIP84AddressKey(master, network.Regtest, 0, 0, 1)
	defer k1.Zero()

	addr0, _ := k0.P2WPKHAddress(network.Regtest)
	addr1, _ := k1.P2WPKHAddress(network.Regtest)

	pkt, fee, err := psbt.CreateP2WPKH(
		network.Regtest,
		[]tx.UTXO{{TxID: strings.Repeat("cd", 32), Vout: 0, Amount: 20 * tx.Coin, Key: k0}},
		addr1,
		5*tx.Coin,
		addr0,
		2,
	)
	if err != nil || fee <= 0 {
		t.Fatalf("CreateP2WPKH failed: %v (fee=%d)", err, fee)
	}

	// Finalizing before signing must fail
	if _, err := pkt.FinalizeAndExtractRawHex(); !errors.Is(err, psbt.ErrIncompleteSig) {
		t.Fatalf("expected ErrIncompleteSig, got %v", err)
	}

	if err := pkt.SignInput(0, k0); err != nil {
		t.Fatalf("SignInput: %v", err)
	}

	b64, err := pkt.EncodeBase64()
	if err != nil {
		t.Fatalf("EncodeBase64: %v", err)
	}
	rawPSBT, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || string(rawPSBT[:5]) != "psbt\xff" {
		t.Fatalf("invalid PSBT magic header")
	}

	rawHex, err := pkt.FinalizeAndExtractRawHex()
	if err != nil || !strings.HasPrefix(rawHex, "020000000001") {
		t.Fatalf("FinalizeAndExtractRawHex failed: %v", err)
	}
}

