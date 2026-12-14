# Windows side of the performance measurement (docs/performance-measurement.md):
# scripts/perf/measure.mjs runs it from WSL through powershell.exe. It only
# reads processes it is given the root of, and starts, minimizes and stops
# only the copies measure.mjs launched.
#
#   -Action info                          one JSON line: OS, CPU, memory, temp folder
#   -Action launch-app -Exe <path> -DataDir <dir> -Termote <cmd> -Port <n>
#                                         start the desktop app's copy with its own
#                                         %LOCALAPPDATA%/%APPDATA% under DataDir, its
#                                         Termote (TERMOTE_DESKTOP_TERMOTE) and DevTools
#                                         port; prints its PID and start time
#   -Action launch-chrome -Exe <chrome.exe> -DataDir <dir> -Port <n> -Url <url>
#                                         start Chrome on a profile of its own; prints its PID
#                                         and start time
#   -Action minimize|restore -RootPid <n> -RootStart <t>
#                                         minimize or restore that process's main window
#   -Action port-owner -RootPid <n> -RootStart <t> -Port <n>
#                                         whether the listener on 127.0.0.1:<n> is a process
#                                         of that tree (its DevTools, not another run's)
#   -Action stop -RootPid <n> -RootStart <t>
#                                         stop that process and its children
#   -Action sample -RootPid <n> -RootStart <t> -Kind <desktop|chrome> -IntervalSec <s> -DurationSec <s>
#                                         one JSON line per interval: per kind of process
#                                         in the tree under RootPid, its count, private
#                                         working set and commit (MB), and CPU (% of one
#                                         core) over the interval; it ends after
#                                         DurationSec, or once StopFile exists; with
#                                         -TreeFile it also keeps the tree's PIDs and
#                                         start times there, for stop
#
# The output carries process kinds and numbers only: no path, command line,
# user or host name.
param(
  [Parameter(Mandatory = $true)]
  [ValidateSet('info', 'launch-app', 'launch-chrome', 'minimize', 'restore', 'port-owner', 'stop', 'sample')]
  [string]$Action,
  [int]$RootPid,
  # The root's start time as launch-* printed it (milliseconds of FILETIME,
  # UTC, as a string): a PID the system gave to another process since is
  # refused
  [string]$RootStart = '',
  [ValidateSet('desktop', 'chrome')]
  [string]$Kind = 'desktop',
  [string]$Exe,
  [string]$DataDir,
  [string]$Termote,
  [int]$Port,
  [string]$Url,
  [int]$IntervalSec = 10,
  [int]$DurationSec = 600,
  [string]$StopFile,
  # The tree as the sampler last listed it (pid -> start), which stop reads
  # to find the children of a root that ended
  [string]$TreeFile
)
$ErrorActionPreference = 'Stop'

function Out-Json($obj) {
  [Console]::Out.WriteLine(($obj | ConvertTo-Json -Compress -Depth 5))
  [Console]::Out.Flush()
}

# A start time in milliseconds: exact as a JSON number, and the same from
# Win32_Process (microseconds) and Get-Process (100 ns)
function Get-Start($p) { return [long][math]::Floor($p.CreationDate.ToFileTimeUtc() / 10000) }
# A launched process's PID and start time, from the process Start-Process
# returned; one whose identity cannot be read is stopped again, since the
# caller could never stop it
function Out-Launched($p) {
  try {
    $start = [long][math]::Floor($p.StartTime.ToFileTimeUtc() / 10000)
  } catch {
    Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
    throw
  }
  Out-Json @{ pid = $p.Id; start = [string]$start }
}
function Get-LiveStart([int]$id) {
  $p = Get-Process -Id $id -ErrorAction SilentlyContinue
  if (-not $p) { return $null }
  try { return [long][math]::Floor($p.StartTime.ToFileTimeUtc() / 10000) } catch { return $null }
}

