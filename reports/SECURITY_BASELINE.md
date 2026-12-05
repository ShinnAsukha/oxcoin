# OXCoin Security Baseline (Phase 01)

- **Upstream Pin:** `f0de87f040621468b956f01f526a43a010310501` (`Bitcoin Core v32.1`) — verified.
- **Zero Custody Invariants:** `mining-pool`, `public-api`, `admin-api`, `wallet-web` store zero private keys.
- **Zero Mint / Zero Premine:** Enforced in `0001-oxcoin-v32.1-network-identity.patch` and `admin-api` invariants.
- **Immediate Hardening Priorities:**
  1. ASERT-2day reference vectors & C++ consensus specification (Phase 03)
  2. Wallet-core encrypted keystore & Desktop Wallet Host/Origin/CSP/Session Token hardening (Phase 06)
  3. Mining Gateway per-IP/worker limits & duplicate share cache + Pool PSBT payout builder (Phase 07–08)
  4. Public API bounded rate-limiter & broadcast validation + Admin API RBAC & audit log (Phase 13–14)

