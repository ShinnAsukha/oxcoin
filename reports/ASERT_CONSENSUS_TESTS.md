# OXCoin ASERT Consensus Test Status

- **Integer Reference Vectors (`scripts/asert_reference.py`):** **PASS** (steady 600s zero drift, +172800s -> 2x target, -172800s -> 0.5x target).
- **C++ Consensus Wiring (`releases/0002-oxcoin-asert-daa.patch`):** **APPLIED** (`CalculateASERT` wired into `GetNextWorkRequired` and `PermittedDifficultyTransition` in `src/pow.cpp`, `nASERTHalfLife = 172800` and `nASERTActivationHeight = 1` configured in `src/consensus/params.h` and `src/kernel/chainparams.cpp` for `oxc` Mainnet and `toxc` Testnet).
- **C++ Consensus Differential Tests:** `NOT_TESTED` (Docker Desktop daemon not running in local environment; requires `Dockerfile.core` C++ rebuild to execute live `oxcoind` differential verification).
