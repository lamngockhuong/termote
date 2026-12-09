<#
.SYNOPSIS
    Termote desktop MSIX packaged-context spike (issue 1261).

.DESCRIPTION
    Builds a sideloadable MSIX from a published release's signature-checked
    termote-desktop zip, installs it with a throwaway self-signed certificate,
    then walks the checks one by one: it tells you what to do in
    the app, waits for Enter, and records from a normal (unpackaged) process
    where the CLI's files, registry values, scheduled task and server ended
    up, and whether each process runs inside the package. A small probe
    (termote-spike-probe.exe) run inside the package with
    Invoke-CommandInDesktopPackage shows what a packaged child process sees.

    Results: <WorkDir>\results\summary.md (paste this back) and
    <WorkDir>\results\results.jsonl (details). Passwords are never written:
    only the first 12 hex digits of their sha256.

    Run in Windows PowerShell 5.1 (powershell.exe, not pwsh), as your normal
    user (not "Run as administrator"); the certificate steps ask for UAC.

      powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Prepare
      powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Run
      powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Run -From B2   # resume
      powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Cleanup
      ... -Step Run -From A1 -AnswerDir C:\spike\answers   # prompts through files

    No PFX or private key is ever written to disk: the key is created
    non-exportable in your certificate store and deleted by Cleanup.
#>
param(
    [ValidateSet('Prepare', 'Run', 'Cleanup', 'Status')]
    [string]$Step = 'Status',
    [string]$Version = '2.46.0',
    [string]$OldVersion = '2.45.0',
    [string]$WorkDir = (Join-Path $env:USERPROFILE 'termote-msix-spike'),
    [string]$From = '',
    # Without a terminal (an agent running this in the background): every
    # prompt is written to <AnswerDir>\pending.txt, and the script waits for
    # the answer in <AnswerDir>\answer.txt (the file is removed once read).
    [string]$AnswerDir = ''
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$Repo = 'lamngockhuong/termote'
# The release key, as scripts/install.ps1 pins it.
$ReleaseSigner = 'termote-release ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDq+5Oa2sxWyj1xx7qUaqQt7tUFCdVOhEiYITPbrPT2g'
$IdentityName = 'Termote.Desktop.Spike'
$Publisher = 'CN=Termote Dev'
$PublisherDisplayName = 'Termote Dev'
$DisplayName = 'Termote Store spike'
$AppId = 'TermoteDesktop'

$Downloads = Join-Path $WorkDir 'downloads'
$BuildDir = Join-Path $WorkDir 'build'
$PkgDir = Join-Path $WorkDir 'packages'
$ResultsDir = Join-Path $WorkDir 'results'
$ProbeOut = Join-Path $ResultsDir 'probe'
$ToolsDir = Join-Path $WorkDir 'tools'
$ZipCopyDir = Join-Path $WorkDir 'zipcopy'
$StateFile = Join-Path $WorkDir 'state.json'
$Jsonl = Join-Path $ResultsDir 'results.jsonl'
$Summary = Join-Path $ResultsDir 'summary.md'

if ($PSVersionTable.PSEdition -ne 'Desktop') {
    throw 'Run this in Windows PowerShell 5.1 (powershell.exe): the Appx cmdlets need it.'
}

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class SpikePkg {
    [DllImport("kernel32.dll", SetLastError = true)] static extern IntPtr OpenProcess(uint access, bool inherit, int pid);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern int GetPackageFullName(IntPtr h, ref uint len, StringBuilder name);
    // The package a process runs in: "" outside one (15700), else its full name.
    public static string Of(int pid) {
        IntPtr h = OpenProcess(0x1000, false, pid); // PROCESS_QUERY_LIMITED_INFORMATION
        if (h == IntPtr.Zero) return "error: OpenProcess " + Marshal.GetLastWin32Error();
        try {
            uint len = 0;
            int rc = GetPackageFullName(h, ref len, null);
            if (rc == 15700) return "";
            if (rc != 122) return "error: " + rc;
            StringBuilder sb = new StringBuilder((int)len);
            rc = GetPackageFullName(h, ref len, sb);
            return rc == 0 ? sb.ToString() : "error: " + rc;
        } finally { CloseHandle(h); }
    }
}
'@

# ---------------------------------------------------------------- helpers

function Say([string]$Text, [string]$Color = 'Gray') { Write-Host $Text -ForegroundColor $Color }

# Read-Answer asks on the terminal, or through files with -AnswerDir.
function Read-Answer([string]$Prompt) {
    if (-not $AnswerDir) { return [string](Read-Host $Prompt) }
    Ensure-Dir $AnswerDir
    $pending = Join-Path $AnswerDir 'pending.txt'
    $answer = Join-Path $AnswerDir 'answer.txt'
    if (Test-Path -LiteralPath $answer) { Remove-Item -LiteralPath $answer -Force }
    [IO.File]::WriteAllText($pending, $Prompt, (New-Object Text.UTF8Encoding $false))
    Write-Host "[waiting for $answer] $Prompt" -ForegroundColor Yellow
    while (-not (Test-Path -LiteralPath $answer)) { Start-Sleep -Milliseconds 500 }
    Start-Sleep -Milliseconds 300
    $a = [string](Get-Content -LiteralPath $answer -Raw)
    Remove-Item -LiteralPath $answer, $pending -Force -ErrorAction SilentlyContinue
    return $a.Trim()
}

function Wait-User([string]$Instruction) {
    Write-Host ''
    Write-Host '>>> ' -ForegroundColor Yellow -NoNewline
    Write-Host $Instruction -ForegroundColor White
    [void](Read-Answer "DO: $Instruction`nPress Enter (or write anything to answer.txt) when done")
}

function Ask-YesNo([string]$Question) {
    while ($true) {
        $a = (Read-Answer "$Question [y/n]").Trim().ToLower()
        if ($a -in 'y', 'yes') { return $true }
        if ($a -in 'n', 'no') { return $false }
    }
}

function Ask-Text([string]$Question) { return (Read-Answer "$Question (type it, or Enter / an empty answer to skip)").Trim() }

function Ensure-Dir([string]$Path) { if (-not (Test-Path -LiteralPath $Path)) { New-Item -ItemType Directory -Path $Path -Force | Out-Null } }

function Hash12([string]$Text) {
    if (-not $Text) { return '' }
    $sha = [Security.Cryptography.SHA256]::Create()
    return (-join ($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($Text)) | ForEach-Object { $_.ToString('x2') })).Substring(0, 12)
}

function Save-State($State) { $State | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $StateFile -Encoding UTF8 }

function Load-State {
    if (-not (Test-Path -LiteralPath $StateFile)) { throw "No $StateFile yet: run -Step Prepare first." }
    return Get-Content -LiteralPath $StateFile -Raw | ConvertFrom-Json
}

# Invoke-Exe runs a program outside the package (this script is not
# packaged), with a timeout. A child left holding the pipes (a server it
# started) does not block it: the output is then whatever came first.
function Invoke-Exe([string]$Exe, [string[]]$ArgList = @(), [int]$TimeoutSec = 60, [hashtable]$Env = $null, [switch]$Unicode) {
    $psi = New-Object Diagnostics.ProcessStartInfo
    $psi.FileName = $Exe
    $psi.Arguments = ($ArgList | ForEach-Object { if ($_ -match '[\s"]') { '"' + ($_ -replace '"', '\"') + '"' } else { $_ } }) -join ' '
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.CreateNoWindow = $true
    if ($Unicode) { $psi.StandardOutputEncoding = [Text.Encoding]::Unicode }
    if ($Env) { foreach ($k in $Env.Keys) { $psi.EnvironmentVariables[$k] = $Env[$k] } }
    try { $p = [Diagnostics.Process]::Start($psi) } catch { return @{ Code = -2; Out = "could not start: $($_.Exception.Message)" } }
    $o = $p.StandardOutput.ReadToEndAsync()
    $e = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit($TimeoutSec * 1000)) {
        try { $p.Kill() } catch {}
        return @{ Code = -1; Out = "(timed out after $TimeoutSec s)" }
    }
    $text = ''
    if ($o.Wait(5000)) { $text += $o.Result } else { $text += '(stdout held open by a child)' }
    if ($e.Wait(2000)) { $text += $e.Result }
    return @{ Code = $p.ExitCode; Out = $text.Trim() }
}

