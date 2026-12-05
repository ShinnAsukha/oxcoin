# OXCoin Disaster Recovery & Rollback Procedures

> **Önemli Ayrım:** Uygulama/sürüm geri alma (rollback) prosedürü, blockchain konsensüsü veya onaylanmış on-chain işlem geçmişini geri almak değildir. Konsensüs değişiklikleri ayrı aktivasyon ve güvenlik prosedürlerine tabidir.

## 1. Phase 1 Regtest / Docker Rollback
Bir yapı veya yama hatası durumunda:
1. Regtest kümesini durdur (veriyi koruyarak):
   ```powershell
   ./scripts/regtest-down.ps1
   ```
2. `blockchain-core/` içindeki yamayı geri al veya önceki etiketli Docker imajına (`oxcoin/core:<previous-tag>`) dön:
   ```powershell
   git -C blockchain-core checkout v32.1
   ```
3. Yalnızca temiz test verisi gerekiyorsa ve operatör açıkça onayladıysa `-PurgeData` ile volume'leri temizle.

