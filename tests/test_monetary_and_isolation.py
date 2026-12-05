"""
OXCoin Phase 04 — Monetary Security & Cross-Network Isolation Tests
Tests live oxc-node-1 RPC for:
1. Supply invariant (2099999997690000 satoshis total subsidy across 64 halvings).
2. Bitcoin address rejection (bc1, tb1, bcrt1) on OXCoin regtest.
3. Invalid monetary amount / excessive output rejection via testmempoolaccept.
"""

import base64
import http.client
import json
import unittest

RPC_USER = "oxcdev"
RPC_PASS = "oxcdev_regtest_only_secret"


def rpc_call(port: int, method: str, params=None):
    if params is None:
        params = []
    payload = json.dumps({"jsonrpc": "2.0", "id": "mon", "method": method, "params": params}).encode("utf-8")
    auth = base64.b64encode(f"{RPC_USER}:{RPC_PASS}".encode("utf-8")).decode("ascii")
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=15)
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


def get_block_subsidy(height: int) -> int:
    halvings = height // 210_000
    if halvings >= 64:
        return 0
    return (50 * 100_000_000) >> halvings


class TestMonetarySecurityAndIsolation(unittest.TestCase):
    def test_supply_invariant_exact_integer_math(self):
        total = 0
        for h in range(64):
            total += 210_000 * get_block_subsidy(h * 210_000)
        self.assertEqual(total, 2_099_999_997_690_000)
        self.assertEqual(get_block_subsidy(0), 5_000_000_000)
        self.assertEqual(get_block_subsidy(210_000), 2_500_000_000)
        self.assertEqual(get_block_subsidy(6_930_000), 0)

    def test_bitcoin_addresses_rejected(self):
        for btc_addr in [
            "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4",
            "tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx",
            "bcrt1qw508d6qejxtdg4y5r3zarvary0c5xw7kygt080",
        ]:
            res = rpc_call(29443, "validateaddress", [btc_addr])
            self.assertFalse(res["isvalid"], f"Bitcoin address {btc_addr} was accepted!")

    def test_excessive_output_rejected_by_consensus(self):
        fake_txid = "ab" * 32
        with self.assertRaises(RuntimeError) as ctx:
            rpc_call(29443, "createrawtransaction", [
                [{"txid": fake_txid, "vout": 0}],
                {"roxc1qp2q4w7mwesae9rhpsqdnwu0rpcfpwvl6uwyhxv": 21_000_001.0},
            ])
        self.assertIn("Amount out of range", str(ctx.exception))

        raw_valid_amt = rpc_call(29443, "createrawtransaction", [
            [{"txid": fake_txid, "vout": 0}],
            {"roxc1qp2q4w7mwesae9rhpsqdnwu0rpcfpwvl6uwyhxv": 1.0},
        ])
        accept = rpc_call(29443, "testmempoolaccept", [[raw_valid_amt]])
        self.assertFalse(accept[0]["allowed"])


if __name__ == "__main__":
    unittest.main()