function Invoke-Elevated([string]$Script) {
    $enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes("`$ErrorActionPreference='Stop'; $Script"))
    $p = Start-Process powershell.exe -Verb RunAs -Wait -PassThru -ArgumentList '-NoProfile', '-ExecutionPolicy', 'Bypass', '-EncodedCommand', $enc
    if ($p.ExitCode -ne 0) { throw "The elevated step failed (exit $($p.ExitCode))." }
}

# The real install's termote.exe (current.txt), seen from outside the package.
function Get-TermoteExe {
    $cur = Join-Path $env:LOCALAPPDATA 'termote\current.txt'
    if (-not (Test-Path -LiteralPath $cur)) { return $null }
    $v = ([string](Get-Content -LiteralPath $cur -Raw)).Trim()
    if (-not $v) { return $null }
    $exe = Join-Path $env:LOCALAPPDATA "termote\versions\$v\bin\termote.exe"
    if (Test-Path -LiteralPath $exe) { return $exe }
    return $null
}

function Invoke-Termote([string[]]$ArgList, [int]$TimeoutSec = 60) {
    $exe = Get-TermoteExe
    if (-not $exe) { return @{ Code = -3; Out = '(no real install: no %LOCALAPPDATA%\termote\current.txt)' } }
    return Invoke-Exe $exe $ArgList $TimeoutSec
}

# The saved user and native password, from outside; never written anywhere.
function Get-Password {
    $r = Invoke-Termote @('show-password', '--json') 20
    if ($r.Code -ne 0) { return $null }
    try { return ($r.Out | ConvertFrom-Json) } catch { return $null }
}

function Test-Login([int]$Port, [string]$User, [string]$Pass) {
    $resp = $null
    try {
        $req = [Net.HttpWebRequest]::Create("http://127.0.0.1:$Port/login")
        $req.Method = 'POST'
        $req.AllowAutoRedirect = $false
        $req.Timeout = 10000
        $req.ContentType = 'application/x-www-form-urlencoded'
        $body = [Text.Encoding]::UTF8.GetBytes('username=' + [Uri]::EscapeDataString($User) + '&password=' + [Uri]::EscapeDataString($Pass) + '&next=%2F')
        $req.ContentLength = $body.Length
        $s = $req.GetRequestStream(); $s.Write($body, 0, $body.Length); $s.Close()
        $resp = $req.GetResponse()
    } catch {
        $ex = $_.Exception
        while ($ex -and -not ($ex -is [Net.WebException])) { $ex = $ex.InnerException }
        if ($ex -and $ex.Response) { $resp = $ex.Response } else { return "error: $($_.Exception.Message)" }
    }
    $code = [int]$resp.StatusCode
    $cookie = [string]$resp.Headers['Set-Cookie'] -match 'termote_session='
    $resp.Close()
    return "HTTP $code, session cookie set: $cookie"
}

# The package's own data folder, or '' before any package was installed.
function Get-PkgRoot([string]$Pfn) { if ($Pfn) { return Join-Path $env:LOCALAPPDATA "Packages\$Pfn" } return '' }

function Join-Root([string]$Root, [string]$Rel) { if ($Root) { return Join-Path $Root $Rel } return '' }

function Get-SpikePackage { return Get-AppxPackage -Name $IdentityName -ErrorAction SilentlyContinue | Select-Object -First 1 }

