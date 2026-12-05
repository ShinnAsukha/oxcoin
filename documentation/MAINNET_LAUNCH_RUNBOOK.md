# OXCoin (OXC) Mainnet Launch Runbook

> **Ön Koşul:** Mainnet başlatılmadan önce [MAINNET_READINESS.md](MAINNET_READINESS.md) içindeki bağımsız güvenlik denetimi ve public testnet süreci tamamlanmış olmalıdır.

## 1. Teknik Parametreler (Doğrulanmış — `releases/genesis-parameters.json`)
- **Genesis Hash:** `00000204e7100e35a3e8c80471c808e1fe1c9b40588459b95d6ba2ea938167bc`
- **Merkle Root:** `c2d74ace553d235eb17dd35035b2bf92dbb6c4b965bd456ede8b60e74b239b13`
- **P2P Port:** `19333` | **RPC Port (Loopback Only):** `127.0.0.1:19332` | **Bech32 HRP:** `oxc1...`

## 2. Mainnet Payout Adresi & mTLS Sertifikalarının Üretimi
```powershell
# 1. Offline / donanım ortamında Mainnet payout adresi (oxc1...) üretin:
E:\OXC\OXCoin\bin\oxc-wallet.exe derive -network mainnet -index 0

# 2. Node Agent için mTLS sertifikalarını üretin:
cd E:\OXC\OXCoin\wallet-core
go run ..\scripts\gen_mtls.go -out ..\infrastructure\certs
```

## 3. Ortam Değişkenleri (`.env` — Asla Git'e Commit Etmeyin)
```env
OXC_MAINNET_RPC_USER=oxc_prod_rpc
OXC_MAINNET_RPC_PASS=<strong-random-64-char-secret>
OXC_POOL_PAYOUT_ADDR=oxc1...
OXC_ADMIN_TOKEN=<strong-random-64-char-token>
```

## 4. Mainnet Yığınını Başlatma
```powershell
docker compose -f E:\OXC\OXCoin\infrastructure\docker\docker-compose.mainnet.yml up -d
```

## 5. Açılış Sonrası Doğrulama
- `curl http://127.0.0.1:19410/api/v1/chain/info` -> `"network": "mainnet"`
- `python E:\OXC\OXCoin\scripts\verify_genesis_params.py` -> `"status": "PASS"`
- `python E:\OXC\OXCoin\scripts\security_audit.py` -> `"status": "PASS"`

