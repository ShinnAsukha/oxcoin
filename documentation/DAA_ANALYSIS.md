# OXCoin Mainnet DAA Analizi (Bitcoin-2016 vs ASERT)

Bu belge `scripts/daa_sim.py` ile çalıştırılan gerçek simülasyon çıktısını özetler.

## Senaryo: `10x_spike_then_95pct_drop`
- İlk 2.016 blok boyunca ağa `10.0x` hashrate girer, ardından ani bir düşüşle `500` blok boyunca hashrate `0.5x` seviyesine iner.
- İdeal toplam süre (`2516` blok × `600s`): **17.47 gün**.

| Algoritma | Toplam Gün | Maksimum Blok Süresi (dk) | Son Zorluk (`final_difficulty`) |
|---|---|---|---|
| **Bitcoin-2016** | `29.18` | `80.0` | `4.0` (2016-blok penceresi nedeniyle sıkışmış) |
| **ASERT-2day** | `18.51` | `186.9` | `0.6972` (yeni hashrate'e hızla yakınsar) |

## Sonuç
- **Regtest (Phase 1–6):** `fPowNoRetargeting = true` ile Bitcoin Core `v32.1` yerleşik regtest davranışı korunur.
- **Mainnet Öncesi Karar:** Düşük başlangıç hashrate'ine sahip bir ağda `Bitcoin-2016` zorluk uçurumu ("difficulty cliff") riski taşır; `ASERT` bu riski matematiksel olarak azaltır. Mainnet öncesi bağımsız güvenlik denetimiyle birlikte karara bağlanacaktır.