# Get-Tree lists a folder as "rel|size|mtime" lines (folders end in \),
# WebView2's own folders one level deep only.
function Get-Tree([string]$Path, [int]$Depth = 3) {
    if (-not $Path -or -not (Test-Path -LiteralPath $Path)) { return @() }
    $base = (Get-Item -LiteralPath $Path -Force).FullName.TrimEnd('\')
    $lines = Get-ChildItem -LiteralPath $Path -Recurse -Depth $Depth -Force -ErrorAction SilentlyContinue | ForEach-Object {
        $rel = $_.FullName.Substring($base.Length).TrimStart('\')
        if ($_.PSIsContainer) { "$rel\" } else { "$rel|$($_.Length)|$($_.LastWriteTimeUtc.ToString('s'))" }
    } | Where-Object { $_ -notmatch '^termote-desktop(-store)?\.exe\\[^\\]+\\.' -and $_ -notmatch '^EBWebView\\[^\\]+\\.' }
    return @($lines)
}

function Compare-Tree($Old, $New) {
    $o = @{}; foreach ($l in @($Old)) { if ($l) { $o[($l -split '\|')[0]] = $l } }
    $n = @{}; foreach ($l in @($New)) { if ($l) { $n[($l -split '\|')[0]] = $l } }
    $d = @()
    foreach ($k in $n.Keys) { if (-not $o.ContainsKey($k)) { $d += "+ $k" } elseif ($o[$k] -ne $n[$k]) { $d += "~ $k" } }
    foreach ($k in $o.Keys) { if (-not $n.ContainsKey($k)) { $d += "- $k" } }
    return @($d | Sort-Object)
}

function Get-Procs {
    $names = "Name='termote.exe' OR Name='termote-desktop.exe' OR Name='wscript.exe' OR Name='wsl.exe' OR Name='termote-spike-probe.exe'"
    return @(Get-CimInstance Win32_Process -Filter $names | ForEach-Object {
            [ordered]@{
                name    = $_.Name
                pid     = [int]$_.ProcessId
                ppid    = [int]$_.ParentProcessId
                path    = $_.ExecutablePath
                cmd     = $_.CommandLine
                package = [SpikePkg]::Of([int]$_.ProcessId)
            }
        })
}

function Get-Listeners($Procs) {
    $pids = @($Procs | Where-Object { $_.name -eq 'termote.exe' } | ForEach-Object { $_.pid })
    if (-not $pids) { return @() }
    return @(Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $pids -contains $_.OwningProcess } |
            ForEach-Object { "$($_.LocalAddress):$($_.LocalPort) pid $($_.OwningProcess)" })
}

function Get-Task {
    $t = Get-ScheduledTask -TaskName 'Termote' -ErrorAction SilentlyContinue
    if (-not $t) { return 'none' }
    $a = @($t.Actions)[0]
    $exe = [Environment]::ExpandEnvironmentVariables([string]$a.Execute).Trim('"')
    return "state $($t.State); runs: $($a.Execute) $($a.Arguments); exe exists in the real file system: $(Test-Path -LiteralPath $exe)"
}

function Get-HkcuPath {
    $k = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment')
    if (-not $k) { return '' }
    try { return [string]$k.GetValue('Path', '', 'DoNotExpandEnvironmentNames') } finally { $k.Close() }
}

# Where a new terminal finds termote: PATH rebuilt from the registry.
function Get-FreshShellWhere {
    $machine = [Environment]::ExpandEnvironmentVariables([string][Environment]::GetEnvironmentVariable('Path', 'Machine'))
    $user = [Environment]::ExpandEnvironmentVariables([string][Environment]::GetEnvironmentVariable('Path', 'User'))
    $r = Invoke-Exe "$env:SystemRoot\System32\where.exe" @('termote') 15 @{ PATH = "$machine;$user" }
    return $r.Out
}

$ProbeName = 'termote-spike-probe.exe'

$script:InsideFailures = 0
$PsExe = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
$ProbePs1Name = 'termote-spike-probe.ps1'

# Invoke-Probe runs the probe outside or inside the package and returns its
# report, or $null. The probe is termote-spike-probe.ps1 run by the system's
# signed powershell.exe (an unsigned exe can be refused by the WindowsApps
# ACL, Smart App Control or antivirus); inside, Invoke-CommandInDesktopPackage
# starts that powershell.exe in the package's container. With -PackageCopy
# it runs instead the exe copy inside the package, through cmd.exe /c, which
# reports a failure on its console, never in a dialog: only for that exe's
# path and EvalSymlinks. After two failed inside runs it stops trying: the
# snapshots' verdict says INCONCLUSIVE.
function Invoke-Probe([string]$Mode, [string]$Tag, [bool]$Inside, [switch]$PackageCopy) {
    Ensure-Dir $ProbeOut
    $label = if ($PackageCopy) { 'inside-pkgcopy' } elseif ($Inside) { 'inside' } else { 'outside' }
    $out = Join-Path $ProbeOut ("{0}-{1}-{2}-{3}.json" -f $Mode, $label, ($Tag -replace '[^A-Za-z0-9-]', ''), (Get-Date -Format 'HHmmss'))
    $probeArgs = @('-Mode', $Mode, '-Out', $out)
    if ($Tag) { $probeArgs += @('-Tag', $Tag) }
    $psArgs = @('-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-ExecutionPolicy', 'Bypass', '-File', (Join-Path $ToolsDir $ProbePs1Name)) + $probeArgs
    $quote = { param($a) if ($a -match '[\s"]') { '"' + $a + '"' } else { $a } }
    if ($Inside) {
        $pkg = Get-SpikePackage
        if (-not $pkg) { return $null }
        if (-not $PackageCopy -and $script:InsideFailures -ge 2) { return $null }
        try {
            if ($PackageCopy) {
                $exe = Join-Path $pkg.InstallLocation "probe\$ProbeName"
                $goArgs = @('-mode', $Mode, '-out', $out); if ($Tag) { $goArgs += @('-tag', $Tag) }
                $line = (@($exe) + $goArgs | ForEach-Object { '"' + $_ + '"' }) -join ' '
                # cmd /c "<all of it>": cmd drops the outer quotes, keeps the inner ones.
                Invoke-CommandInDesktopPackage -PackageFamilyName $pkg.PackageFamilyName -AppId $AppId -Command "$env:SystemRoot\System32\cmd.exe" -Args "/d /c `"$line`"" -PreventBreakaway | Out-Null
            } else {
                Invoke-CommandInDesktopPackage -PackageFamilyName $pkg.PackageFamilyName -AppId $AppId -Command $PsExe -Args (($psArgs | ForEach-Object { & $quote $_ }) -join ' ') -PreventBreakaway | Out-Null
            }
        } catch {
            Say "  probe inside the package failed to start ($label): $($_.Exception.Message)" 'Red'
            if (-not $PackageCopy) { $script:InsideFailures++ }
            return $null
        }
        for ($i = 0; $i -lt 30 -and -not (Test-Path -LiteralPath $out); $i++) { Start-Sleep -Milliseconds 500 }
        if (-not (Test-Path -LiteralPath $out)) {
            Say "  probe inside the package wrote no report ($label)" 'Red'
            if (-not $PackageCopy) { $script:InsideFailures++ }
            return $null
        }
    } else {
        $r = Invoke-Exe $PsExe $psArgs 60
        if ($r.Code -ne 0 -or -not (Test-Path -LiteralPath $out)) {
            Say "  probe outside failed: exit $($r.Code): $($r.Out)" 'Red'
        }
    }
    for ($i = 0; $i -lt 10; $i++) {
        if (Test-Path -LiteralPath $out) {
            try { return (Get-Content -LiteralPath $out -Raw | ConvertFrom-Json) } catch { $err = $_.Exception.Message }
        }
        Start-Sleep -Milliseconds 500
    }
    if (Test-Path -LiteralPath $out) { Say "  probe report $out does not parse: $err" 'Red' }
    return $null
}

function Get-ListingNames($Probe, [string]$Path) {
    $l = @($Probe.listings | Where-Object { $_.path -eq $Path })
    if (-not $l -or -not $l[0].entries) { return '' }
    return (@($l[0].entries | ForEach-Object { $_.name }) | Sort-Object) -join ','
}

function Get-Snapshot([string]$Label) {
    $state = Load-State
    $pkg = Get-SpikePackage
    $pfn = if ($pkg) { $pkg.PackageFamilyName } else { $state.pfn }
    $root = Get-PkgRoot $pfn
    $procs = Get-Procs
    $pw = Get-Password
    $status = Invoke-Termote @('status', '--json', '--no-probe') 20
    $vbs = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\Startup\Termote.vbs'
    $snap = [ordered]@{
        label           = $Label
        time            = (Get-Date).ToUniversalTime().ToString('s')
        packageInstalled = [bool]$pkg
        packageVersion  = if ($pkg) { [string]$pkg.Version } else { '' }
        trees           = [ordered]@{
            realRoamingTermote   = Get-Tree (Join-Path $env:APPDATA 'termote') 2
            realLocalTermote     = Get-Tree (Join-Path $env:LOCALAPPDATA 'termote') 2
            realDesktopConfig    = Get-Tree (Join-Path $env:LOCALAPPDATA 'termote-desktop') 1
            realDesktopStoreConfig = Get-Tree (Join-Path $env:LOCALAPPDATA 'termote-desktop-store') 1
            realWebView2         = Get-Tree (Join-Path $env:APPDATA 'termote-desktop.exe') 0
            pkgRoaming           = Get-Tree (Join-Root $root 'LocalCache\Roaming') 3
            pkgLocal             = Get-Tree (Join-Root $root 'LocalCache\Local') 3
            pkgRegistryHive      = Get-Tree (Join-Root $root 'SystemAppData\Helium') 1
        }
        pkgStartupVbs   = [bool]($root -and (Test-Path -LiteralPath (Join-Path $root 'LocalCache\Roaming\Microsoft\Windows\Start Menu\Programs\Startup\Termote.vbs')))
        startupVbs      = if (Test-Path -LiteralPath $vbs) { "exists, $((Get-Item -LiteralPath $vbs).LastWriteTimeUtc.ToString('s'))" } else { 'none' }
        currentTxt      = if (Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA 'termote\current.txt')) { ([string](Get-Content -LiteralPath (Join-Path $env:LOCALAPPDATA 'termote\current.txt') -Raw)).Trim() } else { '' }
        hkcuPath        = Get-HkcuPath
        freshShellWhere = Get-FreshShellWhere
        task            = Get-Task
        processes       = $procs
        listeners       = Get-Listeners $procs
        status          = "exit $($status.Code): " + (($status.Out -replace '\s+', ' ') -replace '(?i)("?[a-z]*(token|password|secret|key)[a-z]*"?\s*[:=]\s*)"?[^",}\s]+"?', '$1[redacted]')
        user            = if ($pw) { [string]$pw.user } else { '' }
        passwordSha12   = if ($pw) { Hash12 ([string]$pw.native) } else { '' }
        probeInside     = $null
        probeInsideNote = ''
    }
    if ($pkg) {
        $in = Invoke-Probe 'see' '' $true
        if ($in -and -not $in.packageFullName) {
            # cmd ran, but the probe was not in the package: no inside view.
            $snap.probeInsideNote = "the 'inside' probe ran outside the package (error $($in.packageError))"
            $in = $null
        }
        if ($in) {
            $snap.probeInside = [ordered]@{
                packageFullName   = $in.packageFullName
                currentTxt        = $in.currentTxt
                hkcuPathHasTermote = ($in.hkcuEnvironmentPath -match 'termote')
                roamingTermote    = Get-ListingNames $in (Join-Path $env:APPDATA 'termote')
                localTermote      = Get-ListingNames $in (Join-Path $env:LOCALAPPDATA 'termote')
                startupVbs        = $in.startupVbsExists
            }
        }
    }
    return $snap
}

# Get-Verdict says, from one snapshot, whether anything of the CLI lives in
# the package's private copy or runs inside the package.
function Get-Verdict($Snap) {
    $v = @()
    $pkgCli = @(@($Snap.trees.pkgRoaming) + @($Snap.trees.pkgLocal) | Where-Object { $_ -match '^termote\\' -or $_ -match 'Termote\.vbs' })
    if ($pkgCli.Count) { $v += "REDIRECTED: CLI files in the package's LocalCache: " + (($pkgCli | Select-Object -First 8) -join '; ') }
    if ($Snap.pkgStartupVbs) { $v += "REDIRECTED: Startup Termote.vbs is in the package's LocalCache" }
    foreach ($p in @($Snap.processes | Where-Object { $_.package -and $_.package -notlike 'error:*' -and $_.name -ne 'termote-desktop.exe' })) {
        $v += "IN PACKAGE: $($p.name) pid $($p.pid): $($p.cmd)"
    }
    foreach ($p in @($Snap.processes | Where-Object { $_.package -like 'error:*' })) {
        $v += "UNKNOWN: package of $($p.name) pid $($p.pid) not readable ($($p.package))"
    }
    $in = $Snap.probeInside
    if ($Snap.packageInstalled -and -not $in) { $v += "INCONCLUSIVE: the probe inside the package did not run $($Snap.probeInsideNote)" }
    if ($in) {
        if ([string]$in.currentTxt -ne [string]$Snap.currentTxt) { $v += "REDIRECTED: current.txt inside the package '$($in.currentTxt)' differs from the real one '$($Snap.currentTxt)'" }
        $realRoaming = (@($Snap.trees.realRoamingTermote | Where-Object { $_ -notmatch '\\.' } | ForEach-Object { ($_ -split '\|')[0].TrimEnd('\') }) | Sort-Object) -join ','
        if ($in.roamingTermote -ne $realRoaming) { $v += "REDIRECTED: %APPDATA%\termote inside the package [$($in.roamingTermote)] differs from the real one [$realRoaming]" }
        if ([bool]$in.hkcuPathHasTermote -ne [bool]($Snap.hkcuPath -match 'termote')) { $v += 'REDIRECTED: HKCU\Environment Path differs inside the package (termote in it: ' + $in.hkcuPathHasTermote + ')' }
        if ([bool]$in.startupVbs -ne ($Snap.startupVbs -ne 'none')) { $v += 'REDIRECTED: Startup Termote.vbs seen differently inside the package' }
    }
    if (-not @($v | Where-Object { $_ -notlike 'UNKNOWN*' }).Count) { $v += 'nothing of the CLI redirected or inside the package' }
    return $v
}

$script:Last = $null

function Add-Record([string]$Id, [string]$Title, $Data, $Snap = $null) {
    Ensure-Dir $ResultsDir
    $rec = [ordered]@{ id = $Id; title = $Title; time = (Get-Date).ToUniversalTime().ToString('s'); data = $Data; snapshot = $Snap }
    ($rec | ConvertTo-Json -Depth 8 -Compress) | Add-Content -LiteralPath $Jsonl -Encoding UTF8
    $md = @("", "## $Id $Title", "")
    foreach ($k in @($Data.Keys)) { $md += "- ${k}: $($Data[$k])" }
    if ($Snap) {
        $md += '- verdict:'
        foreach ($l in (Get-Verdict $Snap)) { $md += "  - $l" }
        $md += "- current.txt: $($Snap.currentTxt); HKCU Path has termote: $($Snap.hkcuPath -match 'termote'); new terminal finds: $($Snap.freshShellWhere -replace '\s+', ' ')"
        $md += "- task: $($Snap.task); Startup vbs: $($Snap.startupVbs)"
        $md += "- listeners: $((@($Snap.listeners) -join ', '))"
        $md += "- status: $(([string]$Snap.status).Substring(0, [Math]::Min(400, ([string]$Snap.status).Length)))"
        $md += "- password sha12: $($Snap.passwordSha12); package: $($Snap.packageInstalled) $($Snap.packageVersion)"
        $md += '- processes:'
        foreach ($p in @($Snap.processes)) { $md += "  - $($p.name) pid $($p.pid) ppid $($p.ppid) pkg [$($p.package)] $($p.cmd)" }
        if ($script:Last) {
            $diff = @()
            foreach ($area in @($Snap.trees.Keys)) {
                foreach ($d in (Compare-Tree $script:Last.trees[$area] $Snap.trees[$area])) { $diff += "$area $d" }
            }
            $md += "- changed since $($script:Last.label) ($($diff.Count) entries, first 40):"
            foreach ($d in ($diff | Select-Object -First 40)) { $md += "  - $d" }
        }
        $script:Last = $Snap
    }
    $md | Add-Content -LiteralPath $Summary -Encoding UTF8
    if ($Snap) { foreach ($l in (Get-Verdict $Snap)) { Say "  $l" $(if ($l -like 'nothing*') { 'Green' } else { 'Red' }) } }
}

# Check runs one check: an instruction for the user, then a snapshot and
# the user's answers.
function Check([string]$Id, [string]$Title, [string]$Instruction, [string[]]$Questions = @(), [string[]]$YesNo = @()) {
    Say "`n=== $Id $Title ===" 'Cyan'
    if ($Instruction) { Wait-User $Instruction }
    $data = [ordered]@{}
    foreach ($q in $YesNo) { $data[$q] = Ask-YesNo $q }
    foreach ($q in $Questions) { $data[$q] = Ask-Text $q }
    Say '  taking a snapshot...'
    $snap = Get-Snapshot $Id
    Add-Record $Id $Title $data $snap
    return $snap
}

function Port-Of($Snap) {
    foreach ($l in @($Snap.listeners)) { if ($l -match ':(\d+) pid') { return [int]$Matches[1] } }
    return 0
}

function Install-Package([string]$Which) {
    $state = Load-State
    $path = if ($Which -eq 'next') { $state.packageNext } else { $state.package }
    Say "  installing $path"
    Add-AppxPackage -Path $path -ForceApplicationShutdown
    $pkg = Get-SpikePackage
    $state.pfn = $pkg.PackageFamilyName
    Save-State $state
    Say "  installed $($pkg.PackageFullName)" 'Green'
}

function Remove-Package {
    $pkg = Get-SpikePackage
    if ($pkg) { Remove-AppxPackage -Package $pkg.PackageFullName; Say "  removed $($pkg.PackageFullName)" 'Green' }
}

function Stop-DesktopCopies {
    $running = @(Get-Process -Name 'termote-desktop' -ErrorAction SilentlyContinue)
    if ($running.Count) {
        Wait-User 'Quit every Termote desktop window (tray icon > Quit), both the Store copy and the zip copy.'
        $running = @(Get-Process -Name 'termote-desktop' -ErrorAction SilentlyContinue)
        if ($running.Count -and (Ask-YesNo 'Some are still running. Stop them now?')) { $running | Stop-Process -Force; Start-Sleep 2 }
    }
}

# Backup-DesktopData moves the real desktop app data aside (never deletes
# it); Cleanup offers to put it back.
function Backup-DesktopData {
    Stop-DesktopCopies
    $stamp = Get-Date -Format 'yyyyMMddHHmmss'
    foreach ($p in @((Join-Path $env:LOCALAPPDATA 'termote-desktop'), (Join-Path $env:APPDATA 'termote-desktop.exe'))) {
        if (Test-Path -LiteralPath $p) {
            Rename-Item -LiteralPath $p -NewName ((Split-Path $p -Leaf) + ".spike-backup-$stamp")
            Say "  moved $p aside (.spike-backup-$stamp)"
        }
    }
}

function Reset-ZipCopy {
    $state = Load-State
    if (Test-Path -LiteralPath $ZipCopyDir) { Remove-Item -LiteralPath $ZipCopyDir -Recurse -Force }
    Ensure-Dir $ZipCopyDir
    Expand-ZipEntry $state.oldDesktopZip "termote-desktop-$OldVersion-windows-amd64/termote-desktop.exe" (Join-Path $ZipCopyDir 'termote-desktop.exe')
    Say "  zip copy $OldVersion at $ZipCopyDir\termote-desktop.exe"
}

function Expand-ZipEntry([string]$Zip, [string]$Entry, [string]$Dst) {
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $z = [IO.Compression.ZipFile]::OpenRead($Zip)
    try {
        $e = $z.GetEntry($Entry)
        if (-not $e) { throw "$Zip has no $Entry" }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($e, $Dst, $true)
    } finally { $z.Dispose() }
}

function Reset-Cli([string]$Why) {
    if (-not (Get-TermoteExe)) { return $true }
    Say "  Termote is installed here ($(Get-TermoteExe)). $Why" 'Yellow'
    if (-not (Ask-YesNo 'Run termote uninstall --purge now (removes the CLI, its service, config and password)?')) { return $false }
    $r = Invoke-Termote @('uninstall', '--purge') 180
    Say "  uninstall: exit $($r.Code)"
    Start-Sleep 5
    return -not (Get-TermoteExe)
}

function Install-CliOutside([string]$V) {
    Say "  installing Termote $V from this (unpackaged) PowerShell with the online installer..."
    $cmd = "`$env:TERMOTE_VERSION='$V'; irm https://termote.ohnice.app/install.ps1 | iex"
    $r = Invoke-Exe "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', $cmd) 300
    Say "  installer: exit $($r.Code)"
    return $r
}

function Downgrade-Outside {
    Say "  downgrading the server to $OldVersion from outside the package (termote update --version $OldVersion --force)..."
    $r = Invoke-Termote @('update', '--version', $OldVersion, '--force') 300
    Say "  update: exit $($r.Code)"
    return "exit $($r.Code): " + (($r.Out -split "`n" | Select-Object -Last 3) -join ' / ')
}

# ---------------------------------------------------------------- Prepare

function Find-SdkTool([string]$Name) {
    $kits = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
    if (-not (Test-Path -LiteralPath $kits)) { return $null }
    $dirs = Get-ChildItem -LiteralPath $kits -Directory | Where-Object { $_.Name -match '^10\.\d+\.\d+\.\d+$' } | Sort-Object { [version]$_.Name } -Descending
    foreach ($d in $dirs) { $p = Join-Path $d.FullName "x64\$Name"; if (Test-Path -LiteralPath $p) { return $p } }
    return $null
}

function Get-SshKeygen {
    foreach ($c in @(Get-Command ssh-keygen -All -CommandType Application -ErrorAction SilentlyContinue)) {
        if ((Invoke-Exe $c.Source @('-Y', 'verify') 10).Out -notmatch 'option -- Y') { return $c.Source }
    }
    return $null
}

function Get-Verified([string]$V, [string[]]$Names, [string]$Keygen) {
    $dir = Join-Path $Downloads $V
    Ensure-Dir $dir
    $base = "https://github.com/$Repo/releases/download/v$V"
    foreach ($f in @('checksums.txt', 'checksums.txt.sshsig') + $Names) {
        $dst = Join-Path $dir $f
        if (-not (Test-Path -LiteralPath $dst)) { Say "  downloading $f"; Invoke-WebRequest -UseBasicParsing -Uri "$base/$f" -OutFile $dst }
    }
    $allowed = Join-Path $dir 'allowed_signers'
    [IO.File]::WriteAllText($allowed, "$ReleaseSigner`n")
    $psi = New-Object Diagnostics.ProcessStartInfo
    $psi.FileName = $Keygen
    $psi.Arguments = "-Y verify -f `"$allowed`" -I termote-release -n termote-release -s `"$(Join-Path $dir 'checksums.txt.sshsig')`""
    $psi.UseShellExecute = $false; $psi.RedirectStandardInput = $true; $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true
    $p = [Diagnostics.Process]::Start($psi)
    $bytes = [IO.File]::ReadAllBytes((Join-Path $dir 'checksums.txt'))
    $p.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length); $p.StandardInput.Close()
    $p.StandardOutput.ReadToEnd() | Out-Null; $p.StandardError.ReadToEnd() | Out-Null; $p.WaitForExit()
    if ($p.ExitCode -ne 0) { throw "SIGNATURE CHECK FAILED for $V checksums.txt" }
    $sums = @{}
    Get-Content -LiteralPath (Join-Path $dir 'checksums.txt') | ForEach-Object { $f = $_.Trim() -split '\s+'; if ($f.Count -eq 2) { $sums[$f[1].TrimStart('*')] = $f[0] } }
    foreach ($n in $Names) {
        $h = (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $dir $n)).Hash.ToLower()
        if ($sums[$n] -ne $h) { throw "$n does not match the signed checksums.txt" }
        Say "  verified $n" 'Green'
    }
    return $dir
}

function New-Logo($Src, [int]$W, [int]$H, [string]$Dst) {
    $bmp = New-Object Drawing.Bitmap $W, $H
    $g = [Drawing.Graphics]::FromImage($bmp)
    $g.InterpolationMode = [Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
    $g.Clear([Drawing.Color]::Transparent)
    $s = [Math]::Min($W, $H)
    $g.DrawImage($Src, [int](($W - $s) / 2), [int](($H - $s) / 2), $s, $s)
    $g.Dispose()
    $bmp.Save($Dst, [Drawing.Imaging.ImageFormat]::Png)
    $bmp.Dispose()
}

function Step-Prepare {
    Ensure-Dir $WorkDir; Ensure-Dir $ResultsDir; Ensure-Dir $ToolsDir
    $os = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    Say "Windows: $($os.ProductName) $($os.DisplayVersion) build $($os.CurrentBuild).$($os.UBR)"
    $makeappx = Find-SdkTool 'makeappx.exe'
    $signtool = Find-SdkTool 'signtool.exe'
    if (-not $makeappx -or -not $signtool) { throw 'The Windows SDK is missing (makeappx.exe, signtool.exe). Install it: winget install --id Microsoft.WindowsSDK.10.0.26100 -e' }
    $keygen = Get-SshKeygen
    if (-not $keygen) { throw 'No ssh-keygen with -Y verify (OpenSSH 8.1+): Windows 11 has it under Settings > System > Optional features > OpenSSH Client.' }
    foreach ($f in @($ProbeName, 'AppxManifest.xml')) {
        if (-not (Test-Path -LiteralPath (Join-Path $PSScriptRoot $f))) { throw "$f must sit next to this script." }
    }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot $ProbeName) -Destination $ToolsDir -Force

    $new = Get-Verified $Version @("termote-desktop-$Version-windows-amd64.zip", "termote-desktop-$Version-windows-amd64-setup.exe") $keygen
    $old = Get-Verified $OldVersion @("termote-desktop-$OldVersion-windows-amd64.zip") $keygen
    $zip = Join-Path $new "termote-desktop-$Version-windows-amd64.zip"

    $layout = Join-Path $BuildDir 'layout'
    if (Test-Path -LiteralPath $BuildDir) { Remove-Item -LiteralPath $BuildDir -Recurse -Force }
    Ensure-Dir (Join-Path $layout 'Assets'); Ensure-Dir (Join-Path $layout 'probe')
    $exe = Join-Path $layout 'termote-desktop.exe'
    Expand-ZipEntry $zip "termote-desktop-$Version-windows-amd64/termote-desktop.exe" $exe
    Expand-ZipEntry $zip "termote-desktop-$Version-windows-amd64/LICENSE" (Join-Path $layout 'LICENSE')
    if (-not ([Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe)).Contains("termote-desktop-version=$Version"))) { throw "The exe carries no termote-desktop-version=$Version stamp." }
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot $ProbeName) -Destination (Join-Path $layout 'probe') -Force

    Add-Type -AssemblyName System.Drawing
    $iconPng = Join-Path $BuildDir 'appicon.png'
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "https://raw.githubusercontent.com/$Repo/v$Version/desktop/build/appicon.png" -OutFile $iconPng
        $src = [Drawing.Image]::FromFile($iconPng)
    } catch {
        Say '  appicon.png not downloadable; using the exe icon' 'Yellow'
        $src = ([Drawing.Icon]::ExtractAssociatedIcon($exe)).ToBitmap()
    }
    New-Logo $src 50 50 (Join-Path $layout 'Assets\StoreLogo.png')
    New-Logo $src 44 44 (Join-Path $layout 'Assets\Square44x44Logo.png')
    New-Logo $src 150 150 (Join-Path $layout 'Assets\Square150x150Logo.png')
    New-Logo $src 310 150 (Join-Path $layout 'Assets\Wide310x150Logo.png')
    $src.Dispose()

    $parts = $Version.Split('.')
    $v1 = "$Version.0"
    $v2 = "$($parts[0]).$($parts[1]).$([int]$parts[2] + 1).0"
    Ensure-Dir $PkgDir
    $template = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'AppxManifest.xml') -Raw
    $packages = @{}
    foreach ($pv in @($v1, $v2)) {
        $m = $template.Replace('@IDENTITY_NAME@', $IdentityName).Replace('@PUBLISHER@', $Publisher).Replace('@VERSION@', $pv).Replace('@ARCH@', 'x64').Replace('@DISPLAY_NAME@', $DisplayName).Replace('@PUBLISHER_DISPLAY_NAME@', $PublisherDisplayName)
        [IO.File]::WriteAllText((Join-Path $layout 'AppxManifest.xml'), $m, (New-Object Text.UTF8Encoding $false))
        $out = Join-Path $PkgDir "termote-spike-$pv.msix"
        $r = Invoke-Exe $makeappx @('pack', '/o', '/d', $layout, '/p', $out) 300
        if ($r.Code -ne 0) { Say $r.Out 'Red'; throw "makeappx pack failed for $pv (output above: paste it back)" }
        $packages[$pv] = $out
        Say "  packed $out" 'Green'
    }
    Copy-Item -LiteralPath (Join-Path $layout 'AppxManifest.xml') -Destination (Join-Path $ResultsDir 'AppxManifest.used.xml') -Force

    # Throwaway signing certificate: key not exportable, never on disk as a PFX.
    $cert = Get-ChildItem Cert:\CurrentUser\My | Where-Object { $_.FriendlyName -eq 'Termote MSIX spike (delete after)' } | Select-Object -First 1
    if (-not $cert) {
        $cert = New-SelfSignedCertificate -Type Custom -Subject $Publisher -KeyUsage DigitalSignature -KeyExportPolicy NonExportable `
            -FriendlyName 'Termote MSIX spike (delete after)' -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(14) `
            -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
    }
    foreach ($p in $packages.Values) {
        $r = Invoke-Exe $signtool @('sign', '/fd', 'SHA256', '/sha1', $cert.Thumbprint, '/s', 'My', $p) 120
        if ($r.Code -ne 0) { Say $r.Out 'Red'; throw "signtool failed for $p" }
    }
    $cer = Join-Path $WorkDir 'spike-public.cer'
    Export-Certificate -Cert $cert -FilePath $cer -Type CERT | Out-Null
    Say '  trusting the public certificate in LocalMachine\TrustedPeople (UAC prompt)...'
    Invoke-Elevated "Import-Certificate -FilePath '$cer' -CertStoreLocation Cert:\LocalMachine\TrustedPeople | Out-Null"

    Save-State ([ordered]@{
            version       = $Version
            oldVersion    = $OldVersion
            thumbprint    = $cert.Thumbprint
            package       = $packages[$v1]
            packageNext   = $packages[$v2]
            desktopZip    = $zip
            oldDesktopZip = Join-Path $old "termote-desktop-$OldVersion-windows-amd64.zip"
            setupExe      = Join-Path $new "termote-desktop-$Version-windows-amd64-setup.exe"
            exeSha256     = (Get-FileHash -Algorithm SHA256 -LiteralPath $exe).Hash.ToLower()
            pfn           = ''
            makeappx      = $makeappx
        })
    Say "`nPrepared. Next: powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Run" 'Green'
}

