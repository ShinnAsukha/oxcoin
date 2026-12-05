param(
    [string]$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
)

$ErrorActionPreference = "Stop"
$BinDir = Join-Path $RootDir "bin"
New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

$targets = @(
    @{ Mod = "wallet-core";     Pkg = "./cmd/oxc-wallet";     Out = "oxc-wallet.exe" },
    @{ Mod = "wallet-desktop";  Pkg = "./cmd/wallet-desktop"; Out = "oxc-wallet-desktop.exe" },
    @{ Mod = "indexer";         Pkg = "./cmd/indexer";        Out = "oxc-indexer.exe" },
    @{ Mod = "public-api";      Pkg = "./cmd/public-api";     Out = "oxc-public-api.exe" },
    @{ Mod = "node-agent";      Pkg = "./cmd/node-agent";     Out = "oxc-node-agent.exe" },
    @{ Mod = "admin-api";       Pkg = "./cmd/admin-api";      Out = "oxc-admin-api.exe" },
    @{ Mod = "mining-gateway";  Pkg = "./cmd/gateway";        Out = "oxc-mining-gateway.exe" },
    @{ Mod = "mining-gateway";  Pkg = "./cmd/miner";          Out = "oxc-dev-miner.exe" },
    @{ Mod = "mining-pool";     Pkg = "./cmd/pool";           Out = "oxc-mining-pool.exe" }
)

foreach ($t in $targets) {
    $modPath = Join-Path $RootDir $t.Mod
    $outPath = Join-Path $BinDir $t.Out
    Write-Host "Building $($t.Out) from $($t.Mod)..."
    Push-Location $modPath
    try {
        & go build -o $outPath $t.Pkg
        if ($LASTEXITCODE -ne 0) {
            throw "go build failed for $($t.Out)"
        }
    } finally {
        Pop-Location
    }
}

Write-Host "All $($targets.Count) OXCoin binaries built successfully in $BinDir"

