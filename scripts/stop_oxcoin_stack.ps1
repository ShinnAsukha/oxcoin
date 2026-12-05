$ErrorActionPreference = "SilentlyContinue"
$names = @(
    "oxc-dev-miner",
    "oxc-mining-gateway",
    "oxc-mining-pool",
    "oxc-wallet-desktop",
    "oxc-node-agent",
    "oxc-public-api",
    "oxc-admin-api",
    "oxc-indexer"
)
foreach ($n in $names) {
    Get-Process -Name $n | Stop-Process -Force
}
Write-Host "Stopped OXCoin local service processes."