# ---------------------------------------------------------------- Run

function Step-Run {
    $state = Load-State
    Ensure-Dir $ResultsDir
    Ensure-Dir $ToolsDir
    $ps1 = Join-Path $PSScriptRoot $ProbePs1Name
    if (-not (Test-Path -LiteralPath $ps1)) { throw "$ProbePs1Name must sit next to this script." }
    Copy-Item -LiteralPath $ps1 -Destination $ToolsDir -Force
    if (-not $From -and (Test-Path -LiteralPath $Summary)) {
        $keep = Join-Path $ResultsDir ("summary-" + (Get-Date -Format 'yyyyMMddHHmmss') + '.md')
        Move-Item -LiteralPath $Summary -Destination $keep
    }
    $checks = @(
        'R0', 'A1', 'A2', 'A3', 'A4', 'A5', 'A6', 'A10', 'A11',
        'B0', 'B1', 'B2', 'B5', 'B6', 'W1', 'B7', 'B8',
        'C1', 'C2', 'N1', 'END'
    )
    if ($From -and ($checks -notcontains $From)) { throw "-From $From is not a check id: $($checks -join ', ')" }
    $skipping = [bool]$From
    $script:RoundA = $true
    foreach ($id in $checks) {
        if ($skipping) { if ($id -ne $From) { continue }; $skipping = $false }
        Run-Check $id $state
    }
}

