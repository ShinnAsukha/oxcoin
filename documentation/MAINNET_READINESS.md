# OXCoin (OXC) Mainnet Readiness Checklist & Release Gates

Bu belge, OXCoin'in `REGTEST_ONLY_NOT_MAINNET` durumundan **Testnet** ve **Mainnet** aşamalarına geçişi için zorunlu teknik ve güvenlik kapılarını tanımlar.

## Otomatik Doğrulanmış Teknik Kapılar (Phase 1–10)
1. **Upstream Pin & Minimal Patch:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`) ve izole ağ kimliği yaması (`0001-oxcoin-v32.1-network-identity.patch`).
2. **Ağ İzolasyonu:** `oxc` / `toxc` / `roxc` Bech32 HRP, `OXCM` / `OXCT` / `OXCR` magic bytes, `bc1` / `tb1` / `bcrt1` reddi.
3. **Tokenomics Değişmezleri:** `50 OXC` başlangıç ödülü, `210,000` halving, `100` blok coinbase maturity, `0` premine/dev-tax/admin-mint.
4. **Çekirdek Ekosistem Modülleri:** `wallet-core`, `wallet-desktop`, `indexer` (reorg rollback), `public-api` (rate limit), `node-agent` (mTLS), `admin-api` (Bearer token, sıfır custody), `mining-gateway` (Stratum V1), `mining-pool` (PPLNS), `merged-mining` (AuxPoW).
5. **Altyapı & DR:** 3-node Docker regtest ağı, Testnet Compose şablonu, Prometheus metrikleri, UTXO set hash doğrulaması.

## Mainnet Öncesi Zorunlu Harici Kapılar (`PENDING_EXTERNAL_GATE`)
- [ ] **Bağımsız Üçüncü Taraf Güvenlik Denetimi** (C++ chainparams yaması, `wallet-core`, `mining-pool`, `public-api`).
- [ ] **Mainnet DAA Nihai Kararı** (`Bitcoin-2016` vs `ASERT-2day`, `documentation/DAA_ANALYSIS.md`).
- [ ] **Public Testnet Süreci** (En az 3 bağımsız topluluk node'u + DNS seed'ler ile kesintisiz testnet çalışması).
- [ ] **Mainnet Genesis Töreni** (Açık, doğrulanabilir zaman damgalı genesis bloğu üretimi).

