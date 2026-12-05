param(
    [switch]$PurgeData
)
$ErrorActionPreference = "Stop"

Write-Host "Stopping OXCoin 3-node regtest cluster..."
if ($PurgeData) {
    Write-Warning "Purging regtest Docker volumes as explicitly requested (-PurgeData)."
    docker compose -f infrastructure/docker/docker-compose.regtest.yml down -v
} else {
    docker compose -f infrastructure/docker/docker-compose.regtest.yml down
}

