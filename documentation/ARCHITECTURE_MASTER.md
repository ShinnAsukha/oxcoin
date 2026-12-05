# OXCoin (OXC) — Master Architecture & Operations Guide

## 1. Core Consensus & Network Identity
- **Upstream Base:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`)
- **Algorithm:** Double SHA-256 Proof-of-Work, SegWit + Taproot, `1 OXC = 100,000,000` satoshis (`int64`)
- **Tokenomics:** `50 OXC` initial reward, `210,000` halving interval, `100` block maturity, `0` premine/dev-tax/admin-mint
- **Networks:** Mainnet (`oxc` / `OXCM` / `19333`), Testnet (`toxc` / `OXCT` / `29333`), Regtest (`roxc` / `OXCR` / `29444`)

## 2. Compiled Service Binaries (`bin/`)
Built via `scripts/build_all.ps1`:
- `oxc-wallet.exe` — Non-custodial BIP39/BIP32/BIP84/BIP174 CLI
- `oxc-wallet-desktop.exe` — Loopback desktop wallet UI (`127.0.0.1:19440`)
- `oxc-indexer.exe` — Reorg-aware UTXO & block indexer
- `oxc-public-api.exe` — Rate-limited read-only REST API & tx broadcaster (`127.0.0.1:19410`)
- `oxc-node-agent.exe` — mTLS-ready node health agent (`127.0.0.1:19420`)
- `oxc-admin-api.exe` — Bearer-token protected non-consensus ops API (`127.0.0.1:19430`)
- `oxc-mining-pool.exe` — PPLNS integer-satoshi pool ledger (`127.0.0.1:19350`)
- `oxc-mining-gateway.exe` — Stratum V1 gateway (`127.0.0.1:3333`) -> `oxcoind` (`getblocktemplate`/`submitblock`)
- `oxc-dev-miner.exe` — Regtest-only Double SHA-256 CPU miner

## 3. One-Command Operations
- Build all binaries: `powershell -ExecutionPolicy Bypass -File E:\OXC\OXCoin\scripts\build_all.ps1`
- Start full regtest stack + live miner: `powershell -ExecutionPolicy Bypass -File E:\OXC\OXCoin\scripts\start_oxcoin_stack.ps1 -StartMiner`
- Stop local services: `powershell -ExecutionPolicy Bypass -File E:\OXC\OXCoin\scripts\stop_oxcoin_stack.ps1`
- Master verification: `python E:\OXC\OXCoin\tests\run_all_phases.py`

