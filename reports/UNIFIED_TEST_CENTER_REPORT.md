# OXCoin Unified Test Center 2.0 Report — `utc2-20261205T151805Z-c22f76a3`

- **Mode:** `quick` | **OS:** `Windows 10` | **Network:** `regtest`
- **Start:** `2026-12-05T15:18:05.716793+00:00` | **End:** `2026-12-05T15:18:09.912218+00:00`
- **Upstream Commit:** `f0de87f040621468b956f01f526a43a010310501`
- **Summary:** PASS=14 | FAIL=0 | BLOCKED=2 | NOT_TESTED=1

| Check | Category | Status | Duration (ms) | Detail |
|---|---|---|---|---|
| Go Tests: wallet-core | go-unit | **PASS** | 361 | ok  	github.com/oxcoin/wallet-core/pkg/tx	(cached) |
| Go Tests: wallet-desktop | go-unit | **PASS** | 385 | ok  	github.com/oxcoin/wallet-desktop/internal/app	(cached) |
| Go Tests: indexer | go-unit | **PASS** | 398 | ok  	github.com/oxcoin/indexer/pkg/store	(cached) |
| Go Tests: public-api | go-unit | **PASS** | 368 | ok  	github.com/oxcoin/public-api/internal/server	(cached) |
| Go Tests: node-agent | go-unit | **PASS** | 375 | ok  	github.com/oxcoin/node-agent/internal/agent	(cached) |
| Go Tests: admin-api | go-unit | **PASS** | 374 | ok  	github.com/oxcoin/admin-api/internal/server	(cached) |
| Go Tests: mining-gateway | go-unit | **PASS** | 417 | ok  	github.com/oxcoin/mining-gateway/internal/stratum	(cached) |
| Go Tests: mining-pool | go-unit | **PASS** | 425 | ok  	github.com/oxcoin/mining-pool/internal/ledger	(cached) |
| Go Tests: merged-mining | go-unit | **PASS** | 295 | ok  	github.com/oxcoin/merged-mining/pkg/auxpow	(cached) |
| Go Tests: developer-sdk/go | go-unit | **PASS** | 356 | ok  	github.com/oxcoin/sdk-go	(cached) |
| Security & Invariant Audit | security | **PASS** | 112 | } |
| Network Identity & Bitcoin Isolation | security | **PASS** | 66 | } |
| Genesis 80-Byte PoW Verification | consensus | **PASS** | 107 | } |
| ASERT Reference Vectors & Monte Carlo DAA | daa | **PASS** | 76 | } |
| Physical ASIC Hardware Stratum Test | hardware | **NOT_TESTED** | 0 | No physical SHA-256 ASIC attached in primary development environment |
| Independent Third-Party Security Audit | governance | **BLOCKED** | 0 | EXTERNAL_SECURITY_AUDIT_PENDING — requires external auditor |
| Public Testnet 60-90 Day Soak | network | **BLOCKED** | 0 | Requires external multi-provider Linux VPS nodes and DNS seed domains |
