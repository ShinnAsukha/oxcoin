# OXCoin DDoS & Edge Protection Architecture (Phase 13)

- **Layered Defense:** Public Edge / Reverse Proxy (TLS termination, connection/SYN limits) -> `public-api` (bounded 10k-bucket per-IP token limiter, request size limits, read/write timeouts) -> `indexer` (local snapshot & UTXO cache, preventing direct expensive RPC amplification) -> `oxcoind` (loopback-only RPC `127.0.0.1:19332`).
- **Scope Boundary:** Application-layer protections mitigate request floods and OOM exhaustion, but cannot absorb volumetric upstream bandwidth saturation alone; hosting-level scrubbing is required for public mainnet deployment.