# Every process under root (root included), from one listing: id -> process.
# Windows does not give an orphan a new parent and reuses PIDs, so a child
# counts only when it started after its parent, and the root only when it is
# still the process launch-* started. With -Known (pid -> start, the tree a
# sampler listed while the root lived), a root that ended still has its
# children: those whose parent is its PID and that the listing named, by PID
# and start time. A parent PID alone proves nothing: the system may have
# given it to another process, whose children carry it too.
function Get-Tree([int]$root, [hashtable]$Known) {
  $all = Get-CimInstance Win32_Process -Property ProcessId, ParentProcessId, Name, CommandLine, CreationDate
  $children = @{}
  foreach ($p in $all) {
    $key = [int]$p.ParentProcessId
    if (-not $children.ContainsKey($key)) { $children[$key] = New-Object System.Collections.ArrayList }
    [void]$children[$key].Add($p)
  }
  $tree = @{}
  $self = $all | Where-Object { $_.ProcessId -eq $root }
  $queue = New-Object System.Collections.Queue
  if ($self -and [string](Get-Start $self) -eq $RootStart) {
    $queue.Enqueue($self)
  } elseif ($Known -and $children.ContainsKey($root)) {
    foreach ($c in $children[$root]) {
      $id = [int]$c.ProcessId
      if ($Known.ContainsKey($id) -and $Known[$id] -eq [string](Get-Start $c)) { $queue.Enqueue($c) }
    }
  }
  while ($queue.Count -gt 0) {
    $p = $queue.Dequeue()
    $id = [int]$p.ProcessId
    if ($tree.ContainsKey($id)) { continue }
    $tree[$id] = $p
    if ($children.ContainsKey($id)) {
      foreach ($c in $children[$id]) { if ((Get-Start $c) -ge (Get-Start $p)) { $queue.Enqueue($c) } }
    }
  }
  return $tree
}

# The kind a process counts under: the app itself, its link to WSL, or a
# Chromium process by its --type (WebView2's or Chrome's)
function Get-ProcKind($p, [int]$root, [string]$prefix) {
  $name = ([string]$p.Name).ToLowerInvariant()
  $cmd = [string]$p.CommandLine
  if ($name -eq 'msedgewebview2.exe' -or $name -eq 'chrome.exe') {
    if ($cmd -match '--type=(\S+)') {
      $t = $Matches[1].Trim('"')
      if ($t -eq 'utility') {
        if ($cmd -match '--utility-sub-type=network\.') { return "$prefix network" }
        if ($cmd -match '--utility-sub-type=storage\.') { return "$prefix storage" }
        return "$prefix utility"
      }
      if ($t -eq 'gpu-process') { return "$prefix gpu" }
      return "$prefix $t"
    }
    return "$prefix browser"
  }
  if ([int]$p.ProcessId -eq $root) { return 'app' }
  if ($name -eq 'cmd.exe' -or $name -eq 'wsl.exe' -or $name -eq 'conhost.exe') { return 'link (wsl.exe)' }
  # The file name only, which names a program and no user or path
  return "other ($name)"
}

