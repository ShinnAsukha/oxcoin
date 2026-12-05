"""
OXCoin Phase 2 Regtest Integration Test
Tests the full end-to-end mining pipeline:
  SHA-256d CPU Miner -> Stratum V1 Gateway -> oxcoind (getblocktemplate + submitblock) -> Mining Pool PPLNS Ledger
"""

import base64
import http.client
import json
import os
import pathlib
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
RPC_USER = "oxcdev"
RPC_PASS = "oxcdev_regtest_only_secret"


def rpc_call(port: int, method: str, params=None, wallet: str | None = None):
    if params is None:
        params = []
    path = f"/wallet/{wallet}" if wallet else "/"
    payload = json.dumps({"jsonrpc": "2.0", "id": "p2", "method": method, "params": params}).encode("utf-8")
    auth = base64.b64encode(f"{RPC_USER}:{RPC_PASS}".encode("utf-8")).decode("ascii")
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=30)
    try:
        conn.request("POST", path, body=payload, headers={
            "Content-Type": "application/json",
            "Authorization": f"Basic {auth}",
        })
        resp = conn.getresponse()
        raw = resp.read().decode("utf-8")
        data = json.loads(raw)
        if data.get("error"):
            raise RuntimeError(f"RPC {method} error: {data['error']}")
        return data["result"]
    finally:
        conn.close()


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def http_json(url: str, method: str = "GET", body: dict | None = None):
    data = json.dumps(body).encode("utf-8") if body is not None else None
    headers = {"Content-Type": "application/json"} if data is not None else {}
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=10) as resp:
        return json.loads(resp.read().decode("utf-8"))


