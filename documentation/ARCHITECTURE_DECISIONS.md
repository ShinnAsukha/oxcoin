# OXCoin Architecture Decision Records (ADRs)

- **ADR-001 (Upstream Base):** Use Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`) with minimal, auditable patches rather than a custom blockchain implementation.
- **ADR-002 (Network Isolation):** Separate magic bytes (`OXCM`/`OXCT`/`OXCR`), ports (`19333`/`29333`/`29444`), and Bech32 HRPs (`oxc`/`toxc`/`roxc`); clear Bitcoin seeds, checkpoints, and AssumeValid.
- **ADR-003 (DAA Selection):** Evaluate `aserti3-2d` (600s target, 172800s half-life) against `Bitcoin-2016`; keep disabled in mainnet until C++ differential tests, security review, and user approval are complete.
- **ADR-004 (AuxPoW Policy):** Keep `merged-mining/pkg/auxpow` as research/verification until full C++ consensus integration and independent audit are completed; never claim Bitcoin hashrate security prematurely.
- **ADR-005 (Zero-Custody Services):** `public-api`, `admin-api`, `mining-pool`, and `wallet-web` never hold user or payout private keys.

