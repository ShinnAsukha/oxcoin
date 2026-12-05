"""
OXCoin Mainnet / Testnet / Regtest Genesis PoW Verifier
Mathematically verifies the 80-byte block header Double SHA-256 hash and compact target
for all three OXCoin networks and emits releases/genesis-parameters.json.
"""

import hashlib
import json
import pathlib
import struct
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

SPECS = [
    {
        "network": "mainnet",
        "hrp": "oxc",
        "magic": "OXCM",
        "p2p_port": 19333,
        "rpc_port": 19332,
        "time": 1796428800,
        "nonce": 293845,
        "bits": 0x1E0377AE,
        "merkle_root": "c2d74ace553d235eb17dd35035b2bf92dbb6c4b965bd456ede8b60e74b239b13",
        "expected_hash": "00000204e7100e35a3e8c80471c808e1fe1c9b40588459b95d6ba2ea938167bc",
    },
    {
        "network": "testnet",
        "hrp": "toxc",
        "magic": "OXCT",
        "p2p_port": 29333,
        "rpc_port": 29332,
        "time": 1796428801,
        "nonce": 10532879,
        "bits": 0x1E0377AE,
        "merkle_root": "ad1f4c1d76d65048f64b40ea631062d623ce1ebbf4cab7c6280ea2cc4608fd68",
        "expected_hash": "0000005fea83a0ada46db01351e2178ce523cdc5a1b0ed6773ec051a76a5e408",
    },
    {
        "network": "regtest",
        "hrp": "roxc",
        "magic": "OXCR",
        "p2p_port": 29444,
        "rpc_port": 29443,
        "time": 1796428802,
        "nonce": 0,
        "bits": 0x207FFFFF,
        "merkle_root": "ff57462a89ea19cd6912d99256680266c781b3369272f06927d86098620f28fb",
        "expected_hash": "5fc2814319449273a4f39c8101f72704b879d8ae87551369e9ad6ff3115ec070",
    },
]


def compact_to_target(bits: int) -> int:
    exp = bits >> 24
    mant = bits & 0x007FFFFF
    if exp <= 3:
        return mant >> (8 * (3 - exp))
    return mant << (8 * (exp - 3))


def verify_all() -> dict:
    verified = []
    for s in SPECS:
        merkle_le = bytes.fromhex(s["merkle_root"])[::-1]
        header = struct.pack(
            "<I32s32sIII",
            1,
            b"\x00" * 32,
            merkle_le,
            s["time"],
            s["bits"],
            s["nonce"],
        )
        h1 = hashlib.sha256(header).digest()
        h2 = hashlib.sha256(h1).digest()
        block_hash = h2[::-1].hex()
        assert block_hash == s["expected_hash"], f"{s['network']} hash mismatch: {block_hash} != {s['expected_hash']}"

        target = compact_to_target(s["bits"])
        hash_int = int(block_hash, 16)
        assert hash_int <= target, f"{s['network']} PoW target failed"

        verified.append({
            **s,
            "bits_hex": f"0x{s['bits']:08x}",
            "pow_valid": True,
        })

    out_path = ROOT / "releases" / "genesis-parameters.json"
    out_path.write_text(json.dumps({"networks": verified}, indent=2), encoding="utf-8")
    return {"status": "PASS", "verified_networks": [v["network"] for v in verified], "output": str(out_path)}


if __name__ == "__main__":
    res = verify_all()
    print(json.dumps(res, indent=2))
    if res["status"] != "PASS":
        sys.exit(1)

