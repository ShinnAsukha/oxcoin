"""
OXCoin Phase 4 Regtest Integration Test
Tests node-agent (/healthz against live oxc-node-1), developer-sdk/python/oxcoin_sdk.py,
and explorer/index.html + developer-sdk/openapi.yaml presence.
"""

import json
import pathlib
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "developer-sdk" / "python"))

from oxcoin_sdk import OXCoinClient  # noqa: E402


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class TestPhase4NodeAgentExplorerSDK(unittest.TestCase):
    def test_node_agent_and_sdk_against_regtest(self):
        self.assertTrue((ROOT / "explorer" / "index.html").is_file())
        self.assertTrue((ROOT / "developer-sdk" / "openapi.yaml").is_file())

        with tempfile.TemporaryDirectory() as tmpdir:
            agent_bin = pathlib.Path(tmpdir) / "node-agent.exe"
            api_bin = pathlib.Path(tmpdir) / "public-api.exe"

            subprocess.run(
                ["go", "build", "-o", str(agent_bin), "./cmd/node-agent"],
                cwd=ROOT / "node-agent",
                check=True,
            )
            subprocess.run(
                ["go", "build", "-o", str(api_bin), "./cmd/public-api"],
                cwd=ROOT / "public-api",
                check=True,
            )

            agent_port = free_port()
            api_port = free_port()

            agent_proc = subprocess.Popen(
                [
                    str(agent_bin),
                    "-rpc-url", "http://127.0.0.1:29443",
                    "-listen", f"127.0.0.1:{agent_port}",
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
            )
            api_proc = subprocess.Popen(
                [
                    str(api_bin),
                    "-network", "regtest",
                    "-rpc-url", "http://127.0.0.1:29443",
                    "-listen", f"127.0.0.1:{api_port}",
                ],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
            )
            try:
                # Poll node-agent /healthz
                deadline = time.time() + 15
                health = None
                while time.time() < deadline:
                    try:
                        with urllib.request.urlopen(f"http://127.0.0.1:{agent_port}/healthz", timeout=5) as resp:
                            health = json.loads(resp.read().decode("utf-8"))
                            if health.get("reachable"):
                                break
                    except Exception:
                        time.sleep(0.3)
                self.assertIsNotNone(health)
                self.assertTrue(health["reachable"])
                self.assertEqual(health["chain"], "regtest")
                self.assertGreaterEqual(health["blocks"], 1)

                # Poll public-api via Python SDK
                sdk = OXCoinClient(f"http://127.0.0.1:{api_port}")
                deadline = time.time() + 15
                while time.time() < deadline:
                    try:
                        h = sdk.health()
                        if h.get("status") == "ok":
                            break
                    except Exception:
                        time.sleep(0.3)
                info = sdk.chain_info()
                self.assertEqual(info["network"], "regtest")
                self.assertGreaterEqual(info["tip_height"], 1)
                gen = sdk.block(0)
                self.assertEqual(gen["height"], 0)
            finally:
                agent_proc.terminate()
                api_proc.terminate()
                agent_proc.wait(timeout=5)
                api_proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()

