# OXCoin Mining Gateway (`mining-gateway`)

The OXCoin Mining Gateway bridges `oxcoind` (`getblocktemplate` / `submitblock`) and mining clients over Stratum V1, and includes a **SHA-256d Development CPU Miner** strictly for `regtest` integration testing.

## Components

- `cmd/gateway`: Stratum V1 TCP server integrating directly with `oxcoind` JSON-RPC (`getblocktemplate` with `{"rules": ["segwit"]}` and `submitblock`), validating share PoW, rejecting stale/duplicate/low-difficulty shares, and optionally forwarding accepted shares and found blocks to `mining-pool`.
- `cmd/miner`: Regtest-only Double SHA-256 CPU miner that connects over Stratum V1 (`mining.subscribe`, `mining.authorize`, `mining.notify`, `mining.submit`).
- `internal/pow`: Double SHA-256, compact `nBits` target math, Stratum V1 `prevhash` word-swapping, BIP34 coinbase height encoding, SegWit coinbase construction, and OXCoin Bech32 (`oxc`/`toxc`/`roxc`) decoding.

## Stratum V1 Security Limitations

Stratum V1 is implemented for Phase 2 baseline compatibility and regtest verification, but carries well-known protocol limitations that **must not** be exposed unencrypted on public networks:

1. **Cleartext Transport:** Stratum V1 runs over unencrypted TCP JSON-RPC. Job templates, worker names, and submitted shares can be passively observed or actively tampered with (MITM hash-jacking / share-stealing) unless wrapped in TLS (`stratum+ssl://`) or an authenticated tunnel.
2. **Pool-Controlled Block Templates:** In Stratum V1, the pool constructs the coinbase transaction and dictates the transaction set. Miners cannot independently select transactions without protocol extensions.
3. **Verbose JSON Framing:** Textual JSON line framing adds bandwidth and parsing overhead compared to binary framing.

## Stratum V2 Roadmap (Phase 3+)

To eliminate Stratum V1's cleartext and centralization weaknesses, OXCoin's Phase 3+ mining roadmap targets **Stratum V2**:

- **Noise Protocol Encryption & Authentication:** End-to-end AEAD encryption (`Noise_NX` / `Noise_XK`) with cryptographic server authentication, preventing MITM share hijacking.
- **Binary Wire Protocol:** Compact binary framing replacing JSON-RPC for lower latency and reduced bandwidth.
- **Job Declaration Protocol (JDP) & Template Distribution:** Allow miners to run their own `oxcoind` node and propose their own transaction sets (decentralizing block construction) while still participating in pool PPLNS accounting.
- **Header-Only / Hashrate Splitting:** Native support for `extranonce` / channel multiplexing without gateway bottlenecks.

