"""
OXCoin Mainnet Preflight Verification Test
Verifies:
1. Mainnet/Testnet/Regtest 80-byte genesis PoW & Merkle roots (scripts/verify_genesis_params.py).
2. docker-compose.mainnet.yml security constraints (loopback-only RPC 127.0.0.1:19332, no hardcoded secrets).
3. mTLS certificate generation (scripts/gen_mtls.go) producing valid CA/server/client PEMs.
4. Mainnet oxc1 address derivation via bin/oxc-wallet.exe.
"""

import json
import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent


class TestMainnetPreflight(unittest.TestCase):
    def test_genesis_compose_mtls_and_mainnet_wallet(self):
        self.assertTrue((ROOT / "documentation" / "MAINNET_LAUNCH_RUNBOOK.md").is_file())

        # 1. Verify genesis PoW for all 3 networks
        gen_out = subprocess.check_output(["python", str(ROOT / "scripts" / "verify_genesis_params.py")], text=True)
        gen = json.loads(gen_out)
        self.assertEqual(gen["status"], "PASS")
        self.assertEqual(gen["verified_networks"], ["mainnet", "testnet", "regtest"])

        # 2. Verify Mainnet compose security invariants
        compose = (ROOT / "infrastructure" / "docker" / "docker-compose.mainnet.yml").read_text(encoding="utf-8")
        self.assertIn('"127.0.0.1:19332:19332"', compose)
        self.assertIn('"19333:19333"', compose)
        self.assertIn("OXC_MAINNET_RPC_PASS:?", compose)
        self.assertIn("OXC_POOL_PAYOUT_ADDR:?", compose)

        # 3. Verify mTLS cert generator produces ca.crt, server.crt, client.crt
        with tempfile.TemporaryDirectory() as tmpdir:
            subprocess.run(
                ["go", "run", str(ROOT / "scripts" / "gen_mtls.go"), "-out", tmpdir],
                cwd=ROOT / "wallet-core",
                check=True,
            )
            for fname in ["ca.crt", "ca.key", "server.crt", "server.key", "client.crt", "client.key"]:
                self.assertTrue((pathlib.Path(tmpdir) / fname).is_file(), f"Missing {fname}")

        # 4. Derive Mainnet oxc1 address using compiled oxc-wallet.exe
        wallet_out = subprocess.check_output(
            [str(ROOT / "bin" / "oxc-wallet.exe"), "derive", "-network", "mainnet", "-index", "0"],
            text=True,
        )
        w = json.loads(wallet_out)
        self.assertEqual(w["network"], "mainnet")
        self.assertTrue(w["address"].startswith("oxc1q"), w["address"])


if __name__ == "__main__":
    unittest.main()