function Run-Check([string]$Id, $State) {
    switch ($Id) {
        'R0' {
            $os = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
            $sac = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Policy' -ErrorAction SilentlyContinue)
            $sacState = if ($sac -and ($sac.PSObject.Properties.Name -contains 'VerifiedAndReputablePolicyState')) { @{ 0 = 'off'; 1 = 'on'; 2 = 'evaluation' }[[int]$sac.VerifiedAndReputablePolicyState] } else { 'unknown (no value)' }
            $wsl = Invoke-Exe "$env:SystemRoot\System32\wsl.exe" @('-l', '-q') 20 -Unicode
            $data = [ordered]@{
                windows         = "$($os.ProductName) $($os.DisplayVersion) build $($os.CurrentBuild).$($os.UBR)"
                smartAppControl = $sacState
                wslDistros      = ($wsl.Out -replace "`0", '' -split "`r?`n" | Where-Object { $_.Trim() }) -join ', '
                termoteInstalled = [string](Get-TermoteExe)
                exeSha256       = $State.exeSha256
            }
            Say "`n=== R0 machine ===" 'Cyan'
            foreach ($k in $data.Keys) { Say "  ${k}: $($data[$k])" }
            "# MSIX spike results ($Version)`n" | Add-Content -LiteralPath $Summary -Encoding UTF8
            Add-Record 'R0' 'Machine' $data
            $script:RoundA = Reset-Cli 'Round A runs on a clean profile (no Termote CLI).'
            if (-not $script:RoundA) { Say '  Round A skipped (CLI kept); the script goes on with round B.' 'Yellow' }
        }
        'A1' {
            Remove-Package
            Install-Package 'v1'
            # Seeds made outside first: a file and a registry key that exist
            # in the real profile before the packaged probe writes to them.
            $seedDir = Join-Path $env:APPDATA 'termote-spike-probe'
            foreach ($p in @($seedDir, (Join-Path $env:LOCALAPPDATA 'termote-spike-probe'))) { if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p -Recurse -Force } }
            Get-ChildItem -LiteralPath $env:TEMP -Filter 'termote-spike-probe-*' -ErrorAction SilentlyContinue | Remove-Item -Force
            if (Test-Path 'HKCU:\Software\TermoteSpikeProbe') { Remove-Item 'HKCU:\Software\TermoteSpikeProbe' -Recurse }
            Ensure-Dir $seedDir
            Set-Content -LiteralPath (Join-Path $seedDir 'seed.txt') -Value 'seed' -Encoding ASCII
            New-Item -Path 'HKCU:\Software\TermoteSpikeProbe\Seed' -Force | Out-Null
            $out = Invoke-Probe 'write' 'outside' $false
            $in = Invoke-Probe 'write' 'inside' $true
            $inPkg = Invoke-Probe 'see' 'pkgcopy' $true -PackageCopy
            $root = Get-PkgRoot (Load-State).pfn
            $seedText = Get-Content -LiteralPath (Join-Path $seedDir 'seed.txt') -Raw
            $seedVals = @((Get-Item 'HKCU:\Software\TermoteSpikeProbe\Seed').Property)
            $data = [ordered]@{
                'outside: package / error'           = if ($out) { "'$($out.packageFullName)' / $($out.packageError)" } else { 'probe did not run' }
                'inside: package / error'            = if ($in) { "'$($in.packageFullName)' / $($in.packageError)" } else { 'probe did not run (Invoke-CommandInDesktopPackage)' }
                'inside (package copy): package / exe / EvalSymlinks' = if ($inPkg) { "'$($inPkg.packageFullName)' / $($inPkg.exe) / $($inPkg.evalSymlinks) $($inPkg.evalSymlinksError)" } else { 'did not run from WindowsApps (INCONCLUSIVE)' }
                'inside: UserCacheDir / UserConfigDir' = if ($in) { "$($in.userCacheDir) / $($in.userConfigDir)" } else { '' }
                'inside: write results'              = if ($in) { ($in.writes | ConvertTo-Json -Compress) } else { '' }
                'real: new Roaming file (inside)'    = Test-Path -LiteralPath (Join-Path $seedDir 'new-inside.txt')
                'pkg: new Roaming file (inside)'     = Test-Path -LiteralPath (Join-Path $root 'LocalCache\Roaming\termote-spike-probe\new-inside.txt')
                'real: new Local file (inside)'      = Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA 'termote-spike-probe\new-inside.txt')
                'pkg: new Local file (inside)'       = Test-Path -LiteralPath (Join-Path $root 'LocalCache\Local\termote-spike-probe\new-inside.txt')
                'real: existing seed.txt appended (inside)' = ($seedText -match 'inside')
                'real: new registry key (inside)'    = Test-Path 'HKCU:\Software\TermoteSpikeProbe\New-inside'
                'real: value in existing key (inside)' = ($seedVals -contains 'inside')
                'real: temp file (inside)'           = Test-Path -LiteralPath (Join-Path $env:TEMP 'termote-spike-probe-inside.txt')
                'real: new Roaming file (outside)'   = Test-Path -LiteralPath (Join-Path $seedDir 'new-outside.txt')
            }
            try {
                $det = @(Get-MpThreatDetection -ErrorAction Stop | Where-Object { ($_.Resources -join ' ') -match 'termote' })
                $data['Defender detections naming termote'] = if ($det.Count) { ($det | ForEach-Object { "$($_.ThreatID) $($_.InitialDetectionTime) $($_.Resources -join ' ')" }) -join ' | ' } else { 'none' }
            } catch { $data['Defender detections naming termote'] = "not readable: $($_.Exception.Message)" }
            $data['probe exe still in tools / in package'] = "$(Test-Path -LiteralPath (Join-Path $ToolsDir $ProbeName)) / $(Test-Path -LiteralPath (Join-Path (Get-SpikePackage).InstallLocation "probe\$ProbeName"))"
            Say "`n=== A1 probe: what a process inside the package writes ===" 'Cyan'
            foreach ($k in $data.Keys) { Say "  ${k}: $($data[$k])" }
            Add-Record 'A1' 'Probe outside and inside the package (detection, EvalSymlinks, write redirection)' $data
            $script:Last = Get-Snapshot 'A1-baseline'
        }
        'A2' {
            if (-not $script:RoundA) { return }
            Check 'A2' 'Packaged app started (clean profile)' "Open Start, run '$DisplayName' (the packaged copy). Leave it open." `
                @('What does the app show?', 'Settings > Updates: what does it say about updating the app?') | Out-Null
        }
        'A3' {
            if (-not $script:RoundA) { return }
            Check 'A3' 'Install Termote from the packaged app' 'In the app, click Install Termote, confirm, and wait until it finishes (the app says so or moves on).' `
                @('What did the app show at the end? Anything blocked (Smart App Control, SmartScreen)?') | Out-Null
        }
        'A4' {
            if (-not $script:RoundA) { return }
            $s = Check 'A4' 'Start Termote and pair from the packaged app' 'In the app, start Termote if it offers to, and let it connect (it pairs itself). Wait until you see the terminals.' `
                @() @('Does the app show the terminals?')
            $dev = Invoke-Termote @('devices') 20
            Add-Record 'A4b' 'Paired devices, seen from outside' ([ordered]@{ 'termote devices' = ($dev.Out -replace '\s+', ' ') })
        }
        'A5' {
            if (-not $script:RoundA) { return }
            # The password is never printed here (an agent may read this output):
            # the user compares it in a terminal of their own.
            Check 'A5' "Phone page's password" "In the app, open the page that shows how to open Termote on your phone (it shows the password). In a terminal of your own, run: termote show-password" `
                @() @('Does the password in the app equal the one termote show-password printed in your terminal?') | Out-Null
        }
        'A6' { if ($script:RoundA) { Invoke-OptionsChecks 'A' } }
        'A10' {
            if (-not $script:RoundA) { return }
            Check 'A10' 'Restart from the packaged app' 'In the app, restart Termote (its Restart action).' @() @('Did the app reconnect?') | Out-Null
        }
        'A11' {
            if (-not $script:RoundA) { return }
            $d = Downgrade-Outside
            Add-Record 'A11a' "Server downgraded to $OldVersion from outside" ([ordered]@{ result = $d })
            Check 'A11' 'Update server from the packaged app' "In the app, update the server (Update server / Update server and app, as it offers it; if it offers nothing, reopen Settings > Updates). Wait until it is back." `
                @('What did the app offer and say (any warning)?') | Out-Null
        }
        'B0' {
            Say "`n=== B0 a zip-installed, running server (installed outside the package) ===" 'Cyan'
            Stop-DesktopCopies
            if (-not (Reset-Cli 'Round B starts from a server installed outside the package.')) { Say '  keeping the existing install for round B' 'Yellow' }
            if (-not (Get-TermoteExe)) {
                $r = Install-CliOutside $OldVersion
                Add-Record 'B0a' "Installed $OldVersion outside" ([ordered]@{ installer = "exit $($r.Code)" })
            }
            if (-not (Get-SpikePackage)) { Install-Package 'v1' }
            $r = Invoke-Termote @('start') 180
            Add-Record 'B0b' 'termote start (outside, default options: web port on)' ([ordered]@{ start = "exit $($r.Code)" })
            $script:Last = $null
            $script:Last = Get-Snapshot 'B0'
            Add-Record 'B0' 'Baseline with the outside install running' ([ordered]@{}) $script:Last
        }
        'B1' {
            Check 'B1' 'Packaged app pairs with the outside server' "Open '$DisplayName' from Start (it may need to pair with this computer's server again). Wait until you see the terminals." `
                @() @('Does the app show the terminals?') | Out-Null
        }
        'B2' { Invoke-OptionsChecks 'B' }
        'B5' {
            Check 'B5' 'Restart from the packaged app (outside install)' 'In the app, restart Termote.' @() @('Did the app reconnect?') | Out-Null
        }
        'B6' {
            $cur = Join-Path $env:LOCALAPPDATA 'termote\current.txt'
            if ((Test-Path -LiteralPath $cur) -and (([string](Get-Content -LiteralPath $cur -Raw)).Trim() -eq $Version)) {
                $d = Downgrade-Outside
                Add-Record 'B6a' "Server downgraded to $OldVersion from outside" ([ordered]@{ result = $d })
            }
            Check 'B6' 'Update server from the packaged app (outside install)' 'In the app, update the server. Wait until it is back.' `
                @('What did the app offer and say (any warning)?') | Out-Null
        }
        'W1' {
            Say "`n=== W1 WSL target ===" 'Cyan'
            if (-not (Ask-YesNo 'Do you have a WSL distro to test with (skip = n)?')) { Add-Record 'W1' 'WSL target' ([ordered]@{ skipped = 'no WSL distro' }); return }
            $distro = Ask-Text 'Its name (as wsl -l shows it)'
            Wait-User "In the packaged app, add or open the WSL target '$distro' (install and start Termote there if it asks), until you see its terminals."
            $ps = Invoke-Exe "$env:SystemRoot\System32\wsl.exe" @('-d', $distro, '--', 'sh', '-c', 'pgrep -af "[t]ermote desktop-link" || echo none') 30
            $data = [ordered]@{
                'works in the app'        = Ask-YesNo 'Does the WSL target show its terminals in the app?'
                'desktop-link in distro'  = ($ps.Out -replace '\s+', ' ')
            }
            $snap = Get-Snapshot 'W1'
            Add-Record 'W1' 'WSL target from the packaged app' $data $snap
        }
        'B7' {
            $d = Downgrade-Outside
            Add-Record 'B7a' "Server downgraded to $OldVersion from outside" ([ordered]@{ result = $d })
            Say "`n=== B7 package update while the server updates ===" 'Cyan'
            Wait-User "In the packaged app, start the server update. As soon as it starts, come back here and press Enter: the script installs a newer package version right away (closing the app)."
            Install-Package 'next'
            Say '  waiting 90 s for the server update to finish...'
            Start-Sleep 90
            Check 'B7' 'After a package update during the server update' "Open '$DisplayName' from Start again." `
                @('What happened in the app (and to the server update)?') @('Does the app show the terminals?') | Out-Null
        }
        'B8' {
            Say "`n=== B8 package removal ===" 'Cyan'
            Stop-DesktopCopies
            Remove-Package
            Start-Sleep 5
            $s = Check 'B8' 'After removing the package' '' @() @()
            $pw = Get-Password
            $port = Port-Of $s
            $login = if ($pw -and $port) { Test-Login $port $pw.user $pw.native } else { 'no web port or password' }
            Add-Record 'B8b' 'Server still serving after removal' ([ordered]@{ 'login with the saved password' = $login; 'where termote (new terminal)' = (Get-FreshShellWhere) })
        }
        'C1' { Invoke-DataOrder 'C1' 'zip' }
        'C2' { Invoke-DataOrder 'C2' 'store' }
        'N1' {
            if (-not (Get-SpikePackage)) { Install-Package 'v1' }
            Check 'N1' 'Notifications, tray, badge, links' "Open '$DisplayName'. Try: a notification (an agent finishing or a test one), the tray icon and its menu, the taskbar badge, and opening a link in the browser." `
                @('Anything that did not work as in the zip copy?') @('Notifications shown?', 'Tray icon and menu work?', 'Taskbar badge shown?', 'Links open in the browser?') | Out-Null
        }
        'END' {
            Say "`nDone. Paste back the whole of:`n  $Summary`nThen run: powershell -ExecutionPolicy Bypass -File .\msix-spike.ps1 -Step Cleanup" 'Green'
        }
    }
}

