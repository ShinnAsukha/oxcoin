"""
OXCoin Phase 10 — Mainnet Readiness Automated Gate Checker
Verifies all internal technical gates (manifests 1-9, security_audit, network_identity, DR UTXO check)
and honestly reports external gates (independent security audit, mainnet genesis) as PENDING_EXTERNAL_GATE.
"""

import json
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent

REQUIRED_MANIFESTS = [
    "phase1-regtest-manifest.json",
    "phase2-mining-manifest.json",
    "phase3-wallet-indexer-manifest.json",
    "phase4-explorer-agent-sdk-manifest.json",
    "phase5-admin-dashboards-manifest.json",
    "phase6-daa-auxpow-web-manifest.json",
    "phase7-wallet-desktop-security-manifest.json",
    "phase8-admin-ui-network-manifest.json",
    "phase9-infra-dr-manifest.json",
]


def check() -> dict:
    for m in REQUIRED_MANIFESTS:
        p = ROOT / "releases" / m
        assert p.is_file(), f"Missing release manifest: {m}"

    sec = json.loads(subprocess.check_output(["python", str(ROOT / "scripts" / "security_audit.py")], text=True))
    assert sec["status"] == "PASS"

    net = json.loads(subprocess.check_output(["python", str(ROOT / "scripts" / "verify_network_identity.py")], text=True))
    assert net["status"] == "PASS"

    dr = json.loads(subprocess.check_output(["python", str(ROOT / "scripts" / "verify_dr_backup.py")], text=True))
    assert dr["status"] == "PASS"

    return {
        "technical_gates": "PASS",
        "manifests_verified": len(REQUIRED_MANIFESTS),
        "external_gates": {
            "independent_security_audit": "PENDING_EXTERNAL_GATE",
            "public_testnet_soak": "PENDING_EXTERNAL_GATE",
            "mainnet_genesis_ceremony": "PENDING_EXTERNAL_GATE",
        },
        "mainnet_launch_allowed": False,
    }


if __name__ == "__main__":
    res = check()
    print(json.dumps(res, indent=2))
    if res["technical_gates"] != "PASS":
        sys.exit(1)

