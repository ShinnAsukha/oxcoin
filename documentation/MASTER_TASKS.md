# OXCoin Master Task Tracker

| Task ID | Module | Objective | Priority | Status | Test Status | Acceptance Criteria |
|---|---|---|---|---|---|---|
| T-01 | `reports/` | Baseline inventory, recovery point, task system | P0 | DONE | PASS | All 12 baseline docs generated with real hashes |
| T-02 | `blockchain-core/` | Upstream v32.1 & network isolation audit | P0 | IN_PROGRESS | PENDING | Patch applies cleanly, Bitcoin seeds/checkpoints cleared |
| T-03 | `scripts/daa_sim.py` | ASERT reference vectors & Monte Carlo DAA suite | P0 | PENDING | PENDING | Official BCHN vectors pass, 10+ scenarios simulated |
| T-04 | `tests/` | Monetary security & halving/maturity tests | P0 | PENDING | PENDING | Negative/overflow/double-spend/admin-mint rejected |
| T-05 | `wallet-core/` & `wallet-desktop/` | Argon2id encrypted keystore + CSP/Host/Session hardening | P0 | PENDING | PENDING | Roundtrip keystore + CSRF/Host rejection tests pass |
| T-06 | `mining-gateway/` & `mining-pool/` | Connection/IP/dup-share limits + PSBT payout batcher | P1 | PENDING | PENDING | Bounded queues + PSBT payout unsigned/signed tests pass |
| T-07 | `node-agent/` & `public-api/` & `admin-api/` | Signed envelopes, bounded rate-limiter, RBAC & audit log | P0 | PENDING | PENDING | Replay/flood/unauthorized role tests pass |
| T-08 | `explorer/` & UIs | Unified OX Systems design system (EN/TR + dark/light) | P1 | PENDING | PENDING | All UIs connected to real APIs, zero fake stats |
| T-09 | `tests/` | Unified Test Center 2.0 (Quick/Full/Security/DR modes) | P0 | PENDING | PENDING | Emits JSON+MD reports with Run ID |
| T-10 | `reports/` | Audit Package, Threat Models & Mainnet Go/No-Go Scorecard | P0 | PENDING | PENDING | Honest BLOCKED/NOT_TESTED external gates |

