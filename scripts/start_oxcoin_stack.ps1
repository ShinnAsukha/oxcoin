param(
    [string]$PayoutAddress = "roxc1qp2q4w7mwesae9rhpsqdnwu0rpcfpwvl6uwyhxv",
    [string]$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path,
    [switch]$StartMiner
)

$ErrorActionPreference = "Stop"
$BinDir = Join-Path $RootDir "bin"
$LogDir = Join-Path $RootDir "logs"
New-Item -ItemType Directory -Force -Path $LogDir | Out-Null

Write-Host "[1/4] Starting 3-node OXCoin Regtest Docker network..."
docker compose -f (Join-Path $RootDir "infrastructure\docker\docker-compose.regtest.yml") up -d | Out-Null

Write-Host "[2/4] Starting OXCoin core services..."
$procs = @(
    @{ Name = "oxc-public-api";     Exe = "oxc-public-api.exe";     Args = @("-network", "regtest", "-listen", "127.0.0.1:19410") },
    @{ Name = "oxc-node-agent";     Exe = "oxc-node-agent.exe";     Args = @("-listen", "127.0.0.1:19420") },
    @{ Name = "oxc-wallet-desktop"; Exe = "oxc-wallet-desktop.exe"; Args = @("-listen", "127.0.0.1:19440") },
    @{ Name = "oxc-mining-pool";    Exe = "oxc-mining-pool.exe";    Args = @("-listen", "127.0.0.1:19350", "-state", (Join-Path $RootDir "data\pool-ledger.json")) },
    @{ Name = "oxc-mining-gateway"; Exe = "oxc-mining-gateway.exe"; Args = @("-listen", "127.0.0.1:3333", "-payout-address", $PayoutAddress, "-pool-url", "http://127.0.0.1:19350") }
)

New-Item -ItemType Directory -Force -Path (Join-Path $RootDir "data") | Out-Null
foreach ($p in $procs) {
    $exePath = Join-Path $BinDir $p.Exe
    if (-not (Test-Path $exePath)) { throw "Missing binary: $exePath. Run scripts\build_all.ps1 first." }
    Start-Process -FilePath $exePath -ArgumentList $p.Args -RedirectStandardOutput (Join-Path $LogDir "$($p.Name).out.log") -RedirectStandardError (Join-Path $LogDir "$($p.Name).err.log") -WindowStyle Hidden
}

if ($StartMiner) {
    Write-Host "[3/4] Starting OXCoin Regtest SHA-256d Dev CPU Miner -> $PayoutAddress..."
    Start-Sleep -Seconds 2
    Start-Process -FilePath (Join-Path $BinDir "oxc-dev-miner.exe") -ArgumentList @("-server", "127.0.0.1:3333", "-worker", "$PayoutAddress.rig1", "-max-shares", "0", "-timeout-sec", "0") -RedirectStandardOutput (Join-Path $LogDir "oxc-dev-miner.out.log") -RedirectStandardError (Join-Path $LogDir "oxc-dev-miner.err.log") -WindowStyle Hidden
}

Write-Host "[4/4] OXCoin stack is running:"
Write-Host "  - Public API:     http://127.0.0.1:19410/api/v1/chain/info"
Write-Host "  - Node Agent:     http://127.0.0.1:19420/healthz"
Write-Host "  - Desktop Wallet: http://127.0.0.1:19440"
Write-Host "  - Mining Pool:    http://127.0.0.1:19350/api/v1/stats"
Write-Host "  - Stratum V1:     127.0.0.1:3333 (payout: $PayoutAddress)"