class TestPhase2MiningIntegration(unittest.TestCase):
    def test_end_to_end_stratum_mining_on_regtest(self):
        # Ensure wallet exists on oxc-node-1 and get a real roxc1 payout address
        w1 = "utc_wallet_1"
        loaded = rpc_call(29443, "listwallets")
        if w1 not in loaded:
            try:
                rpc_call(29443, "loadwallet", [w1])
            except Exception:
                rpc_call(29443, "createwallet", [w1])
        payout_addr = rpc_call(29443, "getnewaddress", ["phase2_pool", "bech32"], wallet=w1)
        self.assertTrue(payout_addr.startswith("roxc1"), f"Unexpected address: {payout_addr}")

        height_before = rpc_call(29443, "getblockcount")

        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = pathlib.Path(tmpdir)
            pool_exe = tmp / "pool.exe"
            gw_exe = tmp / "gateway.exe"
            miner_exe = tmp / "miner.exe"

            subprocess.run(["go", "build", "-o", str(pool_exe), "./cmd/pool"], cwd=str(ROOT / "mining-pool"), check=True)
            subprocess.run(["go", "build", "-o", str(gw_exe), "./cmd/gateway"], cwd=str(ROOT / "mining-gateway"), check=True)
            subprocess.run(["go", "build", "-o", str(miner_exe), "./cmd/miner"], cwd=str(ROOT / "mining-gateway"), check=True)

            pool_port = free_port()
            gw_port = free_port()
            state_file = tmp / "pool-ledger.json"

            pool_proc = subprocess.Popen(
                [str(pool_exe), "-listen", f"127.0.0.1:{pool_port}", "-state", str(state_file), "-pplns-window", "100", "-fee-bps", "100"],
                cwd=str(ROOT / "mining-pool"),
                stdout=subprocess.PIPE,
                stderr=subprocess.STDOUT,
                text=True,
            )
            gw_proc = None
            try:
                # Wait for pool /health
                pool_url = f"http://127.0.0.1:{pool_port}"
                for _ in range(30):
                    try:
                        h = http_json(f"{pool_url}/health")
                        if h.get("status") == "ok":
                            break
                    except Exception:
                        time.sleep(0.2)
                else:
                    self.fail("mining-pool did not become healthy")

                # Register public payout address for worker
                worker = "regtest_pool.miner1"
                http_json(f"{pool_url}/api/v1/workers/{worker}", method="PUT", body={"payout_address": payout_addr})

                # Start Stratum V1 gateway
                gw_proc = subprocess.Popen(
                    [
                        str(gw_exe),
                        "-listen", f"127.0.0.1:{gw_port}",
                        "-rpc-url", "http://127.0.0.1:29443",
                        "-rpc-user", RPC_USER,
                        "-rpc-pass", RPC_PASS,
                        "-payout-address", payout_addr,
                        "-diff-num", "1",
                        "-diff-den", "1000000",
                        "-pool-url", pool_url,
                    ],
                    cwd=str(ROOT / "mining-gateway"),
                    stdout=subprocess.PIPE,
                    stderr=subprocess.STDOUT,
                    text=True,
                )

                # Wait for Stratum port to open
                for _ in range(30):
                    try:
                        with socket.create_connection(("127.0.0.1", gw_port), timeout=1):
                            break
                    except OSError:
                        time.sleep(0.2)
                else:
                    self.fail("mining-gateway Stratum port did not open")

                # Run SHA-256d CPU miner to find and submit 1 valid share (= 1 regtest block)
                miner_res = subprocess.run(
                    [
                        str(miner_exe),
                        "-server", f"127.0.0.1:{gw_port}",
                        "-worker", worker,
                        "-max-shares", "1",
                        "-timeout-sec", "30",
                    ],
                    cwd=str(ROOT / "mining-gateway"),
                    capture_output=True,
                    text=True,
                )
                if miner_res.returncode != 0:
                    gw_out = ""
                    if gw_proc.poll() is not None and gw_proc.stdout:
                        gw_out = gw_proc.stdout.read()
                    self.fail(f"miner exited {miner_res.returncode}: stdout={miner_res.stdout!r} stderr={miner_res.stderr!r} gw={gw_out!r}")
                self.assertIn("accepted=1", miner_res.stdout + miner_res.stderr)

                # Verify block landed on oxcoind
                height_after = rpc_call(29443, "getblockcount")
                self.assertGreaterEqual(height_after, height_before + 1, "Block height did not increment on oxcoind")

                new_hash = rpc_call(29443, "getblockhash", [height_before + 1])
                blk = rpc_call(29443, "getblock", [new_hash, 2])
                coinbase_tx = blk["tx"][0]
                vout0_addr = coinbase_tx["vout"][0]["scriptPubKey"].get("address")
                self.assertEqual(vout0_addr, payout_addr, "Coinbase did not pay configured roxc1 address")

                # Verify 3-node sync
                for peer_port in (29543, 29643):
                    deadline = time.time() + 15
                    while time.time() < deadline:
                        if rpc_call(peer_port, "getblockcount") >= height_before + 1:
                            break
                        time.sleep(0.2)
                    self.assertEqual(rpc_call(peer_port, "getblockhash", [height_before + 1]), new_hash)

                # Verify mining-pool recorded the share, Pending block, and balanced ledger
                time.sleep(0.3)
                wbal = http_json(f"{pool_url}/api/v1/workers/{worker}")
                self.assertGreater(wbal["pending_sats"], 0)
                self.assertEqual(wbal["available_sats"], 0)
                self.assertEqual(wbal["payout_address"], payout_addr)

                health = http_json(f"{pool_url}/health")
                self.assertEqual(health["status"], "ok")
                self.assertGreaterEqual(health["shares"], 1)

                ledger_data = http_json(f"{pool_url}/api/v1/ledger")
                self.assertGreater(ledger_data["pool_fee_pending_sats"], 0)
                self.assertGreaterEqual(len(ledger_data["entries"]), 1)
            finally:
                if gw_proc is not None:
                    gw_proc.terminate()
                    gw_proc.wait(timeout=5)
                    if gw_proc.stdout:
                        gw_proc.stdout.close()
                pool_proc.terminate()
                pool_proc.wait(timeout=5)
                if pool_proc.stdout:
                    pool_proc.stdout.close()


if __name__ == "__main__":
    unittest.main()
