# OXCoin External Dependencies

| Dependency | Version / Source | Purpose | Verification |
|---|---|---|---|
| Bitcoin Core | `v32.1` (`f0de87f040621468b956f01f526a43a010310501`) | Consensus & P2P node | `security/UPSTREAM_PIN.json` |
| Go Toolchain | `1.27.4` | Services, SDK, Wallet Core | `go.mod` / `go.sum` |
| Python | `3.11.9` | Test Center, audits, DAA sim | Standard library + `unittest` |
| Docker Desktop | WSL2 | Isolated multi-node regtest/testnet | `infrastructure/docker/*.yml` |
| `btcec/v2` & `go-bip39` | `v2.5.1` / `v1.1.0` | secp256k1 & BIP39 | `wallet-core/go.sum` |
| `golang.org/x/crypto` | `v0.59.0` | Argon2id, RIPEMD160 | `wallet-core/go.sum` |

