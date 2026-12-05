# OXCoin Baseline Inventory (Phase 01)

- **Workspace:** `E:\OXC\OXCoin`
- **Upstream Pin:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`)
- **Active Regtest Containers:** `oxc-node-1`, `oxc-node-2`, `oxc-node-3` (`Up`)
- **TODO/FIXME/MOCK/PLACEHOLDER Scan:** 0 matches across non-upstream OXCoin source files.

## Module Classification
| Module | Status | Notes |
|---|---|---|
| `blockchain-core/` | VERIFIED | Regtest 3-node verified; Mainnet ASERT DAA C++ patch pending Phase 03 |
| `wallet-core/` | VERIFIED | BIP39/32/84, BIP143, BIP174 PSBT, SecretString redaction; needs encrypted keystore + Taproot capability matrix |
| `wallet-desktop/` | PARTIALLY_IMPLEMENTED | Loopback HTTP + embedded UI verified; needs Host/Origin/CSP/Session Token hardening (Phase 06) |
| `wallet-web/` | VERIFIED | Watch-only policy enforced; zero private keys |
| `indexer/` | VERIFIED | Reorg rollback + atomic JSON snapshot + txids; needs SQLite/WAL scalability benchmark (Phase 12) |
| `public-api/` | PARTIALLY_IMPLEMENTED | Rate limit + CORS + endpoints verified; needs bounded limiter eviction, proxy-header trust, request size/timeout hardening (Phase 13) |
| `admin-api/` | PARTIALLY_IMPLEMENTED | Bearer token + invariants verified; needs RBAC/audit log/session hardening (Phase 14) |
| `node-agent/` | PARTIALLY_IMPLEMENTED | TLS 1.3 mTLS + `/healthz` verified; needs signed command envelope + device identity + disk/CPU/mem telemetry (Phase 11) |
| `mining-gateway/` | PARTIALLY_IMPLEMENTED | Stratum V1 + `getblocktemplate`/`submitblock` verified on regtest; needs connection/IP limits, duplicate share cache, stale/version-rolling checks (Phase 07) |
| `mining-pool/` | VERIFIED | PPLNS integer satoshi + double-entry ledger + 100-block maturity; needs PSBT payout batch builder (Phase 08) |
| `merged-mining/` | PARTIALLY_IMPLEMENTED | Go Merkle branch verifier (`0x4F58`) verified; C++ consensus AuxPoW integration NOT_TESTED / NOT_ENABLED |
| `developer-sdk/` | VERIFIED | OpenAPI 3.1.0 + Python/Go/JS SDKs |
| `explorer/` & UIs | PARTIALLY_IMPLEMENTED | Functional MVP UIs; Phase 15 will upgrade design system, EN/TR i18n, theme persistence, and rich details |
| `infrastructure/` | VERIFIED | Regtest, 2-node Testnet, Mainnet compose templates, Prometheus config |
| `security/` & `scripts/` | VERIFIED | `security_audit.py`, `verify_network_identity.py`, `verify_dr_backup.py`, `verify_genesis_params.py`, `daa_sim.py` |

