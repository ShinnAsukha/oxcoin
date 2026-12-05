# OXCoin Local Development & Regtest Installation

## Prerequisites
- Windows 10/11 with Docker Desktop (WSL2 backend, >= 8 GB RAM recommended)
- Git, Python 3.11+

## Build & Start 3-Node Regtest Cluster
```powershell
docker build -f infrastructure/docker/Dockerfile.core -t oxcoin/core:v32.1-oxc1 .
./scripts/regtest-up.ps1
```

## Run Unified Test Center
```powershell
python tests/unified_test_center.py
```

## Stop Cluster
```powershell
# Keep blockchain volumes:
./scripts/regtest-down.ps1

# Purge regtest volumes (destructive):
./scripts/regtest-down.ps1 -PurgeData
```

