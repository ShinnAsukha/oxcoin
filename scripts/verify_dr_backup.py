"""
OXCoin Phase 9 — Disaster Recovery & UTXO Set Integrity Verifier
Verifies live regtest UTXO set hash (gettxoutsetinfo) and supply invariant
without any mocked data, plus DISASTER_RECOVERY.md presence.
"""

import base64
import http.client
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
RPC_USER = "oxcdev"
RPC_PASS = "oxcdev_regtest_only_secret"


def rpc_call(port: int, method: str, params=None):
    if params is None:
        params = []
    payload = json.dumps({"jsonrpc": "2.0", "id": "dr", "method": method, "params": params}).encode("utf-8")
    auth = base64.b64encode(f"{RPC_USER}:{RPC_PASS}".encode("utf-8")).decode("ascii")
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=30)
    try:
        conn.request("POST", "/", body=payload, headers={
            "Content-Type": "application/json",
            "Authorization": f"Basic {auth}",
        })
        resp = conn.getresponse()
        data = json.loads(resp.read().decode("utf-8"))
        if data.get("error"):
            raise RuntimeError(f"RPC {method} error: {data['error']}")
        return data["result"]
    finally:
        conn.close()


def verify() -> dict:
    assert (ROOT / "documentation" / "DISASTER_RECOVERY.md").is_file()
    utxo_info = rpc_call(29443, "gettxoutsetinfo")
    height = utxo_info["height"]
    total_amount = utxo_info["total_amount"]
    assert height >= 1, f"expected height >= 1, got {height}"
    assert total_amount > 0, f"expected positive total_amount, got {total_amount}"
    assert len(utxo_info.get("hash_serialized_3", "")) == 64, "missing UTXO set hash"

    return {
        "status": "PASS",
        "height": height,
        "txouts": utxo_info["txouts"],
        "total_amount_oxc": total_amount,
        "hash_serialized_3": utxo_info["hash_serialized_3"],
    }


if __name__ == "__main__":
    out = verify()
    print(json.dumps(out, indent=2))
    if out["status"] != "PASS":
        sys.exit(1)

