"""
OXCoin Unified Test Center 2.0 (Phase 23)
Supports modes: quick, full, security, dr, readiness.
Emits JSON + Markdown reports with Run ID, timings, OS, commit, and honest PASS/FAIL/BLOCKED/NOT_TESTED statuses.
"""

import argparse
import datetime
import json
import pathlib
import platform
import subprocess
import sys
import time
import uuid

ROOT = pathlib.Path(__file__).resolve().parent.parent
REPORTS_DIR = ROOT / "tests" / "reports"
MASTER_MD = ROOT / "reports" / "UNIFIED_TEST_CENTER_REPORT.md"
REPORTS_DIR.mkdir(parents=True, exist_ok=True)
(ROOT / "reports").mkdir(parents=True, exist_ok=True)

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
    "developer-sdk/go",
]


def run_cmd_check(results: list, name: str, category: str, cmd: list[str], cwd: pathlib.Path):
    t0 = time.time()
    proc = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True)
    dur_ms = int((time.time() - t0) * 1000)
    status = "PASS" if proc.returncode == 0 else "FAIL"
    detail = (proc.stdout or proc.stderr or "").strip().splitlines()
    summary = detail[-1] if detail else f"exit={proc.returncode}"
    results.append({
        "name": name,
        "category": category,
        "command": " ".join(cmd),
        "status": status,
        "exit_code": proc.returncode,
        "duration_ms": dur_ms,
        "detail": summary[:220],
    })


def main():
    parser = argparse.ArgumentParser(description="OXCoin Unified Test Center 2.0")
    parser.add_argument("--mode", default="full", choices=["quick", "full", "security", "dr", "readiness"])
    args = parser.parse_args()

    run_id = f"utc2-{datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')}-{uuid.uuid4().hex[:8]}"
    started_at = datetime.datetime.now(datetime.timezone.utc).isoformat()
    core_commit = subprocess.check_output(
        ["git", "-C", str(ROOT / "blockchain-core"), "rev-parse", "HEAD"], text=True
    ).strip()

    results = []

    if args.mode in ("quick", "full"):
        for mod in GO_MODULES:
            run_cmd_check(results, f"Go Tests: {mod}", "go-unit", ["go", "test", "./..."], ROOT / mod)

    if args.mode in ("quick", "full", "security", "readiness"):
        run_cmd_check(results, "Security & Invariant Audit", "security", [sys.executable, str(ROOT / "scripts" / "security_audit.py")], ROOT)
        run_cmd_check(results, "Network Identity & Bitcoin Isolation", "security", [sys.executable, str(ROOT / "scripts" / "verify_network_identity.py")], ROOT)
        run_cmd_check(results, "Genesis 80-Byte PoW Verification", "consensus", [sys.executable, str(ROOT / "scripts" / "verify_genesis_params.py")], ROOT)
        run_cmd_check(results, "ASERT Reference Vectors & Monte Carlo DAA", "daa", [sys.executable, str(ROOT / "scripts" / "asert_reference.py")], ROOT)

    if args.mode in ("full", "dr"):
        run_cmd_check(results, "Monetary Security & Isolation (Regtest)", "monetary", [sys.executable, str(ROOT / "tests" / "test_monetary_and_isolation.py")], ROOT)
        run_cmd_check(results, "Disaster Recovery UTXO Set Integrity", "dr", [sys.executable, str(ROOT / "scripts" / "verify_dr_backup.py")], ROOT)

    if args.mode in ("full", "readiness"):
        run_cmd_check(results, "Mainnet Readiness Technical Gates", "readiness", [sys.executable, str(ROOT / "scripts" / "mainnet_readiness_check.py")], ROOT)

    # Honest external gates / hardware exclusions
    results.append({
        "name": "Physical ASIC Hardware Stratum Test",
        "category": "hardware",
        "command": "N/A",
        "status": "NOT_TESTED",
        "exit_code": 0,
        "duration_ms": 0,
        "detail": "No physical SHA-256 ASIC attached in primary development environment",
    })
    results.append({
        "name": "Independent Third-Party Security Audit",
        "category": "governance",
        "command": "N/A",
        "status": "BLOCKED",
        "exit_code": 0,
        "duration_ms": 0,
        "detail": "EXTERNAL_SECURITY_AUDIT_PENDING — requires external auditor",
    })
    results.append({
        "name": "Public Testnet 60-90 Day Soak",
        "category": "network",
        "command": "N/A",
        "status": "BLOCKED",
        "exit_code": 0,
        "duration_ms": 0,
        "detail": "Requires external multi-provider Linux VPS nodes and DNS seed domains",
    })

    ended_at = datetime.datetime.now(datetime.timezone.utc).isoformat()
    summary = {
        "PASS": sum(1 for r in results if r["status"] == "PASS"),
        "FAIL": sum(1 for r in results if r["status"] == "FAIL"),
        "BLOCKED": sum(1 for r in results if r["status"] == "BLOCKED"),
        "NOT_TESTED": sum(1 for r in results if r["status"] == "NOT_TESTED"),
    }

    report = {
        "run_id": run_id,
        "mode": args.mode,
        "started_at_utc": started_at,
        "ended_at_utc": ended_at,
        "os": f"{platform.system()} {platform.release()}",
        "network_type": "regtest",
        "upstream_commit": core_commit,
        "summary": summary,
        "results": results,
    }

    json_path = REPORTS_DIR / f"{run_id}.json"
    json_path.write_text(json.dumps(report, indent=2), encoding="utf-8")

    md = [
        f"# OXCoin Unified Test Center 2.0 Report — `{run_id}`",
        "",
        f"- **Mode:** `{args.mode}` | **OS:** `{report['os']}` | **Network:** `{report['network_type']}`",
        f"- **Start:** `{started_at}` | **End:** `{ended_at}`",
        f"- **Upstream Commit:** `{core_commit}`",
        f"- **Summary:** PASS={summary['PASS']} | FAIL={summary['FAIL']} | BLOCKED={summary['BLOCKED']} | NOT_TESTED={summary['NOT_TESTED']}",
        "",
        "| Check | Category | Status | Duration (ms) | Detail |",
        "|---|---|---|---|---|",
    ]
    for r in results:
        md.append(f"| {r['name']} | {r['category']} | **{r['status']}** | {r['duration_ms']} | {r['detail']} |")
    MASTER_MD.write_text("\n".join(md) + "\n", encoding="utf-8")

    print(f"Report written: {json_path}")
    print(f"Summary: {summary}")
    if summary["FAIL"] > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()

