"""
OXCoin Phase 8 — Network Identity & Bitcoin Isolation Verifier
Verifies that OXCoin's chainparams patch and wallet-core network definitions
are strictly isolated from Bitcoin mainnet/testnet/regtest.
"""

import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent


def verify() -> dict:
    raw_patch = (ROOT / "releases" / "0001-oxcoin-v32.1-network-identity.patch").read_bytes()
    if raw_patch.startswith((b"\xff\xfe", b"\xfe\xff")):
        patch_text = raw_patch.decode("utf-16")
    else:
        patch_text = raw_patch.decode("utf-8")
    net_go = (ROOT / "wallet-core" / "pkg" / "network" / "network.go").read_text(encoding="utf-8")

    required_patch_tokens = [
        "0x4f", "0x58", "0x43",  # OXCM / OXCT / OXCR magic bytes
        "19333", "29333", "29444",  # OXCoin P2P ports
        '"oxc"', '"toxc"', '"roxc"',  # Bech32 HRPs
        "vSeeds.clear()",
        "vFixedSeeds.clear()",
        "defaultAssumeValid",
        "nMinimumChainWork",
    ]
    for tok in required_patch_tokens:
        assert tok in patch_text, f"Missing expected patch token: {tok}"

    for hrp in ['Bech32HRP:      "oxc"', 'Bech32HRP:      "toxc"', 'Bech32HRP:      "roxc"']:
        assert hrp in net_go, f"Missing wallet-core HRP: {hrp}"

    for btc in ['"bc1"', '"tb1"', '"bcrt1"']:
        assert btc in net_go, f"Missing Bitcoin rejection prefix {btc} in wallet-core"

    return {
        "status": "PASS",
        "verified_hrps": ["oxc", "toxc", "roxc"],
        "verified_p2p_ports": [19333, 29333, 29444],
        "bitcoin_isolation": "PASS",
    }


if __name__ == "__main__":
    out = verify()
    print(json.dumps(out, indent=2))
    if out["status"] != "PASS":
        sys.exit(1)
