"""
OXCoin Phase 9 Master Verification Test
1. Runs `go test ./...` across ALL 9 OXCoin Go modules.
2. Runs `scripts/verify_dr_backup.py` against live regtest oxc-node-1.
3. Validates testnet docker-compose and prometheus monitoring files.
"""

import json
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent

GO_MODULES = [
    "wallet-core",
    "wallet-desktop",
    "indexer",
    "public-api",
    "node-agent",
    "admin-api",
    "mining-gateway",
    "mining-pool",
    "merged-mining",
]


class TestPhase9InfraAndAllGoModules(unittest.TestCase):
    def test_all_go_modules_and_dr_verification(self):
        self.assertTrue((ROOT / "infrastructure" / "docker" / "docker-compose.testnet.yml").is_file())
        self.assertTrue((ROOT / "infrastructure" / "monitoring" / "prometheus.yml").is_file())

        for mod in GO_MODULES:
            with self.subTest(module=mod):
                res = subprocess.run(["go", "test", "./..."], cwd=ROOT / mod, check=True)
                self.assertEqual(res.returncode, 0)

        out = subprocess.check_output(["python", str(ROOT / "scripts" / "verify_dr_backup.py")], text=True)
        dr = json.loads(out)
        self.assertEqual(dr["status"], "PASS")
        self.assertGreaterEqual(dr["height"], 1)


if __name__ == "__main__":
    unittest.main()

