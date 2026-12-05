# OXCoin Security & Threat Model (Baseline)

## 1. Kapsam ve Güvenlik Sınırları

Sistem birbirinden izole 5 güvenlik sınırına ayrılır:
1. **Blockchain Core (`oxcoind`):** Konsensüs, P2P, UTXO, Mempool, Script doğrulama.
2. **Wallet Core:** Non-custodial anahtar yönetimi, PSBT imzalama. Özel anahtarlar ve seed phrase asla API/sunucu/log/localStorage'a çıkmaz.
3. **Mining Gateway & Pool:** Stratum V1 (şifresiz — yalnızca izole/güvenli ağlarda veya TLS tüneli ile) ve Stratum V2 (şifreli taşıma). Havuz ödeme anahtarları API sunucusundan izole tutulur.
4. **Public API & Explorer Indexer:** Salt okunur blockchain verisi ve imzalı ham işlem yayını (`sendrawtransaction`). Yönetim RPC'lerine ve cüzdan RPC'lerine erişim kapalıdır.
5. **Node Agent & Admin Platform:** mTLS + TLS 1.3 + izinli komut listesi (allowlist). Konsensüs kurallarını değiştirme veya coin basma yetkisi yoktur.

## 2. Kritik Tehditler ve Azaltma Stratejileri

| Tehdit | Etki | Azaltma (Mitigation) |
|---|---|---|
| **Cross-Network Replay / Yanlış Ağ Bağlantısı** | BTC ve OXC işlemlerinin veya node'ların karışması | Benzersiz magic bytes (`OXCM`/`OXCT`/`OXCR`), benzersiz portlar (`19333`/`29333`/`29444`), benzersiz Bech32 HRP (`oxc`/`toxc`/`roxc`), özgün genesis hash. |
| **Enflasyon / Integer Overflow** | Konsensüs dışı coin üretimi | Bitcoin Core `CAmount` (`int64_t`) + `MoneyRange()` + `GetBlockSubsidy()` sağa bit kaydırma ve `halvings >= 64` koruması korunur; otomatik birim testleriyle doğrulanır. |
| **Düşük Hash Gücü / %51 & Time Warp** | Reorg, çift harcama, blok üretiminin durması | İlk dönem yüksek onay sayısı önerisi, reorg derinliği izleme, mainnet öncesi ASERT vs 2016-blok DAA simülasyonu ve denetimi. |
| **Bitcoin Checkpoint / AssumeValid Sızıntısı** | Geçersiz zincir kabulü veya senkronizasyon hatası | Bitcoin'e ait tüm `checkpointData`, `defaultAssumeValid`, `nMinimumChainWork`, `assumeutxo` ve `vSeeds` verileri temizlenir. |
| **Upstream Güvenlik Açığı** | Bilinen CVE'lere maruz kalma | Bitcoin Core `v32.1` etiketine sabitlenme ve minimal patch stratejisi ile upstream güvenlik yamalarının kolayca port edilmesi. |

