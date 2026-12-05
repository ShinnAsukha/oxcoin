# OXCoin Unified Test Center 2.0 Report — `utc2-20261205T122045Z-02bb0508`

- **Mode:** `full` | **OS:** `Windows 10` | **Network:** `regtest`
- **Start:** `2026-12-05T12:20:45.467250+00:00` | **End:** `2026-12-05T12:20:51.301164+00:00`
- **Upstream Commit:** `f0de87f040621468b956f01f526a43a010310501`
- **Summary:** PASS=17 | FAIL=0 | BLOCKED=2 | NOT_TESTED=1

| Check | Category | Status | Duration (ms) | Detail |
|---|---|---|---|---|
| Go Tests: wallet-core | go-unit | **PASS** | 393 | ok  	github.com/oxcoin/wallet-core/pkg/tx	(cached) |
| Go Tests: wallet-desktop | go-unit | **PASS** | 398 | ok  	github.com/oxcoin/wallet-desktop/internal/app	(cached) |
| Go Tests: indexer | go-unit | **PASS** | 549 | ok  	github.com/oxcoin/indexer/pkg/store	(cached) |
| Go Tests: public-api | go-unit | **PASS** | 433 | ok  	github.com/oxcoin/public-api/internal/server	(cached) |
| Go Tests: node-agent | go-unit | **PASS** | 538 | ok  	github.com/oxcoin/node-agent/internal/agent	(cached) |
| Go Tests: admin-api | go-unit | **PASS** | 401 | ok  	github.com/oxcoin/admin-api/internal/server	(cached) |
| Go Tests: mining-gateway | go-unit | **PASS** | 406 | ok  	github.com/oxcoin/mining-gateway/internal/stratum	(cached) |
| Go Tests: mining-pool | go-unit | **PASS** | 406 | ok  	github.com/oxcoin/mining-pool/internal/ledger	(cached) |
| Go Tests: merged-mining | go-unit | **PASS** | 306 | ok  	github.com/oxcoin/merged-mining/pkg/auxpow	(cached) |
| Go Tests: developer-sdk/go | go-unit | **PASS** | 403 | ok  	github.com/oxcoin/sdk-go	(cached) |
| Security & Invariant Audit | security | **PASS** | 132 | } |
| Network Identity & Bitcoin Isolation | security | **PASS** | 59 | } |
| Genesis 80-Byte PoW Verification | consensus | **PASS** | 133 | } |
| ASERT Reference Vectors & Monte Carlo DAA | daa | **PASS** | 82 | } |
| Monetary Security & Isolation (Regtest) | monetary | **PASS** | 156 | OK |
| Disaster Recovery UTXO Set Integrity | dr | **PASS** | 246 | } |
| Mainnet Readiness Technical Gates | readiness | **PASS** | 743 | } |
| Physical ASIC Hardware Stratum Test | hardware | **NOT_TESTED** | 0 | No physical SHA-256 ASIC attached in primary development environment |
| Independent Third-Party Security Audit | governance | **BLOCKED** | 0 | EXTERNAL_SECURITY_AUDIT_PENDING — requires external auditor |
| Public Testnet 60-90 Day Soak | network | **BLOCKED** | 0 | Requires external multi-provider Linux VPS nodes and DNS seed domains |
