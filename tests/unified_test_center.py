"""
OXCoin Unified Test Center (Phase 1 Baseline)
Runs real verification checks and emits JSON + Markdown reports with Run ID.
Statuses: PASS, FAIL, BLOCKED, NOT_TESTED.
"""

import base64
import datetime
import http.client
import json
import os
import pathlib
import subprocess
import sys
import time
import uuid

ROOT = pathlib.Path(__file__).resolve().parent.parent
REPORTS_DIR = ROOT / "tests" / "reports"
REPORTS_DIR.mkdir(parents=True, exist_ok=True)

EXPECTED_REGTEST_GENESIS = "5fc2814319449273a4f39c8101f72704b879d8ae87551369e9ad6ff3115ec070"
RPC_USER = "oxcdev"
RPC_PASS = "oxcdev_regtest_only_secret"


def rpc_call(port: int, method: str, params=None, wallet: str | None = None):
    if params is None:
        params = []
    path = f"/wallet/{wallet}" if wallet else "/"
    payload = json.dumps({"jsonrpc": "2.0", "id": "utc", "method": method, "params": params}).encode("utf-8")
    auth = base64.b64encode(f"{RPC_USER}:{RPC_PASS}".encode("utf-8")).decode("ascii")
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=60)
    try:
        conn.request("POST", path, body=payload, headers={
            "Content-Type": "application/json",
            "Authorization": f"Basic {auth}",
        })
        resp = conn.getresponse()
        raw = resp.read().decode("utf-8")
        if resp.status >= 400 and not raw:
            raise RuntimeError(f"HTTP {resp.status} {resp.reason}")
        data = json.loads(raw)
        if data.get("error"):
            raise RuntimeError(f"RPC error {method}: {data['error']}")
        return data["result"]
    finally:
        conn.close()


def wait_for_node(port: int, timeout_s: int = 30) -> dict:
    deadline = time.time() + timeout_s
    last_err = None
    while time.time() < deadline:
        try:
            return rpc_call(port, "getblockchaininfo")
        except Exception as exc:
            last_err = exc
            time.sleep(1)
    raise RuntimeError(f"Node on port {port} did not become ready: {last_err}")


def run_check(results: list, name: str, category: str, fn):
    t0 = time.time()
    try:
        detail = fn()
        results.append({
            "name": name,
            "category": category,
            "status": "PASS",
            "duration_ms": int((time.time() - t0) * 1000),
            "detail": detail,
        })
    except Exception as exc:
        results.append({
            "name": name,
            "category": category,
            "status": "FAIL",
            "duration_ms": int((time.time() - t0) * 1000),
            "detail": str(exc),
        })


