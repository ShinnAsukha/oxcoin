package keystore_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/oxcoin/wallet-core/pkg/hd"
	"github.com/oxcoin/wallet-core/pkg/keystore"
	"github.com/oxcoin/wallet-core/pkg/secrets"
)

func TestEncryptDecryptMnemonicRoundtrip(t *testing.T) {
	mnemonic, err := hd.GenerateMnemonic(128)
	if err != nil {
		t.Fatalf("GenerateMnemonic: %v", err)
	}
	pw := secrets.NewSecretString("strong-passphrase-123")

	enc, err := keystore.EncryptMnemonic(mnemonic, pw)
	if err != nil {
		t.Fatalf("EncryptMnemonic: %v", err)
	}
	if strings.Contains(string(enc), mnemonic.Expose()) {
		t.Fatalf("plaintext mnemonic leaked in encrypted backup!")
	}

	dec, err := keystore.DecryptMnemonic(enc, pw)
	if err != nil {
		t.Fatalf("DecryptMnemonic: %v", err)
	}
	if dec.Expose() != mnemonic.Expose() {
		t.Fatalf("decrypted mnemonic mismatch")
	}

	// Wrong password must fail with ErrDecryptFailed
	if _, err := keystore.DecryptMnemonic(enc, secrets.NewSecretString("wrong-pass")); !errors.Is(err, keystore.ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed, got %v", err)
	}
}