switch ($Action) {
  'info' {
    $os = Get-CimInstance Win32_OperatingSystem
    $cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
    Out-Json @{
      os = "$($os.Caption) $($os.Version)".Trim()
      cpu = ([string]$cpu.Name).Trim()
      logicalCpus = [Environment]::ProcessorCount
      memoryGB = [math]::Round($os.TotalVisibleMemorySize / 1MB, 1)
      # Where measure.mjs puts the app's copy and the profiles: this user's
      # own temporary folder, which other users cannot read
      temp = [IO.Path]::GetTempPath()
    }
  }
  'launch-app' {
    foreach ($d in @("$DataDir\Local\termote-desktop", "$DataDir\Roaming")) { New-Item -ItemType Directory -Force -Path $d | Out-Null }
    # Its target saved as this computer (the Termote below): with none saved
    # and the WSL distros listed too, the app waits on "Choose a Termote"
    [IO.File]::WriteAllText("$DataDir\Local\termote-desktop\settings.json", '{"target":"local"}')
    # Its own config dir (instance lock, target, cookies) and WebView2 data
    # folder: never the user's own copy of the app
    $env:LOCALAPPDATA = "$DataDir\Local"
    $env:APPDATA = "$DataDir\Roaming"
    $env:TERMOTE_DESKTOP_TERMOTE = $Termote
    $env:TERMOTE_DESKTOP_DEVTOOLS_PORT = [string]$Port
    $p = Start-Process -FilePath $Exe -WorkingDirectory (Split-Path $Exe) -PassThru
    Out-Launched $p
  }
  'launch-chrome' {
    New-Item -ItemType Directory -Force -Path $DataDir | Out-Null
    $chromeArgs = @(
      "--user-data-dir=`"$DataDir`"", "--remote-debugging-port=$Port", '--remote-debugging-address=127.0.0.1',
      '--no-first-run', '--no-default-browser-check', '--disable-sync', '--disable-extensions',
      '--disable-background-networking',
      # Chrome counts a window other windows cover as hidden and stops
      # drawing it: S4 measures the PWA as shown, as the app's window is
      '--disable-features=CalculateNativeWinOcclusion', '--disable-backgrounding-occluded-windows',
      '--new-window', $Url
    )
    $p = Start-Process -FilePath $Exe -ArgumentList $chromeArgs -PassThru
    Out-Launched $p
  }
  { $_ -eq 'minimize' -or $_ -eq 'restore' } {
    Add-Type -Namespace PerfWin -Name Native -MemberDefinition @'
[DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr hWnd, int nCmdShow);
[DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc cb, System.IntPtr lParam);
[DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(System.IntPtr hWnd, out uint pid);
[DllImport("user32.dll")] public static extern bool IsWindowVisible(System.IntPtr hWnd);
[DllImport("user32.dll")] public static extern System.IntPtr GetWindow(System.IntPtr hWnd, uint cmd);
public delegate bool EnumProc(System.IntPtr hWnd, System.IntPtr lParam);
'@
    $cmd = if ($Action -eq 'minimize') { 6 } else { 9 }
    $script:found = 0
    # Still the process launched: a PID the system gave again is left alone
    $self = Get-CimInstance Win32_Process -Filter "ProcessId = $RootPid" -Property ProcessId, CreationDate
    if (-not $self -or [string](Get-Start $self) -ne $RootStart) {
      Out-Json @{ windows = 0 }
      return
    }
    # Every visible top-level window of the process (the app's main window)
    $cb = [PerfWin.Native+EnumProc] {
      param($h, $l)
      $wpid = [uint32]0
      [void][PerfWin.Native]::GetWindowThreadProcessId($h, [ref]$wpid)
      if ($wpid -eq $RootPid -and [PerfWin.Native]::IsWindowVisible($h) -and [PerfWin.Native]::GetWindow($h, 4) -eq [IntPtr]::Zero) {
        [void][PerfWin.Native]::ShowWindow($h, $cmd)
        $script:found++
      }
      return $true
    }
    [void][PerfWin.Native]::EnumWindows($cb, [IntPtr]::Zero)
    Out-Json @{ windows = $script:found }
  }
  'port-owner' {
    $tree = Get-Tree $RootPid
    $owners = @(Get-NetTCPConnection -State Listen -LocalPort $Port -ErrorAction SilentlyContinue | ForEach-Object { [int]$_.OwningProcess })
    $ours = $owners.Count -gt 0
    foreach ($o in $owners) { if (-not $tree.ContainsKey($o)) { $ours = $false } }
    Out-Json @{ ours = $ours }
  }
  'stop' {
    # The whole tree is listed before any of it stops (a child whose parent
    # ended is still found), and stopped by force: closing the app's window
    # only hides it to the tray
    # A PID whose process is no longer the one listed (it ended, and the
    # system gave the PID to another) is left alone
    # A root that ended before its children: those the sampler listed are
    # still stopped
    $known = @{}
    if ($TreeFile -and (Test-Path -LiteralPath $TreeFile)) {
      foreach ($k in (Get-Content -LiteralPath $TreeFile -Raw | ConvertFrom-Json)) { $known[[int]$k.pid] = [string]$k.start }
    }
    $tree = Get-Tree $RootPid -Known $known
    $owned = @($tree.Keys | Where-Object { (Get-LiveStart $_) -eq (Get-Start $tree[$_]) })
    foreach ($id in $owned) { Stop-Process -Id $id -Force -ErrorAction SilentlyContinue }
    $left = @()
    for ($i = 0; $i -lt 20; $i++) {
      $left = @($owned | Where-Object { (Get-LiveStart $_) -eq (Get-Start $tree[$_]) })
      if ($left.Count -eq 0) { break }
      Start-Sleep -Milliseconds 250
    }
    # The survivors by PID and start time: the caller stops each again as a
    # root of its own (this root may be gone by then)
    Out-Json @{ stopped = $owned.Count - $left.Count; left = @($left | ForEach-Object { @{ pid = $_; start = [string](Get-Start $tree[$_]) } }) }
  }
  'sample' {
    $prefix = if ($Kind -eq 'chrome') { 'chrome' } else { 'webview2' }
    $lastCpu = @{}
    $lastAt = Get-Date
    $end = $lastAt.AddSeconds($DurationSec)
    $first = $true
    $tree = @{}
    while ($true) {
      # The interval runs from here: listing the tree and reading the
      # counters take part of it, not extra time after it
      $tick = Get-Date
      # The tree is listed again at every sample: a renderer started since
      # the last one is in it, and a PID now another process's is not (its
      # start time no longer matches)
      $tree = Get-Tree $RootPid
      if ($tree.Count -eq 0) { Out-Json @{ error = 'gone' }; exit 1 }
      if ($TreeFile) {
        $list = @($tree.Keys | ForEach-Object { @{ pid = $_; start = [string](Get-Start $tree[$_]) } })
        Set-Content -LiteralPath "$TreeFile.tmp" -Value (ConvertTo-Json -InputObject $list -Compress) -Encoding ASCII
        Move-Item -LiteralPath "$TreeFile.tmp" -Destination $TreeFile -Force
      }
      # Private working set: what Task Manager's Memory column shows (raw:
      # a byte count, without the formatted class's second sample)
      $ws = @{}
      $ids = ($tree.Keys | ForEach-Object { "IDProcess=$_" }) -join ' OR '
      foreach ($r in (Get-CimInstance Win32_PerfRawData_PerfProc_Process -Filter $ids -Property IDProcess, WorkingSetPrivate)) {
        $ws[[int]$r.IDProcess] = [double]$r.WorkingSetPrivate
      }
      $now = Get-Date
      $secs = ($now - $lastAt).TotalSeconds
      $rows = @{}
      $cpuNow = @{}
      foreach ($id in $tree.Keys) {
        $p = $tree[$id]
        $k = Get-ProcKind $p $RootPid $prefix
        $proc = Get-Process -Id $id -ErrorAction SilentlyContinue
        if (-not $proc) { continue }
        $cpu = 0.0
        try { $cpu = $proc.TotalProcessorTime.TotalSeconds } catch { }
        # Keyed by PID and start time: a PID a new renderer took over starts
        # a new baseline (its memory still counts from this sample)
        $key = "${id}:$(Get-Start $p)"
        $cpuNow[$key] = $cpu
        if (-not $rows.ContainsKey($k)) { $rows[$k] = @{ count = 0; privateMB = 0.0; commitMB = 0.0; cpuPct = 0.0 } }
        $row = $rows[$k]
        $row.count++
        if ($ws.ContainsKey($id)) { $row.privateMB += $ws[$id] / 1MB }
        $row.commitMB += $proc.PrivateMemorySize64 / 1MB
        if (-not $first -and $lastCpu.ContainsKey($key) -and $secs -gt 0) {
          $row.cpuPct += [math]::Max(0.0, ($cpu - $lastCpu[$key]) / $secs * 100)
        }
      }
      foreach ($r in $rows.Values) {
        $r.privateMB = [math]::Round($r.privateMB, 1)
        $r.commitMB = [math]::Round($r.commitMB, 1)
        $r.cpuPct = [math]::Round($r.cpuPct, 2)
      }
      if (-not $first) { Out-Json @{ t = [int64]([DateTimeOffset]$now).ToUnixTimeMilliseconds(); kinds = $rows } }
      $first = $false
      $lastCpu = $cpuNow
      $lastAt = $now
      if ($now -ge $end -or ($StopFile -and (Test-Path -LiteralPath $StopFile))) { break }
      Start-Sleep -Milliseconds ([math]::Max(100, $IntervalSec * 1000 - ((Get-Date) - $tick).TotalMilliseconds))
    }
  }
}
