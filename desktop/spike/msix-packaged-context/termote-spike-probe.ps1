<#
    termote-spike-probe.ps1: what a process sees from where it runs, inside
    the MSIX package's container (started by Invoke-CommandInDesktopPackage,
    like a child of the packaged app) or outside it. The same report as
    termote-spike-probe.exe, run by the signed system powershell.exe so that
    no ACL, Smart App Control or antivirus stops an unsigned exe.

      powershell -File termote-spike-probe.ps1 -Mode see   -Out <file.json>
      powershell -File termote-spike-probe.ps1 -Mode write -Tag <tag> -Out <file.json>

    It reads only the tiny current.txt, and writes (mode write) only its own
    test files and registry values, which msix-spike.ps1 removes.
#>
param([string]$Mode = 'see', [string]$Tag = '', [string]$Out = '')

$ErrorActionPreference = 'Stop'
if (-not $Out -or ($Mode -eq 'write' -and -not $Tag)) { exit 2 }

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class SpikeSelf {
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern int GetCurrentPackageFullName(ref uint len, StringBuilder name);
    public static int Name(out string name) {
        name = "";
        uint len = 0;
        int rc = GetCurrentPackageFullName(ref len, null);
        if (rc != 122) return rc;
        StringBuilder sb = new StringBuilder((int)len);
        rc = GetCurrentPackageFullName(ref len, sb);
        if (rc == 0) name = sb.ToString();
        return rc;
    }
}
'@

function Get-Listing([string]$Dir) {
    $l = [ordered]@{ path = $Dir; error = ''; entries = @() }
    try {
        $l.entries = @(Get-ChildItem -LiteralPath $Dir -Force -ErrorAction Stop | ForEach-Object {
                [ordered]@{ name = $_.Name; size = $(if ($_.PSIsContainer) { 0 } else { $_.Length }); mod = $_.LastWriteTimeUtc.ToString('o'); dir = [bool]$_.PSIsContainer }
            })
    } catch { $l.error = $_.Exception.Message }
    return $l
}

function Try-Do([scriptblock]$Do) { try { & $Do; return 'ok' } catch { return "error: $($_.Exception.Message)" } }

$appData = $env:APPDATA
$local = $env:LOCALAPPDATA
$roamingProbe = Join-Path $appData 'termote-spike-probe'
$localProbe = Join-Path $local 'termote-spike-probe'
$probeKey = 'HKCU:\Software\TermoteSpikeProbe'

$name = ''
$rc = [SpikeSelf]::Name([ref]$name)
$r = [ordered]@{
    mode                    = $Mode
    tag                     = $Tag
    time                    = (Get-Date).ToUniversalTime().ToString('o')
    packageFullName         = $name
    packageError            = $rc
    exe                     = [Diagnostics.Process]::GetCurrentProcess().MainModule.FileName
    userConfigDir           = $appData
    userCacheDir            = $local
    env                     = [ordered]@{ APPDATA = $appData; LOCALAPPDATA = $local; TEMP = $env:TEMP; USERPROFILE = $env:USERPROFILE }
    hkcuEnvironmentPath     = ''
    hkcuEnvironmentPathError = ''
    currentTxt              = ''
    listings                = @()
    startupVbsExists        = Test-Path -LiteralPath (Join-Path $appData 'Microsoft\Windows\Start Menu\Programs\Startup\Termote.vbs')
    probeRegistryValuesSeen = @()
    writes                  = $null
}
try {
    $k = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    $r.hkcuEnvironmentPath = [string]$k.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $k.Close()
} catch { $r.hkcuEnvironmentPathError = $_.Exception.Message }
$cur = Join-Path $local 'termote\current.txt'
if (Test-Path -LiteralPath $cur) { $r.currentTxt = ([string](Get-Content -LiteralPath $cur -Raw)).Trim() }
$r.listings = @(
    (Join-Path $appData 'termote'), (Join-Path $local 'termote'), (Join-Path $local 'termote\state'),
    (Join-Path $local 'termote\versions'), (Join-Path $local 'termote-desktop'), (Join-Path $local 'termote-desktop-store'),
    (Join-Path $appData 'termote-desktop.exe'), $roamingProbe, $localProbe
) | ForEach-Object { Get-Listing $_ }
if (Test-Path "$probeKey\Seed") { $r.probeRegistryValuesSeen = @((Get-Item "$probeKey\Seed").Property) }

if ($Mode -eq 'write') {
    # The same writes as the exe: a new file in a new folder under Roaming and
    # Local by temp+rename (the CLI saves its config so), a line appended to
    # the seed.txt made outside first, a new file in %TEMP%, a value in a new
    # registry key and one in the seed key made outside first.
    $w = [ordered]@{}
    foreach ($pair in @(@('roamingNew', $roamingProbe), @('localNew', $localProbe))) {
        $dir = $pair[1]
        $w[$pair[0]] = Try-Do {
            [void][IO.Directory]::CreateDirectory($dir)
            $tmp = Join-Path $dir "new-$Tag.txt.tmp"
            [IO.File]::WriteAllText($tmp, "$Tag`n")
            [IO.File]::Move($tmp, (Join-Path $dir "new-$Tag.txt"))
        }
    }
    $w['roamingSeedAppend'] = Try-Do {
        $seed = Join-Path $roamingProbe 'seed.txt'
        if (-not (Test-Path -LiteralPath $seed)) { throw 'seed.txt not seen' }
        [IO.File]::AppendAllText($seed, "$Tag`n")
    }
    $w['tempNew'] = Try-Do { [IO.File]::WriteAllText((Join-Path $env:TEMP "termote-spike-probe-$Tag.txt"), $Tag) }
    $w['registryNewKey'] = Try-Do { New-Item -Path "$probeKey\New-$Tag" -Force | Out-Null; Set-ItemProperty -Path "$probeKey\New-$Tag" -Name 'tag' -Value $Tag }
    $w['registrySeedValue'] = Try-Do {
        if (-not (Test-Path "$probeKey\Seed")) { throw 'seed key not seen' }
        Set-ItemProperty -Path "$probeKey\Seed" -Name $Tag -Value '1'
    }
    $r.writes = $w
}

# Written whole, then renamed: the script reads it as soon as it exists.
$json = $r | ConvertTo-Json -Depth 6
[IO.File]::WriteAllText("$Out.tmp", $json, (New-Object Text.UTF8Encoding $false))
Move-Item -LiteralPath "$Out.tmp" -Destination $Out -Force
