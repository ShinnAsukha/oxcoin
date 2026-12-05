"""
OXCoin Phase 7 Verification Test
Runs scripts/security_audit.py and wallet-desktop Go unit tests.
"""

import json
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent


class TestPhase7WalletDesktopAndSecurity(unittest.TestCase):
    def test_security_audit_and_wallet_desktop(self):
        out = subprocess.check_output(["python", str(ROOT / "scripts" / "security_audit.py")], text=True)
        audit = json.loads(out)
        self.assertEqual(audit["status"], "PASS")
        self.assertGreaterEqual(len(audit["checks"]), 5)

        res = subprocess.run(["go", "test", "./..."], cwd=ROOT / "wallet-desktop", check=True)
        self.assertEqual(res.returncode, 0)


if __name__ == "__main__":
    unittest.main()