# Invoke-OptionsChecks runs the start-option changes from the packaged app,
# each checked against the running server from outside.
function Invoke-OptionsChecks([string]$Round) {
    $p = "$Round-opt"
    $s = Check "$p-web" 'Web port on' "In the app, open Termote options, turn the web port ON (LAN off) and apply. Wait until it is back." @() @('Applied without an error?')
    $s = Check "$p-lan" 'LAN on' 'In Termote options, turn LAN ON and apply.' @() @('Applied without an error?')
    $s = Check "$p-lanoff" 'LAN off (restart --lan=false)' 'In Termote options, turn LAN OFF and apply.' @() @('Applied without an error?')
    $before = Get-Password
    $s = Check "$p-fresh" 'New password (--fresh)' 'In Termote options, choose a new password and apply.' @() @('Applied without an error?')
    $after = Get-Password
    $port = Port-Of $s
    $data = [ordered]@{ port = $port; 'password changed (outside view)' = ($before -and $after -and $before.native -ne $after.native) }
    if ($port -and $before) { $data['login with the OLD password'] = Test-Login $port $before.user $before.native }
    if ($port -and $after) { $data['login with the NEW password'] = Test-Login $port $after.user $after.native }
    Add-Record "$p-fresh-login" 'Old password refused, new one accepted, by the running server' $data
    Check "$p-weboff" 'Web port off (restart --web=false)' 'In Termote options, turn the web port OFF and apply.' @() @('Applied without an error?') | Out-Null
    if ($Round -eq 'B') {
        Check "$p-webon" 'Web port back on' 'In Termote options, turn the web port ON again and apply.' @() @('Applied without an error?') | Out-Null
    }
}

