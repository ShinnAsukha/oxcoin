# OXCoin Module Acceptance Criteria

1. **Consensus & Monetary:** Integer satoshi math (`int64`), `50 OXC` subsidy, `210,000` halving, `100` maturity, `0` premine, zero Bitcoin `bc1`/`tb1`/`bcrt1` acceptance.
2. **ASERT DAA:** Exact `int64`/`arith_uint256` match against BCHN `aserti3-2d` reference vectors; zero floating-point math in consensus.
3. **Wallet Security:** Argon2id + AES-256-GCM authenticated encryption, unique salts/nonces, zero secrets in logs/URLs/localStorage, Desktop Wallet Host/Origin/CSP/Session Token enforcement.
4. **Mining & Pool:** Bounded Stratum connection/share queues, duplicate share cache, PPLNS integer ledger, unsigned PSBT payout batching (no private keys in pool API).
5. **APIs & Agent:** Bounded rate-limiter state, trusted proxy handling, RBAC + audit logging in `admin-api`, signed command envelopes + replay protection in `node-agent`.
6. **Test & Release:** Reproducible verification via Unified Test Center 2.0 with JSON + Markdown evidence.

