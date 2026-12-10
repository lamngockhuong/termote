# Builds the desktop app's unsigned Microsoft Store bundle from a release's two
# Windows zips (amd64 and arm64), so the Store gets exactly the exe the direct
# downloads carry:
#
#   termote-desktop-<v>-windows.msixbundle   (+ .sha256)
#
#   package-desktop-msix.ps1 -Version <v> -Zips <amd64.zip>,<arm64.zip>
#     -IdentityName <name> -Publisher <CN=...> -PublisherDisplayName <name>
#     -Out <dir> [-AllowPrerelease]
#
# The identity comes from the Partner Center reservation (repository
# variables, through the environment). -AllowPrerelease (CI's pull request
# check only) takes X.Y.Z-pre as X.Y.Z.0 and the placeholder publisher
# CN=Termote Dev. The Store signs what it distributes: nothing is signed here.
# Runs on Windows with the Windows SDK's makeappx.exe; writes nothing to -Out
# until the bundle passed every check.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Version,
    [Parameter(Mandatory)][string[]]$Zips,
    [Parameter(Mandatory)][string]$IdentityName,
    [Parameter(Mandatory)][string]$Publisher,
    [Parameter(Mandatory)][string]$PublisherDisplayName,
    [Parameter(Mandatory)][string]$Out,
    [switch]$AllowPrerelease
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem

function Fail([string]$Message) { throw "package-desktop-msix: $Message" }

# PE machine type of each arch, and its MSIX name.
$Arches = [ordered]@{
    amd64 = @{ Msix = 'x64'; Machine = 0x8664 }
    arm64 = @{ Msix = 'arm64'; Machine = 0xAA64 }
}

if ($Version -match '^(\d+)\.(\d+)\.(\d+)$') {
    $base = $Version
} elseif ($AllowPrerelease -and $Version -match '^(\d+)\.(\d+)\.(\d+)-[0-9A-Za-z.-]+$') {
    $base = "$($Matches[1]).$($Matches[2]).$($Matches[3])"
} else {
    Fail "version '$Version' is not X.Y.Z (a pre-release needs -AllowPrerelease)"
}
foreach ($part in $base.Split('.')) { if ([int]$part -gt 65535) { Fail "version part $part is over 65535" } }
$PkgVersion = "$base.0"

if ($IdentityName -notmatch '^[A-Za-z0-9.-]{3,50}$') { Fail 'the identity name is not 3 to 50 letters, digits, dots or dashes' }
if ($Publisher -notmatch '^CN=[A-Za-z0-9 .,=-]+$') { Fail 'the publisher is not CN=... of letters, digits, spaces, dots, commas, = or -' }
if ($PublisherDisplayName -notmatch '^[A-Za-z0-9][A-Za-z0-9 .-]{0,255}$') { Fail 'the publisher display name is not plain words' }
if ($Publisher -eq 'CN=Termote Dev' -and -not $AllowPrerelease) { Fail 'the placeholder publisher CN=Termote Dev is for pull request checks only' }

function Find-MakeAppx {
    $kits = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
    if (Test-Path -LiteralPath $kits) {
        $dirs = Get-ChildItem -LiteralPath $kits -Directory | Where-Object { $_.Name -match '^10\.\d+\.\d+\.\d+$' } |
            Sort-Object { [version]$_.Name } -Descending
        foreach ($d in $dirs) {
            $p = Join-Path $d.FullName 'x64\makeappx.exe'
            if (Test-Path -LiteralPath $p) { return @{ Path = $p; Sdk = $d.Name } }
        }
    }
    Fail 'makeappx.exe not found under the Windows SDK (Windows Kits\10\bin\<version>\x64)'
}

function Invoke-MakeAppx([string[]]$ArgList) {
    $output = & $MakeAppx.Path @ArgList 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { Fail "makeappx $($ArgList[0]) failed ($LASTEXITCODE):`n$output" }
}

function Expand-Entry([string]$Zip, [string]$Entry, [string]$Dst) {
    $z = [IO.Compression.ZipFile]::OpenRead($Zip)
    try {
        $e = @($z.Entries | Where-Object { $_.FullName -ceq $Entry })
        if ($e.Count -ne 1) { Fail "$Zip holds no single $Entry" }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($e[0], $Dst, $false)
    } finally { $z.Dispose() }
}

function Get-PeMachine([string]$Path) {
    $b = [IO.File]::ReadAllBytes($Path)
    $pe = [BitConverter]::ToInt32($b, 0x3C)
    if ($b.Length -lt $pe + 6 -or [Text.Encoding]::ASCII.GetString($b, $pe, 4) -ne "PE`0`0") { return -1 }
    return [BitConverter]::ToUInt16($b, $pe + 4)
}

function Get-Sha256([string]$Path) { return (Get-FileHash -Algorithm SHA256 -LiteralPath $Path).Hash.ToLowerInvariant() }

$MakeAppx = Find-MakeAppx
$Root = Split-Path -Parent $PSScriptRoot
$MsixDir = Join-Path $Root 'desktop\build\windows\msix'
$Template = [IO.File]::ReadAllText((Join-Path $MsixDir 'AppxManifest.xml.in'))
$BundleName = "termote-desktop-$Version-windows.msixbundle"

