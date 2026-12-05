"""
OXCoin Phase 10 — Unified Master Test Runner
Runs all OXCoin phase test suites sequentially and reports overall PASS/FAIL.
"""

import pathlib
import subprocess
import sys
import time

ROOT = pathlib.Path(__file__).resolve().parent.parent

SUITES = [
    "tests/test_phase6_daa_auxpow_web.py",
    "tests/test_phase7_wallet_desktop_security.py",
    "tests/test_phase8_admin_ui_network_verify.py",
    "tests/test_phase9_infra_dr.py",
    "scripts/mainnet_readiness_check.py",
]


def main():
    t0 = time.time()
    for rel in SUITES:
        print(f"=== Running {rel} ===")
        subprocess.run([sys.executable, str(ROOT / rel)], check=True)
    elapsed = round(time.time() - t0, 2)
    print(f"\nALL {len(SUITES)} OXCOIN MASTER SUITES PASSED in {elapsed}s")


if __name__ == "__main__":
    main()

