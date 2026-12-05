"""
OXCoin Phase 12 Production Upgrade Verification
Verifies:
1. oxc-public-api.exe with -snapshot persistence, /api/v1/blocks, and /api/v1/mempool against live regtest.
2. developer-sdk/go unit tests and developer-sdk/js/oxcoin_sdk.mjs presence.
3. 2-node docker-compose.testnet.yml structure.
"""

import json
import pathlib
import socket
import subprocess
import tempfile
import time
import unittest
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class TestPhase12ProductionUpgrade(unittest.TestCase):
    def test_snapshot_recent_blocks_mempool_and_sdks(self):
        self.assertTrue((ROOT / "developer-sdk" / "js" / "oxcoin_sdk.mjs").is_file())
        testnet_yml = (ROOT / "infrastructure" / "docker" / "docker-compose.testnet.yml").read_text(encoding="utf-8")
        self.assertIn("oxc-testnet-node-1", testnet_yml)
        self.assertIn("oxc-testnet-node-2", testnet_yml)

        subprocess.run(["go", "test", "./..."], cwd=ROOT / "developer-sdk" / "go", check=True)

        with tempfile.TemporaryDirectory() as tmpdir:
            snap_file = pathlib.Path(tmpdir) / "api-snap.json"
            api_port = free_port()
            proc = subprocess.Popen(
                [
                    str(ROOT / "bin" / "oxc-public-api.exe"),
                    "-network", "regtest",
                    "-rpc-url", "http://127.0.0.1:29443",
                    "-listen", f"127.0.0.1:{api_port}",
                    "-snapshot", str(snap_file),
                ],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
            try:
                base = f"http://127.0.0.1:{api_port}"
                deadline = time.time() + 45
                while time.time() < deadline:
                    try:
                        with urllib.request.urlopen(f"{base}/api/v1/blocks?limit=5", timeout=3) as r:
                            blocks = json.loads(r.read().decode("utf-8"))
                            if blocks.get("count", 0) >= 1:
                                break
                    except Exception:
                        time.sleep(0.4)
                else:
                    raise RuntimeError("public-api did not index blocks in time")

                self.assertGreaterEqual(blocks["count"], 1)
                with urllib.request.urlopen(f"{base}/api/v1/mempool", timeout=5) as r:
                    mem = json.loads(r.read().decode("utf-8"))
                self.assertIn("txids", mem)
                snap_deadline = time.time() + 60
                while time.time() < snap_deadline and not snap_file.is_file():
                    time.sleep(0.5)
                self.assertTrue(snap_file.is_file(), "Snapshot file was not written")
            finally:
                proc.terminate()
                proc.wait(timeout=5)


if __name__ == "__main__":
    unittest.main()
