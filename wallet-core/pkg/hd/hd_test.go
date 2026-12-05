package hd_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/network"
	"github.com/oxcoin/wallet-core/pkg/secrets"
)

func TestBIP84DerivationAndRedaction(t *testing.T) {
	mnemonic, err := hd.GenerateMnemonic(128)
	if err != nil {
		t.Fatalf("GenerateMnemonic: %v", err)
	}
	if err := hd.ValidateMnemonic(mnemonic); err != nil {
		t.Fatalf("ValidateMnemonic: %v", err)
	}

	// Ensure SecretString never leaks in fmt or JSON
	if fmt.Sprintf("%s", mnemonic) != "[REDACTED]" {
		t.Fatalf("SecretString leaked via fmt")
	}
	rawJSON, err := json.Marshal(mnemonic)
	if err != nil || string(rawJSON) != `"[REDACTED]"` {
		t.Fatalf("SecretString leaked via JSON: %s (%v)", string(rawJSON), err)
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

	addrKey, err := hd.DeriveBIP84AddressKey(master, network.Regtest, 0, 0, 0)
	if err != nil {
		t.Fatalf("DeriveBIP84AddressKey: %v", err)
	}
	defer addrKey.Zero()

	addr, err := addrKey.P2WPKHAddress(network.Regtest)
	if err != nil {
		t.Fatalf("P2WPKHAddress: %v", err)
	}
	if !strings.HasPrefix(addr, "roxc1q") {
		t.Fatalf("expected roxc1q address, got %s", addr)
	}
	if err := network.ValidateAddress(addr, network.Regtest); err != nil {
		t.Fatalf("ValidateAddress failed for derived addr %s: %v", addr, err)
	}

	desc, err := hd.WatchOnlyDescriptor(master, network.Regtest, 0)
	if err != nil {
		t.Fatalf("WatchOnlyDescriptor: %v", err)
	}
	if !strings.HasPrefix(desc, "wpkh([") || !strings.HasSuffix(desc, "/0/*)") {
		t.Fatalf("unexpected descriptor format: %s", desc)
	}
}

func TestNeuteredKeyCannotSign(t *testing.T) {
	mnemonic, _ := hd.GenerateMnemonic(128)
	seed, _ := hd.MnemonicToSeed(mnemonic, secrets.NewSecretString(""))
	defer seed.Zero()
	master, _ := hd.NewMasterKey(seed)
	defer master.Zero()

	pubOnly := master.Neuter()
	if pubOnly.IsPrivate() {
		t.Fatalf("neutered key should not be private")
	}
	if _, err := pubOnly.SignHash(make([]byte, 32)); err == nil {
		t.Fatalf("expected error signing with neutered key")
	}
}

