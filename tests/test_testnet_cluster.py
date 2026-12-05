"""
OXCoin 2-Node Testnet (toxc) Cluster Verification
Verifies live oxc-testnet-node-1 (29332) and oxc-testnet-node-2 (29342):
1. Both nodes online on Testnet with exact Testnet genesis hash.
2. P2P peer connection established between node-1 and node-2.
3. toxc1 address accepted; roxc1 (regtest) and bc1 (Bitcoin) rejected.
"""

import base64
import http.client
import json
import pathlib
import subprocess
import time
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
RPC_USER = "oxctestnet"
RPC_PASS = "change_me_before_testnet_start"
EXPECTED_TESTNET_GENESIS = "0000005fea83a0ada46db01351e2178ce523cdc5a1b0ed6773ec051a76a5e408"


def rpc_call(port: int, method: str, params=None):
    if params is None:
        params = []
    payload = json.dumps({"jsonrpc": "2.0", "id": "tn", "method": method, "params": params}).encode("utf-8")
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


class TestTestnetCluster(unittest.TestCase):
    def test_two_node_testnet_genesis_peers_and_isolation(self):
        # Wait for both nodes
        deadline = time.time() + 20
        info1 = info2 = None
        while time.time() < deadline:
            try:
                info1 = rpc_call(29332, "getblockchaininfo")
                info2 = rpc_call(29342, "getblockchaininfo")
                break
            except Exception:
                time.sleep(0.5)
        self.assertIsNotNone(info1)
        self.assertIsNotNone(info2)

        gen1 = rpc_call(29332, "getblockhash", [0])
        gen2 = rpc_call(29342, "getblockhash", [0])
        self.assertEqual(gen1, EXPECTED_TESTNET_GENESIS)
        self.assertEqual(gen2, EXPECTED_TESTNET_GENESIS)

        # Wait briefly for peer mesh
        peers1 = []
        deadline = time.time() + 15
        while time.time() < deadline:
            peers1 = rpc_call(29332, "getpeerinfo")
            if len(peers1) >= 1:
                break
            time.sleep(0.5)
        self.assertGreaterEqual(len(peers1), 1, "Expected node-1 and node-2 to peer")

        # Derive toxc1 address and verify isolation
        w = json.loads(subprocess.check_output(
            [str(ROOT / "bin" / "oxc-wallet.exe"), "derive", "-network", "testnet", "-index", "0"],
            text=True,
        ))
        toxc_addr = w["address"]
        self.assertTrue(toxc_addr.startswith("toxc1q"), toxc_addr)
        self.assertTrue(rpc_call(29332, "validateaddress", [toxc_addr])["isvalid"])
        self.assertFalse(rpc_call(29332, "validateaddress", ["roxc1qp2q4w7mwesae9rhpsqdnwu0rpcfpwvl6uwyhxv"])["isvalid"])
        self.assertFalse(rpc_call(29332, "validateaddress", ["bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"])["isvalid"])


if __name__ == "__main__":
    unittest.main()

