"""
OXCoin Phase 6 Verification Test
Verifies DAA simulation (Bitcoin-2016 vs ASERT), merged-mining AuxPoW Go tests,
and public-website / customer-dashboard / DAA_ANALYSIS artifacts.
"""

import json
import pathlib
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent


class TestPhase6DAAAuxPoWWeb(unittest.TestCase):
    def test_daa_simulation_and_auxpow(self):
        self.assertTrue((ROOT / "public-website" / "index.html").is_file())
        self.assertTrue((ROOT / "customer-dashboard" / "index.html").is_file())
        self.assertTrue((ROOT / "documentation" / "DAA_ANALYSIS.md").is_file())

        out = subprocess.check_output(["python", str(ROOT / "scripts" / "daa_sim.py")], text=True)
        data = json.loads(out)
        self.assertEqual(len(data["results"]), 2)
        btc, asert = data["results"]
        self.assertLess(asert["final_difficulty"], btc["final_difficulty"])
        self.assertLess(asert["total_days"], btc["total_days"])

        res = subprocess.run(["go", "test", "./..."], cwd=ROOT / "merged-mining", check=True)
        self.assertEqual(res.returncode, 0)


if __name__ == "__main__":
    unittest.main()

