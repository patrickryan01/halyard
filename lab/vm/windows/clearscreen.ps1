# The Windows 11 evaluation image runs another program's tray in a console window that comes back every few minutes, takes the keyboard and
# covers the app. This minimizes any console window that is not Halyard's, so a screenshot or a key press reaches Halyard.
Add-Type @"
using System; using System.Runtime.InteropServices;
public class W { [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c); }
"@
foreach ($p in Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -match 'Endpoint Tray|^C:\\|Windows PowerShell|Command Prompt' }) { [W]::ShowWindow($p.MainWindowHandle, 6) | Out-Null }
$h = Get-Process halyard -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if ($h) { [W]::ShowWindow($h.MainWindowHandle, 9) | Out-Null }
"cleared"
