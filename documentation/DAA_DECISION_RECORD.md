# OXCoin DAA Decision Record (ADR-DAA-01)

- **Status:** `APPROVED_ASERT_2DAY_BY_OWNER` (Pending C++ Docker rebuild & differential run before Mainnet release)
- **Selected Mainnet DAA:** `ASERT-2day` (`aserti3-2d`, 600s target spacing, 172,800s half-life, zero floating-point) via `releases/0002-oxcoin-asert-daa.patch`.
- **Comparison:** Under `10x` and `100x` hashrate spikes followed by 90–99% drops, `Bitcoin-2016` stalls due to its 2016-block window and 4x clamp, whereas `ASERT-2day` recovers smoothly (`final_rel_difficulty = 1.1482` after `100x` spike + `99%` drop in Monte Carlo simulation).
- **Policy:** Mainnet DAA is immutable once activated and cannot be altered via API/admin configuration.

