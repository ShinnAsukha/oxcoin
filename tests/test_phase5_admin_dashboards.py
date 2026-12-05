"""
OXCoin Phase 5 Regtest Integration Test
Verifies admin-api (auth + invariants + live overview of node-agent & public-api),
wallet-web/index.html, and mining-dashboard/index.html.
"""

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


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class TestPhase5AdminAndDashboards(unittest.TestCase):
    def test_admin_api_with_live_regtest_stack(self):
        self.assertTrue((ROOT / "wallet-web" / "index.html").is_file())
        self.assertTrue((ROOT / "mining-dashboard" / "index.html").is_file())

        with tempfile.TemporaryDirectory() as tmpdir:
            agent_bin = pathlib.Path(tmpdir) / "node-agent.exe"
            api_bin = pathlib.Path(tmpdir) / "public-api.exe"
            admin_bin = pathlib.Path(tmpdir) / "admin-api.exe"

            subprocess.run(["go", "build", "-o", str(agent_bin), "./cmd/node-agent"], cwd=ROOT / "node-agent", check=True)
            subprocess.run(["go", "build", "-o", str(api_bin), "./cmd/public-api"], cwd=ROOT / "public-api", check=True)
            subprocess.run(["go", "build", "-o", str(admin_bin), "./cmd/admin-api"], cwd=ROOT / "admin-api", check=True)

            agent_port = free_port()
            api_port = free_port()
            admin_port = free_port()

            agent_proc = subprocess.Popen(
                [str(agent_bin), "-rpc-url", "http://127.0.0.1:29443", "-listen", f"127.0.0.1:{agent_port}"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            api_proc = subprocess.Popen(
                [str(api_bin), "-network", "regtest", "-rpc-url", "http://127.0.0.1:29443", "-listen", f"127.0.0.1:{api_port}"],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            admin_proc = subprocess.Popen(
                [
                    str(admin_bin),
                    "-listen", f"127.0.0.1:{admin_port}",
                    "-token", "phase5-test-token",
                    "-node-agent", f"http://127.0.0.1:{agent_port}/healthz",
                    "-public-api", f"http://127.0.0.1:{api_port}/api/v1/chain/info",
                    "-pool-api", "",
                ],
                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            try:
                base = f"http://127.0.0.1:{admin_port}"
                deadline = time.time() + 15
                while time.time() < deadline:
                    try:
                        with urllib.request.urlopen(f"{base}/admin/v1/health", timeout=3) as r:
                            if r.status == 200:
                                break
                    except Exception:
                        time.sleep(0.3)
                else:
                    raise RuntimeError("admin-api did not start")

                # Wait briefly for public-api initial sync
                time.sleep(1.0)

                # Unauthenticated /overview must fail with 401
                with self.assertRaises(urllib.error.HTTPError) as ctx:
                    urllib.request.urlopen(f"{base}/admin/v1/overview", timeout=5)
                self.assertEqual(ctx.exception.code, 401)

                # Authenticated /overview must return live node_agent & public_api
                req = urllib.request.Request(
                    f"{base}/admin/v1/overview",
                    headers={"Authorization": "Bearer phase5-test-token"},
                )
                with urllib.request.urlopen(req, timeout=5) as r:
                    overview = json.loads(r.read().decode("utf-8"))
                self.assertTrue(overview["node_agent"]["reachable"])
                self.assertTrue(overview["public_api"]["reachable"])

                # Verify invariants
                req_inv = urllib.request.Request(
                    f"{base}/admin/v1/invariants",
                    headers={"Authorization": "Bearer phase5-test-token"},
                )
                with urllib.request.urlopen(req_inv, timeout=5) as r:
                    inv = json.loads(r.read().decode("utf-8"))
                self.assertFalse(inv["admin_mint"])
                self.assertEqual(inv["premine"], 0)
                self.assertFalse(inv["private_keys_stored"])
            finally:
                admin_proc.terminate()
                api_proc.terminate()
                agent_proc.terminate()
                admin_proc.wait(timeout=5)
                api_proc.wait(timeout=5)
                agent_proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()

