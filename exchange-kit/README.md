# OXCoin Exchange Integration Kit (Default Mode: Testnet)

Referans borsa entegrasyon paketi (`exchange-kit/`):
- **Deposit Tracker (`pkg/deposit`):** `txid:vout` benzersizliği, dust koruması, onay eşiği (`minConfirmations`) ve reorg sonrası otomatik geri alma (`HandleReorg`).
- **Withdrawal Planner (`pkg/withdrawal`):** `RequestID` idempotency, imzasız BIP174 PSBT hazırlama (private key içermez) ve ağ izolasyonu (`toxc1` / `oxc1`).
- **Node Gereksinimi:** Borsalar kendi tam doğrulamalı (`-txindex=1`, loopback RPC) OXCoin node'larını çalıştırmalıdır.

