# Captures the main window of a process, title bar included, into a PNG:
# sized to -Width x -Height at the window's own scale, then drawn with
# PrintWindow (so another window over it does not show) and cropped to the
# frame DWM draws (without the invisible resize border). Run by
# video/capture/desktop-app.mjs on the copy of the app it launched.
param(
  [Parameter(Mandatory)] [int]$RootPid,
  [int]$Width = 1440,
  [int]$Height = 900,
  [Parameter(Mandatory)] [string]$Out
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class TermoteShot {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr a, int x, int y, int cx, int cy, uint f);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint f);
  [DllImport("dwmapi.dll")] public static extern int DwmGetWindowAttribute(IntPtr h, int a, out RECT r, int s);
}
"@
[TermoteShot]::SetProcessDPIAware() | Out-Null
$window = (Get-Process -Id $RootPid).MainWindowHandle
if ($window -eq [IntPtr]::Zero) { throw "process $RootPid has no window" }
# Restored (not maximized), then sized; SWP_NOZORDER
[TermoteShot]::ShowWindow($window, 9) | Out-Null
$scale = [TermoteShot]::GetDpiForWindow($window) / 96.0
[TermoteShot]::SetWindowPos($window, [IntPtr]::Zero, 40, 40, [int]($Width * $scale), [int]($Height * $scale), 0x0004) | Out-Null
Start-Sleep -Milliseconds 1500
$rect = New-Object TermoteShot+RECT
[TermoteShot]::GetWindowRect($window, [ref]$rect) | Out-Null
# DWMWA_EXTENDED_FRAME_BOUNDS
$frame = New-Object TermoteShot+RECT
[TermoteShot]::DwmGetWindowAttribute($window, 9, [ref]$frame, 16) | Out-Null
$bitmap = New-Object Drawing.Bitmap ($rect.R - $rect.L), ($rect.B - $rect.T)
$graphics = [Drawing.Graphics]::FromImage($bitmap)
$dc = $graphics.GetHdc()
# PW_RENDERFULLCONTENT: WebView2 draws with DirectComposition
$drawn = [TermoteShot]::PrintWindow($window, $dc, 2)
$graphics.ReleaseHdc($dc)
$graphics.Dispose()
if (-not $drawn) { throw 'PrintWindow failed' }
$crop = New-Object Drawing.Rectangle ($frame.L - $rect.L), ($frame.T - $rect.T), ($frame.R - $frame.L), ($frame.B - $frame.T)
$bitmap.Clone($crop, $bitmap.PixelFormat).Save($Out, [Drawing.Imaging.ImageFormat]::Png)
$bitmap.Dispose()
'{0}x{1}' -f $crop.Width, $crop.Height
