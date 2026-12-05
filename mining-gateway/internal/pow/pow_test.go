package pow

import (
	"encoding/hex"
	"testing"
)

func TestCompactToTargetAndStratumPrevHash(t *testing.T) {
	// Regtest nBits 0x207fffff -> target 0x7fffff << (8*(0x20-3))
	target := CompactToTarget(0x207fffff)
	if target.Sign() <= 0 {
		t.Fatalf("expected positive target for 0x207fffff")
	}
	if Diff1Target.Cmp(target) >= 0 {
		t.Fatalf("expected diff1 target to be much smaller than regtest target")
	}

	display := "6daab515ed7648f6c7c0d7532c152f4292dd6a35a489c179d78c65c2b270bec5"
	stratumHex, err := StratumPrevHash(display)
	if err != nil {
		t.Fatalf("StratumPrevHash error: %v", err)
	}
	internal, err := InternalPrevHashFromStratum(stratumHex)
	if err != nil {
		t.Fatalf("InternalPrevHashFromStratum error: %v", err)
	}
	if DisplayHexFromInternal(internal) != display {
		t.Fatalf("roundtrip mismatch: got %s want %s", DisplayHexFromInternal(internal), display)
	}
}

func TestBIP34HeightEncoding(t *testing.T) {
	cases := []struct {
		height int64
		want   string
	}{
		{0, "0100"},
		{1, "0101"},
		{127, "017f"},
		{128, "028000"},
		{205, "02cd00"},
	}
	for _, tc := range cases {
		got := hex.EncodeToString(EncodeBIP34Height(tc.height))
		if got != tc.want {
			t.Errorf("height %d: got %s want %s", tc.height, got, tc.want)
		}
	}
}

func TestAddressToScriptPubKey(t *testing.T) {
	// Valid roxc1 P2WPKH address (witness v0, 20-byte program)
	spk, err := AddressToScriptPubKey("roxc1qymez23kuz8h74shasssgh3rl8mrnekfnymcl6a")
	if err != nil {
		t.Fatalf("expected valid roxc1 address, got error: %v", err)
	}
	if len(spk) != 22 || spk[0] != 0x00 || spk[1] != 0x14 {
		t.Fatalf("unexpected P2WPKH scriptPubKey: %x", spk)
	}
	// Rejects Bitcoin mainnet bc1 address
	if _, err := AddressToScriptPubKey("bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"); err == nil {
		t.Fatalf("expected bc1 mainnet address to be rejected")
	}
	// Known valid regtest address from oxcoind or constructed valid bech32
	// Let's test invalid checksum rejection
	if _, err := AddressToScriptPubKey("roxc1qw508d6qejxtdg4y5r3zarvary0c5xw7k000000"); err == nil {
		t.Fatalf("expected bad checksum to be rejected")
	}
}
