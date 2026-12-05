# OXCoin External Security Audit Package (Phase 26)

- **Audit Status:** `EXTERNAL_SECURITY_AUDIT_PENDING`
- **Repository Root:** `E:\OXC\OXCoin`
- **Upstream Pin:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`)

## Auditor Scope & Evidence
1. **Consensus Patch:** `releases/0001-oxcoin-v32.1-network-identity.patch` & `releases/genesis-parameters.json`
2. **ASERT Specification & Reference Vectors:** `documentation/ASERT_SPECIFICATION.md`, `scripts/asert_reference.py`, `reports/DAA_COMPARISON.json`
3. **Wallet Cryptography:** `wallet-core/` (`pkg/hd`, `pkg/keystore` Argon2id+AES-256-GCM, `pkg/psbt`, `pkg/tx`, `pkg/secrets`) & `wallet-desktop/` (Host/Origin/CSP/Session Token hardening)
4. **Mining & Accounting:** `mining-gateway/` & `mining-pool/` (PPLNS integer math, double-entry ledger, zero payout key custody)
5. **APIs & Indexer:** `indexer/` (reorg rollback + atomic snapshot), `public-api/` (bounded rate-limiter), `admin-api/` (audit log + zero-mint invariants)
6. **Reproduction:** `python tests/unified_test_center_2.py --mode full` (Zero secrets included in audit bundle).

