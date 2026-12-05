# OXCoin (OXC) — Blockchain Ecosystem & Cryptocurrency Infrastructure

OXCoin (OXC), OX Systems bünyesinde geliştirilen; Bitcoin Core'un (`v32.1`) kanıtlanmış mimarisini temel alan, bağımsız, merkeziyetsiz, açık kaynaklı, Proof-of-Work (Double SHA-256) tabanlı bir Layer 1 kripto para ekosistemidir.

> **Mevcut Durum:** Phase 0 (Mimari & Araştırma) tamamlanıyor, Phase 1 (İzole Regtest Blockchain Core) geliştirme aşamasında. Mainnet henüz başlatılmamıştır; regtest coinlerinin mainnet değeri yoktur.

## Temel İlkeler

- **Security First & Defense in Depth:** Kritik kriptografik ve konsensüs mekanizmaları doğrulanmış açık kaynak kod (Bitcoin Core `v32.1`, `libsecp256k1`) üzerine kuruludur.
- **Minimal, Denetlenebilir Patch Stratejisi:** Upstream güvenlik güncellemelerini alabilmek için Bitcoin Core üzerinde yalnızca ağ kimliği ve konsensüs parametreleri düzeyinde minimal, belgelenmiş değişiklikler yapılır.
- **Sıfır Sahte Veri:** Sahte bakiye, sahte işlem, yapay madencilik sonucu veya çalışmayan kontrol kullanılmaz.
- **Bağımsız Ağ Kimliği:** Bitcoin mainnet/testnet/regtest ağlarıyla karışmayacak özgün magic bytes, portlar, adres önekleri, Bech32 HRP (`oxc` / `toxc` / `roxc`), genesis blok ve chainparams kullanılır.

## Monorepo Yapısı

| Dizin | Amaç |
|---|---|
| `blockchain-core/` | Bitcoin Core `v32.1` tabanlı OXCoin Core C++ düğümü ve konsensüs motoru |
| `node-agent/` | mTLS tabanlı hafif node yönetim ajanı (Go/Rust) |
| `mining-pool/` | PPLNS tabanlı kendi madencilik havuzu motoru |
| `mining-gateway/` | Stratum V1/V2 madencilik ağ geçidi |
| `merged-mining/` | AuxPoW (Merged Mining) araştırma ve entegrasyon modülü |
| `wallet-core/` | Non-custodial descriptor & PSBT cüzdan çekirdeği |
| `wallet-desktop/` | Masaüstü cüzdan uygulaması |
| `wallet-web/` | Web cüzdan arayüzü (güvenlik denetimi öncesi gerçek varlık kapalı) |
| `explorer/` | Kendi node altyapısına bağlı blok gezgini |
| `indexer/` | Reorg-uyumlu blockchain indeksleyici |
| `public-api/` | Hız sınırlı, doğrulanmış açık REST/WS API |
| `admin-api/` | İzole yönetim API'si (konsensüs dışı operasyonlar) |
| `public-website/` | Kurumsal web sitesi |
| `customer-dashboard/` | Kullanıcı paneli |
| `mining-dashboard/` | Madenci istatistik ve cihaz paneli |
| `admin-dashboard/` | Super Admin operasyon paneli |
| `developer-sdk/` | OpenAPI şemaları ve geliştirici SDK'ları |
| `infrastructure/` | Docker, Docker Compose, IaC ve izleme yapılandırmaları |
| `scripts/` | Genesis üretici, doğrulama ve geliştirme betikleri |
| `tests/` | Unified Test Center ve entegrasyon/regresyon testleri |
| `security/` | Tehdit modelleri, upstream pin ve güvenlik politikaları |
| `documentation/` | Mimari, konsensüs, tokenomics, kurulum ve whitepaper dokümanları |
| `releases/` | İmzalı sürüm manifestleri ve SHA-256 doğrulama kayıtları |