def main():
    run_id = f"utc-{datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')}-{uuid.uuid4().hex[:8]}"
    started_at = datetime.datetime.now(datetime.timezone.utc).isoformat()

    try:
        core_commit = subprocess.check_output(
            ["git", "-C", str(ROOT / "blockchain-core"), "rev-parse", "HEAD"],
            text=True,
        ).strip()
    except Exception:
        core_commit = "unknown"

    results = []

    # 1. Upstream Pin check
    def check_upstream_pin():
        pin_path = ROOT / "security" / "UPSTREAM_PIN.json"
        data = json.loads(pin_path.read_text(encoding="utf-8"))
        assert data["upstream"]["release_tag"] == "v32.1"
        assert data["upstream"]["commit_sha1"] == "f0de87f040621468b956f01f526a43a010310501"
        return f"Pinned to Bitcoin Core {data['upstream']['release_tag']} ({data['upstream']['commit_sha1'][:12]})"

    run_check(results, "Upstream Pin Verification", "security", check_upstream_pin)

    # 2. Tokenomics integer math tests
    def check_tokenomics():
        proc = subprocess.run(
            [sys.executable, "-m", "unittest", "tests/test_tokenomics_invariants.py"],
            cwd=str(ROOT),
            capture_output=True,
            text=True,
            check=True,
        )
        return proc.stderr.strip().splitlines()[-1]

    run_check(results, "Tokenomics & Supply Invariants", "consensus", check_tokenomics)

    # 3. 3-Node Regtest Connectivity & Genesis
    nodes_ready = False

    def check_nodes_and_genesis():
        nonlocal nodes_ready
        heights = {}
        for name, port in [("oxc-node-1", 29443), ("oxc-node-2", 29543), ("oxc-node-3", 29643)]:
            info = wait_for_node(port, timeout_s=30)
            assert info["chain"] == "regtest", f"{name} chain={info['chain']}"
            genesis = rpc_call(port, "getblockhash", [0])
            assert genesis == EXPECTED_REGTEST_GENESIS, f"{name} genesis={genesis}"
            heights[name] = info["blocks"]
        nodes_ready = True
        return f"3 nodes online; genesis={EXPECTED_REGTEST_GENESIS[:16]}...; heights={heights}"

    run_check(results, "3-Node Regtest Genesis & RPC Health", "blockchain", check_nodes_and_genesis)

    if nodes_ready:
        def check_peers():
            deadline = time.time() + 20
            while time.time() < deadline:
                peers1 = rpc_call(29443, "getpeerinfo")
                if len(peers1) >= 2:
                    return f"oxc-node-1 connected to {len(peers1)} peers"
                time.sleep(1)
            raise AssertionError("oxc-node-1 did not reach >=2 peers")

        run_check(results, "P2P Peer Mesh Connectivity", "network", check_peers)

        def check_wallet_mine_and_transfer():
            w1 = "utc_wallet_1"
            w2 = "utc_wallet_2"
            for port, wname in [(29443, w1), (29543, w2)]:
                loaded = rpc_call(port, "listwallets")
                if wname not in loaded:
                    try:
                        rpc_call(port, "loadwallet", [wname])
                    except Exception:
                        rpc_call(port, "createwallet", [wname])

            addr1 = rpc_call(29443, "getnewaddress", ["miner", "bech32"], wallet=w1)
            addr2 = rpc_call(29543, "getnewaddress", ["receiver", "bech32"], wallet=w2)
            assert addr1.startswith("roxc1"), f"Unexpected Bech32 prefix: {addr1}"
            assert addr2.startswith("roxc1"), f"Unexpected Bech32 prefix: {addr2}"

            # Mine in batches of 20 until at least height 101 so coinbase matures
            height = rpc_call(29443, "getblockcount")
            while height < 101:
                batch = min(20, 101 - height)
                rpc_call(29443, "generatetoaddress", [batch, addr1], wallet=w1)
                height = rpc_call(29443, "getblockcount")

            # Send 12.5 OXC from node-1 to node-2
            txid = rpc_call(29443, "sendtoaddress", [addr2, 12.5], wallet=w1)
            # Confirm with 1 block
            rpc_call(29443, "generatetoaddress", [1, addr1], wallet=w1)

            # Wait for node-2 & node-3 to sync
            target_height = rpc_call(29443, "getblockcount")
            deadline = time.time() + 20
            while time.time() < deadline:
                h2 = rpc_call(29543, "getblockcount")
                h3 = rpc_call(29643, "getblockcount")
                if h2 == target_height and h3 == target_height:
                    break
                time.sleep(0.5)
            else:
                raise AssertionError(f"Nodes out of sync: n1={target_height}, n2={h2}, n3={h3}")

            bal2 = rpc_call(29543, "getbalance", [], wallet=w2)
            assert bal2 >= 12.5, f"Expected >= 12.5 OXC on node-2, got {bal2}"
            return f"Mined 102 blocks, txid={txid[:16]}..., node-2 balance={bal2} OXC, all 3 nodes synced at height {target_height}"

        run_check(results, "Bech32 (roxc1), Mining, UTXO Transfer & 3-Node Sync", "blockchain", check_wallet_mine_and_transfer)

        def check_wrong_network_address_rejection():
            # Bitcoin mainnet bech32 address must be rejected by OXCoin regtest
            res = rpc_call(29443, "validateaddress", ["bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4"])
            assert res["isvalid"] is False, "Bitcoin mainnet address was accepted!"
            return "Bitcoin mainnet bc1 address properly rejected (isvalid=false)"

        run_check(results, "Cross-Network Address Isolation", "security", check_wrong_network_address_rejection)
    else:
        for skipped in [
            ("P2P Peer Mesh Connectivity", "network"),
            ("Bech32 (roxc1), Mining, UTXO Transfer & 3-Node Sync", "blockchain"),
            ("Cross-Network Address Isolation", "security"),
        ]:
            results.append({
                "name": skipped[0],
                "category": skipped[1],
                "status": "BLOCKED",
                "duration_ms": 0,
                "detail": "Blocked because 3-node regtest cluster is not reachable",
            })

    summary = {
        "PASS": sum(1 for r in results if r["status"] == "PASS"),
        "FAIL": sum(1 for r in results if r["status"] == "FAIL"),
        "BLOCKED": sum(1 for r in results if r["status"] == "BLOCKED"),
        "NOT_TESTED": sum(1 for r in results if r["status"] == "NOT_TESTED"),
    }

    report = {
        "run_id": run_id,
        "started_at_utc": started_at,
        "environment": "local-docker-regtest",
        "blockchain_core_commit": core_commit,
        "summary": summary,
        "results": results,
    }

    json_path = REPORTS_DIR / f"{run_id}.json"
    md_path = REPORTS_DIR / f"{run_id}.md"
    json_path.write_text(json.dumps(report, indent=2), encoding="utf-8")

    md_lines = [
        f"# OXCoin Unified Test Center Report — `{run_id}`",
        "",
        f"- **Timestamp (UTC):** {started_at}",
        f"- **Environment:** `local-docker-regtest`",
        f"- **Blockchain Core Commit:** `{core_commit}`",
        f"- **Summary:** PASS={summary['PASS']} | FAIL={summary['FAIL']} | BLOCKED={summary['BLOCKED']} | NOT_TESTED={summary['NOT_TESTED']}",
        "",
        "| Check | Category | Status | Duration (ms) | Detail |",
        "|---|---|---|---|---|",
    ]
    for r in results:
        md_lines.append(f"| {r['name']} | {r['category']} | **{r['status']}** | {r['duration_ms']} | {r['detail']} |")
    md_path.write_text("\n".join(md_lines) + "\n", encoding="utf-8")

    print(f"Report written: {json_path}")
    print(f"Summary: {summary}")
    if summary["FAIL"] > 0 or summary["BLOCKED"] > 0:
        sys.exit(1)


if __name__ == "__main__":
    main()

