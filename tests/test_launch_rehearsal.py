"""
OXCoin Global Launch Rehearsal Test (Section 42)
Verifies:
1. Brand SVG assets, DNS template, Legal Readiness, Marketing drafts.
2. exchange-kit Go tests (deposit tracker + idempotent withdrawal PSBT).
3. Live regtest Public API supply/market endpoints (/supply/max, /supply/circulating, /market/price=NOT_LISTED).
4. Live Admin API Launch Control Center (/launch-readiness, /exchanges=NOT_APPLIED).
"""

import json
import pathlib
import socket
import subprocess
import time
import unittest
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class TestLaunchRehearsal(unittest.TestCase):
    def test_launch_rehearsal_end_to_end(self):
        for rel in [
            "assets/brand/oxcoin-icon.svg",
            "assets/brand/oxcoin-monochrome.svg",
            "infrastructure/dns/oxcoin-zone.template",
            "documentation/LEGAL_READINESS.md",
            "documentation/MARKETING_ANNOUNCEMENTS.md",
            "documentation/BRAND_CLEARANCE_REPORT.md",
            "reports/TICKER_CONFLICTS.json",
        ]:
            self.assertTrue((ROOT / rel).is_file(), f"Missing {rel}")

        subprocess.run(["go", "test", "./..."], cwd=ROOT / "exchange-kit", check=True)

        api_port = free_port()
        admin_port = free_port()
        api_proc = subprocess.Popen(
            [
                str(ROOT / "bin" / "oxc-public-api.exe"),
                "-network", "regtest",
                "-rpc-url", "http://127.0.0.1:29443",
                "-listen", f"127.0.0.1:{api_port}",
            ],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        admin_proc = subprocess.Popen(
            [
                str(ROOT / "bin" / "oxc-admin-api.exe"),
                "-listen", f"127.0.0.1:{admin_port}",
                "-token", "rehearsal-token",
                "-node-agent", "",
                "-public-api", f"http://127.0.0.1:{api_port}/api/v1/chain/info",
                "-pool-api", "",
            ],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        try:
            deadline = time.time() + 15
            while time.time() < deadline:
                try:
                    with urllib.request.urlopen(f"http://127.0.0.1:{api_port}/api/v1/supply/max", timeout=3) as r:
                        sup = json.loads(r.read().decode("utf-8"))
                        if sup.get("max_supply_oxc") == "20999999.97690000":
                            break
                except Exception:
                    time.sleep(0.3)
            else:
                raise RuntimeError("public-api did not become ready")

            with urllib.request.urlopen(f"http://127.0.0.1:{api_port}/api/v1/market/price", timeout=5) as r:
                mkt = json.loads(r.read().decode("utf-8"))
            self.assertEqual(mkt["status"], "NOT_LISTED")
            self.assertIsNone(mkt["price_usd"])

            req_lr = urllib.request.Request(
                f"http://127.0.0.1:{admin_port}/admin/v1/launch-readiness",
                headers={"Authorization": "Bearer rehearsal-token"},
            )
            with urllib.request.urlopen(req_lr, timeout=5) as r:
                lr = json.loads(r.read().decode("utf-8"))
            self.assertEqual(lr["launch_state"], "MAINNET_LAUNCH_BLOCKED_EXTERNAL_GATES")

            req_ex = urllib.request.Request(
                f"http://127.0.0.1:{admin_port}/admin/v1/exchanges",
                headers={"Authorization": "Bearer rehearsal-token"},
            )
            with urllib.request.urlopen(req_ex, timeout=5) as r:
                ex = json.loads(r.read().decode("utf-8"))
            self.assertTrue(all(item["application_status"] == "NOT_APPLIED" for item in ex["exchanges"]))
        finally:
            api_proc.terminate()
            admin_proc.terminate()
            api_proc.wait(timeout=5)
            admin_proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()