# Invoke-DataOrder runs one install order of the zip copy and the Store
# copy, each starting from no desktop data, and tries the zip copy's
# self-update and the setup while the other copy runs.
function Invoke-DataOrder([string]$Id, [string]$First) {
    $state = Load-State
    Say "`n=== $Id app data, $First copy first ===" 'Cyan'
    if (-not (Ask-YesNo "This moves your real desktop app data aside (renamed .spike-backup-*, Cleanup can put it back) and reinstalls the package. Go on?")) {
        Add-Record $Id "App data, $First first" ([ordered]@{ skipped = 'by the user' }); return
    }
    Backup-DesktopData
    Remove-Package
    Install-Package 'v1'
    Reset-ZipCopy
    $zipText = "Run $ZipCopyDir\termote-desktop.exe (the zip copy, $OldVersion) and let it connect to this computer's server."
    $storeText = "Open '$DisplayName' from Start and let it connect to this computer's server."
    $one, $two = if ($First -eq 'zip') { $zipText, $storeText } else { $storeText, $zipText }
    Check "$Id-first" "First copy ($First) running" $one @() @('Connected?') | Out-Null
    Check "$Id-second" 'Second copy started while the first runs' $two @() @('Connected?', 'Did the second copy ask to pair again?') | Out-Null
    Check "$Id-selfupdate" "Zip copy's own update while the Store copy runs" "In the ZIP copy: Settings > Updates, update the app ($OldVersion to the newest). Note what it says." `
        @('What did the zip copy say or do?') | Out-Null
    Wait-User "The script now starts the setup ($Version). Go through it with the Store copy still running, and note what it says. Press Enter to start it."
    (Start-Process -FilePath $state.setupExe -PassThru).WaitForExit()
    Check "$Id-setup" 'Setup while the Store copy runs' '' @('What did the setup say or do? (then uninstall what it installed: Settings > Apps > Termote)') | Out-Null
}

# ---------------------------------------------------------------- Cleanup

# Invoke-Step runs one cleanup step; a failure is reported and the rest still runs.
function Invoke-Step([string]$What, [scriptblock]$Do) {
    try { & $Do } catch { Say "could not $What`: $($_.Exception.Message)" 'Red' }
}

