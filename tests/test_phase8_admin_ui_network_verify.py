"""
OXCoin Phase 8 Verification Test
Runs scripts/verify_network_identity.py, admin-api Go tests, and verifies admin-dashboard/index.html.
"""

import json
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent


class TestPhase8AdminUIAndNetworkVerify(unittest.TestCase):
    def test_network_identity_and_admin_dashboard(self):
        self.assertTrue((ROOT / "admin-dashboard" / "index.html").is_file())

        out = subprocess.check_output(["python", str(ROOT / "scripts" / "verify_network_identity.py")], text=True)
        res = json.loads(out)
        self.assertEqual(res["status"], "PASS")
        self.assertEqual(res["verified_hrps"], ["oxc", "toxc", "roxc"])

        go_res = subprocess.run(["go", "test", "./..."], cwd=ROOT / "admin-api", check=True)
        self.assertEqual(go_res.returncode, 0)


if __name__ == "__main__":
    unittest.main()

