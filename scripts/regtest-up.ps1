$ErrorActionPreference = "Stop"
Write-Host "Starting OXCoin 3-node isolated regtest cluster..."
docker compose -f infrastructure/docker/docker-compose.regtest.yml up -d
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
docker compose -f infrastructure/docker/docker-compose.regtest.yml ps

