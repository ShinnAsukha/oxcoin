# OXCoin Phase 0 — Teknik Mimari, Bağımlılıklar, Riskler ve Kabul Kriterleri

**Durum:** Phase 0 Tamamlandı (Phase 1'e geçiş için onaylı temel)  
**Tarih:** 2026-12-05  
**Upstream Temeli:** Bitcoin Core `v32.1` (Commit: `f0de87f040621468b956f01f526a43a010310501`)

---

## 1. Sistem ve Çekirdek Mimari

OXCoin, sıfırdan yazılmış deneysel bir blockchain yerine Bitcoin Core `v32.1` C++ kod tabanı üzerine inşa edilen bağımsız bir Layer 1 Proof-of-Work ağıdır.

- **Konsensüs & Kriptografi:** Double SHA-256 PoW, UTXO modeli, Merkle Tree, Chainwork tabanlı zincir seçimi, SegWit (BIP141/143/144), Taproot & Schnorr (BIP340/341/342), ECDSA (`libsecp256k1`), Timelocks (BIP65/68/112), RBF (BIP125), CPFP, PSBT (BIP174/370), Compact Block Relay (BIP152), Encrypted P2P Transport (BIP324).
- **Minimal Patch Stratejisi:** Bitcoin Core üzerinde yalnızca OXCoin ağ kimliği (`CChainParams` / `kernel/chainparams.cpp`), genesis blok, portlar, magic bytes, adres önekleri (`base58Prefixes`, `bech32_hrp`), URI/brand sabitleri ve Bitcoin'e ait checkpoint/`AssumeValid`/`AssumeUTXO`/`minimumChainWork`/seed verilerinin temizlenmesi için izole yamalar uygulanır. Güvenlik doğrulama yollarına dokunulmaz.

---

## 2. Ağ Kimliği ve İzolasyon Parametreleri

Bitcoin ağlarıyla (mainnet/testnet3/testnet4/signet/regtest) herhangi bir çakışma veya yanlış bağlantı oluşmaması için tüm ağ tanımlayıcıları ayrıştırılmıştır:

| Parametre | Mainnet | Testnet | Regtest |
|---|---|---|---|
| **Ağ Adı** | `oxcoin` (`main`) | `oxc-testnet` (`test`) | `oxc-regtest` (`regtest`) |
| **Message Start (Magic Bytes)** | `0x4f 0x58 0x43 0x4d` (`OXCM`) | `0x4f 0x58 0x43 0x54` (`OXCT`) | `0x4f 0x58 0x43 0x52` (`OXCR`) |
| **Varsayılan P2P Port** | `19333` | `29333` | `29444` |
| **Varsayılan RPC Port** | `19332` | `29332` | `29443` |
| **Bech32 HRP** | `oxc` | `toxc` | `roxc` |
| **P2PKH Prefix (Base58)** | `55` (`O...` / `P...`) | `115` (`o...`) | `115` (`o...`) |
| **P2SH Prefix (Base58)** | `117` (`p...`) | `196` (`2...`) | `196` (`2...`) |
| **Secret Key (WIF)** | `183` | `243` | `243` |
| **Ext Public Key (`xpub` eq.)** | `0x0488B21E` (veya SLIP-0132 ayrımı) | `0x043587CF` | `0x043587CF` |
| **Data Dir** | `.oxcoin` | `.oxcoin/testnet` | `.oxcoin/regtest` |
| **URI Scheme** | `oxcoin:` | `oxcoin:` | `oxcoin:` |
| **BIP44 Coin Type** | Araştırma/kayıt aşamasında (testnet: `1'`) | `1'` | `1'` |

> **Kritik İzolasyon Kuralı:** Bitcoin'in `AssumeValid`, `AssumeUTXO`, `nMinimumChainWork`, `vSeeds`, `vFixedSeeds` ve `checkpointData` değerleri yeni ağda sıfırlanır/kaldırılır.

---

## 3. Ekonomik Model ve Arz Matematiği (Tokenomics)

- **Para Birimi / Sembol:** OXCoin / `OXC`
- **En Küçük Birim:** `1 OXC = 100.000.000` atomik birim (8 ondalık basamak, `COIN = 100_000_000` `int64_t` tam sayı matematiği, sıfır floating-point).
- **Başlangıç Blok Ödülü:** `50 * COIN`
- **Hedef Blok Süresi:** `600` saniye (10 dakika)
- **Yarılanma (Halving) Aralığı:** `210.000` blok
- **Coinbase Maturity:** `100` blok
- **Premine / ICO / Geliştirici Vergisi / Gizli Tahsis / Admin Mint:** `0` / Devre Dışı
- **Teorik Maksimum Arz:** Bitcoin `GetBlockSubsidy` sağa bit kaydırma (`nSubsidy >>= halvings`, `halvings >= 64` iken `0`) matematiği ile:
  $$\sum_{h=0}^{32} 210000 \times \left\lfloor \frac{50 \times 10^8}{2^h} \right\rfloor = 2.099.999.997.690.000 \text{ atomik birim} \approx 20.999.999,97690000 \text{ OXC}$$
- **Genesis Blok Çıktısı:** Genesis coinbase çıktısı harcanamaz (`Unspendable`) veya UTXO setine eklenmez (Bitcoin Core davranışı korunur); toplam harcanabilir maksimum arzdan 50 OXC düşülür ve explorer/arz API'sinde şeffaf biçimde raporlanır.

---

## 4. Difficulty Adjustment Engine Analizi

- **Bitcoin Varsayılanı:** 2.016 blokta bir (~14 gün) zorluk güncellemesi (`nPowTargetTimespan = 14 * 24 * 60 * 60`, `nPowTargetSpacing = 10 * 60`), her dönemde en fazla 4x artış/azalış sınırı.
- **Yeni/Düşük Hash Güçlü Ağ Riski:** Ağın ilk döneminde büyük bir SHA-256 madencilik gücü kısa süreliğine girip çıkarsa, 2.016 blokluk periyot nedeniyle ağ haftalarca/aylarca blok üretemez hale gelebilir ("difficulty cliff" / "hashrate shock").
- **Phase 1 Kararı (Regtest):** İzole regtest ortamında `fPowNoRetargeting = true` ve `fPowAllowMinDifficultyBlocks = true` ile Bitcoin Core'un yerleşik mekanizması korunur.
- **Mainnet Öncesi Araştırma (Phase 6/7):** Mainnet için **Bitcoin 2.016 blokluk DAA** ile **ASERT (Absolutely Scheduled Exponentially Weighted Moving Target)** simülasyonlarla karşılaştırılacaktır. Doğrulanmamış özel bir DAA kesinlikle yazılmayacaktır.

---

## 5. Bağımlılıklar ve Yerel Kaynak Gereksinimleri

### Yazılım Bağımlılıkları (Doğrulanmış)
- **Git:** `2.55.0` (kurulu)
- **Docker Desktop (WSL2):** Kurulu (C++20 / CMake / Boost / SQLite / libevent derleme ve izole 3+ node regtest ağı için)
- **Python:** `3.11.9` (test runner, genesis hesaplayıcı, Unified Test Center için)
- **Go:** `1.27.4` (Node Agent, Mining Gateway, Public API için)
- **Node.js:** `v24.14.1` (Explorer, Mining Dashboard, Website için)

### Kaynak Gereksinimleri (Yerel Geliştirme)
- **Disk:** En az 30 GB boş alan (Mevcut E: sürücüsü ~680 GB boş)
- **RAM:** Docker Desktop + C++ paralel derleme için en az 8 GB önerilir (düşük RAM durumunda `-j2` / `-j4` sınırı uygulanır)

---

## 6. Hukuki ve Uyumluluk Ayrımı

- Yazılım geliştirme (açık kaynak kod, non-custodial cüzdan, node yazılımı, explorer) ile düzenlemeye tabi faaliyetler (borsa işletimi, fiat geçidi, merkezi saklama/custody, BTC teminatlı varlık ihracı, halka satış) mimari olarak ayrılmıştır.
- `OXBTC` (BTC-backed asset) ve halka satış/borsa modülleri **varsayılan olarak kapalıdır** ve hukuki değerlendirme + bağımsız güvenlik denetimi olmadan etkinleştirilmeyecektir.

---

## 7. Phase 0 & Phase 1 Doğrulanabilir Kabul Kriterleri

1. **Upstream Pin:** Bitcoin Core `v32.1` (`f0de87f040621468b956f01f526a43a010310501`) resmi kaynaktan doğrulanmış ve `security/UPSTREAM_PIN.json` dosyasına kaydedilmiş olmalıdır.
2. **Özgün Genesis & Ağ Kimliği:** `oxcoin` mainnet, testnet ve regtest için benzersiz magic bytes, portlar, Bech32 HRP ve Bitcoin UTXO geçmişinden bağımsız genesis blokları üretilmiş ve doğrulanmış olmalıdır.
3. **Arz Değişmezi (Supply Invariant):** Otomatik testler `GetBlockSubsidy` tam sayı matematiğini ve teorik maksimum arzı (`2099999997690000` atomik birim) doğrulamalıdır.
4. **İzole Regtest Ağı:** Docker içinde derlenen `oxcoind` ve `oxcoin-cli` ile en az 3 bağımsız regtest node'u ayağa kalkmalı, birbirine peer olarak bağlanmalı, blok üretmeli, adres üretmeli, coinbase maturity (100 blok) sonrası gerçek UTXO transferi gerçekleştirmeli ve senkronize olmalıdır.
5. **Temiz Test Raporu:** Unified Test Center (`tests/`) gerçek komut çıktılarıyla JSON + Markdown raporu üretmelidir.

