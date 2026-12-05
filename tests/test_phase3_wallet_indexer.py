"""
OXCoin Phase 3 Regtest Integration Test
Tests the full non-custodial wallet + reorg-aware indexer + rate-limited public-api pipeline:
  wallet-core (BIP84 roxc1) -> oxcoind (fund + mine) -> wallet-core (BIP143 sign) -> public-api (broadcast) -> indexer (sync & balance)
"""

import base64
import http.client
import json
import pathlib
import socket
import subprocess
import tempfile
import time
import unittest
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
RPC_USER = "oxcdev"
RPC_PASS = "oxcdev_regtest_only_secret"
EXPECTED_GENESIS = "5fc2814319449273a4f39c8101f72704b879d8ae87551369e9ad6ff3115ec070"


def rpc_call(port: int, method: str, params=None, wallet: str | None = None):
    if params is None:
        params = []
    path = f"/wallet/{wallet}" if wallet else "/"
    payload = json.dumps({"jsonrpc": "2.0", "id": "p3", "method": method, "params": params}).encode("utf-8")
    auth = base64.b64encode(f"{RPC_USER}:{RPC_PASS}".encode("utf-8")).decode("ascii")
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=90)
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
        return resp.status, json.loads(resp.read().decode("utf-8"))


class TestPhase3WalletIndexerPublicAPI(unittest.TestCase):
    def test_end_to_end_wallet_sign_broadcast_and_indexer(self):
        # Ensure oxc-node-1 has spendable regtest coins
        wallets = rpc_call(29443, "listwallets")
        if "p3_faucet" not in wallets:
            try:
                rpc_call(29443, "createwallet", ["p3_faucet"])
            except RuntimeError:
                rpc_call(29443, "loadwallet", ["p3_faucet"])
        faucet_addr = rpc_call(29443, "getnewaddress", ["", "bech32"], wallet="p3_faucet")
        bal = rpc_call(29443, "getbalance", [], wallet="p3_faucet")
        if bal < 20.0:
            for _ in range(11):
                rpc_call(29443, "generatetoaddress", [10, faucet_addr])

        with tempfile.TemporaryDirectory() as tmpdir:
            wallet_bin = pathlib.Path(tmpdir) / "oxc-wallet.exe"
            api_bin = pathlib.Path(tmpdir) / "public-api.exe"

            subprocess.run(
                ["go", "build", "-o", str(wallet_bin), "./cmd/oxc-wallet"],
                cwd=ROOT / "wallet-core",
                check=True,
            )
            subprocess.run(
                ["go", "build", "-o", str(api_bin), "./cmd/public-api"],
                cwd=ROOT / "public-api",
                check=True,
            )

            # 1. Derive two BIP84 roxc1 addresses from wallet-core
            d0 = json.loads(subprocess.check_output(
                [str(wallet_bin), "derive", "-network", "regtest", "-index", "0"],
                text=True,
            ))
            mnemonic = d0["mnemonic"]
            addr0 = d0["address"]
            self.assertTrue(addr0.startswith("roxc1q"), addr0)

            d1 = json.loads(subprocess.check_output(
                [str(wallet_bin), "derive", "-network", "regtest", "-mnemonic", mnemonic, "-index", "1"],
                text=True,
            ))
            addr1 = d1["address"]
            self.assertTrue(addr1.startswith("roxc1q"), addr1)

            # 2. Fund addr0 with 10 OXC from regtest faucet and mine 1 block
            fund_txid = rpc_call(29443, "sendtoaddress", [addr0, 10.0], wallet="p3_faucet")
            rpc_call(29443, "generatetoaddress", [1, faucet_addr])
            raw_fund = rpc_call(29443, "getrawtransaction", [fund_txid, True])
            vout_idx = next(
                v["n"] for v in raw_fund["vout"]
                if v.get("scriptPubKey", {}).get("address") == addr0
            )

            # 3. Start public-api (with embedded reorg-aware indexer)
            api_port = free_port()
            api_proc = subprocess.Popen(
                [
                    str(api_bin),
                    "-network", "regtest",
                    "-rpc-url", "http://127.0.0.1:29443",
                    "-listen", f"127.0.0.1:{api_port}",
                    "-rps", "50",
                    "-burst", "100",
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            try:
                base_url = f"http://127.0.0.1:{api_port}"
                deadline = time.time() + 15
                while time.time() < deadline:
                    try:
                        status, health = http_json(f"{base_url}/api/v1/health")
                        if status == 200 and health.get("status") == "ok":
                            break
                    except Exception:
                        time.sleep(0.3)
                else:
                    raise RuntimeError("public-api did not start in time")

                # Verify genesis block
                _, gen = http_json(f"{base_url}/api/v1/blocks/0")
                self.assertEqual(gen["hash"], EXPECTED_GENESIS)

                # Verify Bitcoin bc1 address is rejected with HTTP 400
                with self.assertRaises(urllib.error.HTTPError) as ctx:
                    http_json(f"{base_url}/api/v1/address/bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4")
                self.assertEqual(ctx.exception.code, 400)

                # Verify addr0 balance is 10 OXC (1_000_000_000 sat)
                _, bal0 = http_json(f"{base_url}/api/v1/address/{addr0}")
                self.assertEqual(bal0["balance_sat"], 1_000_000_000)

                # 4. Sign a 4 OXC spend from addr0 -> addr1 using wallet-core
                signed = json.loads(subprocess.check_output(
                    [
                        str(wallet_bin), "sign",
                        "-network", "regtest",
                        "-mnemonic", mnemonic,
                        "-index", "0",
                        "-txid", fund_txid,
                        "-vout", str(vout_idx),
                        "-utxo-sat", "1000000000",
                        "-to", addr1,
                        "-amount-sat", "400000000",
                        "-change", addr0,
                        "-fee-rate", "2",
                    ],
                    text=True,
                ))

                # 5. Broadcast via public-api and mine 1 block
                _, bcast = http_json(
                    f"{base_url}/api/v1/tx/broadcast",
                    method="POST",
                    body={"raw_hex": signed["raw_hex"]},
                )
                self.assertEqual(bcast["txid"], signed["txid"])
                rpc_call(29443, "generatetoaddress", [1, faucet_addr])

                # Wait for indexer poll (3s) to pick up the new block
                deadline = time.time() + 10
                bal1_sat = 0
                while time.time() < deadline:
                    _, bal1 = http_json(f"{base_url}/api/v1/address/{addr1}")
                    bal1_sat = bal1["balance_sat"]
                    if bal1_sat == 400_000_000:
                        break
                    time.sleep(0.5)
                self.assertEqual(bal1_sat, 400_000_000)
            finally:
                api_proc.terminate()
                api_proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()