function Step-Cleanup {
    $state = $null
    if (Test-Path -LiteralPath $StateFile) { $state = Load-State }
    Invoke-Step 'stop the desktop copies' { Stop-DesktopCopies }
    # The user's own data first, so nothing below can stop it.
    foreach ($base in @($env:LOCALAPPDATA, $env:APPDATA)) {
        Invoke-Step "restore the desktop data in $base" {
            $backups = @(Get-ChildItem -LiteralPath $base -Directory -Filter '*.spike-backup-*' -ErrorAction SilentlyContinue | Sort-Object Name)
            if ($backups.Count -and (Ask-YesNo "Put your desktop app data back from $($backups[0].FullName) (the oldest backup, from before the spike)?")) {
                $orig = Join-Path $base ($backups[0].Name -replace '\.spike-backup-\d+$', '')
                if (Test-Path -LiteralPath $orig) { Rename-Item -LiteralPath $orig -NewName ((Split-Path $orig -Leaf) + '.spike-after-' + (Get-Date -Format 'yyyyMMddHHmmss')) }
                Rename-Item -LiteralPath $backups[0].FullName -NewName (Split-Path $orig -Leaf)
                Say "restored $orig (later backups and .spike-after-* folders are left for you to delete)"
            }
        }
    }
    Invoke-Step 'remove the test package' {
        foreach ($p in @(Get-AppxPackage -Name $IdentityName -ErrorAction SilentlyContinue)) { Remove-AppxPackage -Package $p.PackageFullName; Say "removed package $($p.PackageFullName)" }
    }
    $certs = @(Get-ChildItem Cert:\CurrentUser\My | Where-Object { $_.FriendlyName -eq 'Termote MSIX spike (delete after)' })
    $thumbs = @($certs | ForEach-Object { $_.Thumbprint })
    if ($state -and $state.thumbprint -and ($thumbs -notcontains $state.thumbprint)) { $thumbs += $state.thumbprint }
    if ($thumbs.Count) {
        $list = ($thumbs | ForEach-Object { "'$_'" }) -join ','
        Say 'removing the certificate from LocalMachine\TrustedPeople (UAC prompt)...'
        Invoke-Step 'remove the certificate from TrustedPeople (run Cleanup again)' {
            Invoke-Elevated "Get-ChildItem Cert:\LocalMachine\TrustedPeople | Where-Object { @($list) -contains `$_.Thumbprint } | Remove-Item"
        }
    }
    foreach ($c in $certs) { Invoke-Step "delete certificate $($c.Thumbprint)" { Remove-Item -LiteralPath "Cert:\CurrentUser\My\$($c.Thumbprint)" -DeleteKey; Say "deleted certificate and key $($c.Thumbprint)" } }
    $cer = Join-Path $WorkDir 'spike-public.cer'
    if (Test-Path -LiteralPath $cer) { Invoke-Step 'delete the .cer' { Remove-Item -LiteralPath $cer } }
    foreach ($p in @((Join-Path $env:APPDATA 'termote-spike-probe'), (Join-Path $env:LOCALAPPDATA 'termote-spike-probe'), $ZipCopyDir, $BuildDir, $PkgDir)) {
        if (Test-Path -LiteralPath $p) { Invoke-Step "remove $p" { Remove-Item -LiteralPath $p -Recurse -Force; Say "removed $p" } }
    }
    Invoke-Step 'remove the probe temp files' { Get-ChildItem -LiteralPath $env:TEMP -Filter 'termote-spike-probe-*' -ErrorAction SilentlyContinue | Remove-Item -Force }
    if (Test-Path 'HKCU:\Software\TermoteSpikeProbe') { Invoke-Step 'remove the probe registry key' { Remove-Item 'HKCU:\Software\TermoteSpikeProbe' -Recurse; Say 'removed HKCU\Software\TermoteSpikeProbe' } }
    if ((Get-TermoteExe) -and (Ask-YesNo 'Also uninstall the Termote CLI the spike installed (termote uninstall --purge)?')) {
        $r = Invoke-Termote @('uninstall', '--purge') 180; Say "uninstall: exit $($r.Code)"
    }
    Say "`nCleaned up. Kept: $ResultsDir (results) and $Downloads (signed release files). Delete $WorkDir when you no longer need them." 'Green'
}

switch ($Step) {
    'Prepare' { Step-Prepare }
    'Run' { Step-Run }
    'Cleanup' { Step-Cleanup }
    'Status' {
        if (Test-Path -LiteralPath $StateFile) { Get-Content -LiteralPath $StateFile -Raw } else { Say 'Not prepared yet: -Step Prepare' }
        Say "Results: $Summary"
    }
}
