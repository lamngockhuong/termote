<#
.SYNOPSIS
    Termote CLI shim for a git checkout on Windows.
.DESCRIPTION
    Builds server\termote-dev.exe (with the PWA embedded) when its sources
    changed, then runs it with the same arguments. Installed releases run
    termote.exe directly.
.EXAMPLE
    .\scripts\termote.ps1                     # Interactive menu
    .\scripts\termote.ps1 install native --lan
    .\scripts\termote.ps1 help                # All commands and options
#>

$ProjectDir = Split-Path -Parent $PSScriptRoot
$env:TERMOTE_PROJECT_DIR = $ProjectDir

function Stop-WithError([string]$Message) {
    Write-Host "[ERROR] $Message" -ForegroundColor Red
    exit 1
}

$api = Join-Path $ProjectDir 'server'
$pwa = Join-Path $ProjectDir 'pwa'
$pwaIndex = Join-Path $pwa 'dist\index.html'
$bin = Join-Path $api 'termote-dev.exe'
if (-not (Test-Path (Join-Path $api 'go.mod'))) {
    Stop-WithError "not a Termote checkout ($api\go.mod missing); installed releases run 'termote' directly"
}

# Build the PWA once; later changes are rebuilt with: pnpm --filter termote build
if ((Test-Path (Join-Path $pwa 'package.json')) -and -not (Test-Path $pwaIndex)) {
    if (Get-Command pnpm -ErrorAction SilentlyContinue) {
        Write-Host "[INFO] Building the PWA..." -ForegroundColor Green
        Push-Location $ProjectDir
        try {
            & pnpm install --frozen-lockfile --filter termote...
            if ($LASTEXITCODE -eq 0) { & pnpm --filter termote build }
        } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { Stop-WithError "PWA build failed" }
    } else {
        Write-Host "[WARN] pnpm not found; the server will show a placeholder page instead of the app" -ForegroundColor Yellow
    }
}

# Rebuild when a Go source or the PWA build (any top file: sw.js is written
# last) is newer than the binary, which is dated when its build started.
function Test-Stale {
    if (-not (Test-Path $bin)) { return $true }
    $built = (Get-Item $bin).LastWriteTime
    $sources = @(Get-ChildItem $api, (Join-Path $api 'webui') -File |
        Where-Object { $_.Extension -eq '.go' -or $_.Name -in @('go.mod', 'go.sum') })
    if (Test-Path $pwaIndex) { $sources += Get-ChildItem (Split-Path $pwaIndex) -File }
    [bool]($sources | Where-Object { $_.LastWriteTime -gt $built } | Select-Object -First 1)
}
# One build at a time (races over webui\dist and the binary all fail); the
# others wait, then run it. Windows releases the mutex of a killed build.
$mutex = $null
if (Test-Stale) {
    $key = [BitConverter]::ToString([Security.Cryptography.SHA256]::Create().ComputeHash([Text.Encoding]::UTF8.GetBytes($api.ToLowerInvariant()))) -replace '-'
    $mutex = [Threading.Mutex]::new($false, "Local\termote-dev-build-$key")
    $owned = $true
    try { $owned = $mutex.WaitOne([TimeSpan]::FromMinutes(5)) } catch [Threading.AbandonedMutexException] { }
    if (-not $owned) {
        $mutex.Dispose()
        Stop-WithError "another build of Termote has run for 5 minutes; try again once it ends"
    }
}
try {
    if ($mutex -and (Test-Stale)) {
        if (Get-Command go -ErrorAction SilentlyContinue) {
            Write-Host "[INFO] Building Termote..." -ForegroundColor Green
            $started = Get-Date
            if (Test-Path $pwaIndex) {
                $embed = Join-Path $api 'webui\dist'
                New-Item -ItemType Directory -Path $embed -Force | Out-Null
                Get-ChildItem $embed -Force | Where-Object { $_.Name -ne '.gitkeep' } | Remove-Item -Recurse -Force
                Copy-Item (Join-Path $pwa 'dist\*') $embed -Recurse -Force
            }
            Push-Location $api
            $env:CGO_ENABLED = '0'
            try { & go build -ldflags="-s -w" -o termote-dev.exe . } finally { Pop-Location }
            if ($LASTEXITCODE -ne 0) { Stop-WithError "Build failed" }
            (Get-Item $bin).LastWriteTime = $started
        } elseif (Test-Path $bin) {
            Write-Host "[WARN] Go not found; running the existing (older) Termote build" -ForegroundColor Yellow
        } else {
            Stop-WithError "Go is required to build Termote in a checkout: https://go.dev/dl/"
        }
    }
} finally {
    # Also on Stop-WithError's exit: a session left open never abandons it.
    if ($mutex) { $mutex.ReleaseMutex(); $mutex.Dispose() }
}

$goArgs = @($args)
# A blocked binary (Defender, AppLocker) raises no exit code; never report success.
$global:LASTEXITCODE = $null
try { & $bin @goArgs } catch { Stop-WithError "Cannot run ${bin}: $_" }
if ($null -eq $LASTEXITCODE) { Stop-WithError "Cannot run $bin" }
exit $LASTEXITCODE
