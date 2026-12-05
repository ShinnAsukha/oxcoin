# OXCoin Security Policy & Vulnerability Disclosure

- **Upstream Base:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`)
- **Patch Policy:** Minimal, auditable diffs only (`releases/0001-oxcoin-v32.1-network-identity.patch`). No cryptographic or consensus validation bypasses.
- **Key & Seed Protection:** Private keys and mnemonic seeds must never leave the non-custodial client or be logged/persisted on API servers.
- **Network Isolation:** Mainnet, testnet, and regtest use distinct magic bytes, ports, Bech32 HRPs, and genesis hashes.

