# OXCoin Consensus Specification (Phase 1)

- **Upstream Base:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`)
- **Consensus Engine:** Proof of Work (Double SHA-256), UTXO, Chainwork-based chain selection
- **Block Subsidy:** `GetBlockSubsidy` (`50 * COIN` initial, halving every `210,000` blocks, right-shift `nSubsidy >>= halvings`, `0` at `halvings >= 64`)
- **Target Block Interval:** `600` seconds
- **Coinbase Maturity:** `100` blocks
- **Active Script/TX Features from Genesis/Block 1:** BIP34, BIP65, BIP66, CSV (BIP68/112/113), SegWit (BIP141/143/144), Taproot/Schnorr (BIP340/341/342), PSBT, RBF, CPFP, Compact Blocks (BIP152), Encrypted P2P (BIP324).
- **Bitcoin Data Isolation:** All Bitcoin `checkpointData`, `defaultAssumeValid`, `nMinimumChainWork`, `m_assumeutxo_data`, `vSeeds`, `vFixedSeeds`, and `script_flag_exceptions` are cleared.

## Difficulty Adjustment Status
- **Regtest:** `fPowNoRetargeting = true`, `fPowAllowMinDifficultyBlocks = true` (instant block generation for testing).
- **Pre-Mainnet / Mainnet Research:** Bitcoin's 2,016-block DAA vs. ASERT will be simulated and audited in Phase 6/7 before Mainnet Launch Gate approval.