$Work = Join-Path ([IO.Path]::GetTempPath()) ('termote-msix-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $Work | Out-Null
try {
    # One zip per arch, each named as the release names it.
    $byArch = @{}
    foreach ($zip in $Zips) {
        $full = (Resolve-Path -LiteralPath $zip).Path
        $arch = $null
        foreach ($a in $Arches.Keys) { if ((Split-Path -Leaf $full) -ceq "termote-desktop-$Version-windows-$a.zip") { $arch = $a } }
        if (-not $arch) { Fail "$zip is not termote-desktop-$Version-windows-<amd64|arm64>.zip" }
        if ($byArch.ContainsKey($arch)) { Fail "two zips for $arch" }
        $byArch[$arch] = $full
    }
    foreach ($a in $Arches.Keys) { if (-not $byArch.ContainsKey($a)) { Fail "no zip for $a" } }

    $packs = Join-Path $Work 'packages'
    New-Item -ItemType Directory -Path $packs | Out-Null
    $exeHash = @{}
    foreach ($a in $Arches.Keys) {
        $layout = Join-Path $Work "layout-$a"
        New-Item -ItemType Directory -Path $layout | Out-Null
        $exe = Join-Path $layout 'termote-desktop.exe'
        $prefix = "termote-desktop-$Version-windows-$a/"
        Expand-Entry $byArch[$a] ($prefix + 'termote-desktop.exe') $exe
        Expand-Entry $byArch[$a] ($prefix + 'LICENSE') (Join-Path $layout 'LICENSE')
        if (-not [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe)).Contains("termote-desktop-version=$Version")) {
            Fail "the $a exe carries no termote-desktop-version=$Version"
        }
        if ((Get-PeMachine $exe) -ne $Arches[$a].Machine) { Fail "the $a exe is not built for $a" }
        $exeHash[$a] = Get-Sha256 $exe
        Copy-Item -Recurse -LiteralPath (Join-Path $MsixDir 'Assets') -Destination $layout
        $manifest = $Template.Replace('@IDENTITY_NAME@', $IdentityName).Replace('@PUBLISHER@', $Publisher).
            Replace('@PUBLISHER_DISPLAY_NAME@', $PublisherDisplayName).Replace('@VERSION@', $PkgVersion).
            Replace('@ARCH@', $Arches[$a].Msix).Replace('@MAX_VERSION_TESTED@', $MakeAppx.Sdk)
        if ($manifest -match '@[A-Z_]+@') { Fail "the manifest keeps the token $($Matches[0])" }
        [IO.File]::WriteAllText((Join-Path $layout 'AppxManifest.xml'), $manifest, (New-Object Text.UTF8Encoding $false))
        Invoke-MakeAppx @('pack', '/o', '/h', 'SHA256', '/d', $layout, '/p', (Join-Path $packs "termote-desktop-$a.msix"))
    }
    $bundle = Join-Path $Work $BundleName
    Invoke-MakeAppx @('bundle', '/o', '/bv', $PkgVersion, '/d', $packs, '/p', $bundle)

    # Self-check: the bundle holds both packages, each with the expected
    # identity and the zip's exe byte for byte.
    $unb = Join-Path $Work 'unbundled'
    Invoke-MakeAppx @('unbundle', '/o', '/p', $bundle, '/d', $unb)
    $inner = @(Get-ChildItem -LiteralPath $unb -Filter '*.msix')
    if ($inner.Count -ne $Arches.Count) { Fail "the bundle holds $($inner.Count) packages, not $($Arches.Count)" }
    foreach ($a in $Arches.Keys) {
        $pkg = @($inner | Where-Object { $_.Name -ceq "termote-desktop-$a.msix" })
        if ($pkg.Count -ne 1) { Fail "the bundle holds no termote-desktop-$a.msix" }
        $unp = Join-Path $Work "unpacked-$a"
        Invoke-MakeAppx @('unpack', '/o', '/p', $pkg[0].FullName, '/d', $unp)
        [xml]$m = [IO.File]::ReadAllText((Join-Path $unp 'AppxManifest.xml'))
        $id = $m.Package.Identity
        if ($id.Name -cne $IdentityName -or $id.Publisher -cne $Publisher -or $id.Version -cne $PkgVersion -or
            $id.ProcessorArchitecture -cne $Arches[$a].Msix -or $m.Package.Properties.PublisherDisplayName -cne $PublisherDisplayName) {
            Fail "the $a package's identity is not the expected one"
        }
        if ((Get-Sha256 (Join-Path $unp 'termote-desktop.exe')) -ne $exeHash[$a]) { Fail "the $a package's exe is not the zip's" }
    }

    New-Item -ItemType Directory -Path $Out -Force | Out-Null
    $dst = Join-Path $Out $BundleName
    Copy-Item -LiteralPath $bundle -Destination $dst -Force
    $sum = "$(Get-Sha256 $dst)  $BundleName"
    [IO.File]::WriteAllText("$dst.sha256", "$sum`n", (New-Object Text.UTF8Encoding $false))
    Write-Host "package-desktop-msix: $sum"
    foreach ($a in $Arches.Keys) { Write-Host "  $a exe sha256 $($exeHash[$a])" }
} finally {
    Remove-Item -LiteralPath $Work -Recurse -Force -ErrorAction SilentlyContinue
}
