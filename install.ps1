<#
.SYNOPSIS
  Installs wens-nogpu for the current user (no administrator rights needed).
.DESCRIPTION
  Downloads the Windows release zip from github.com/wenslink-os/wens-nogpu,
  verifies its SHA-256 against the release's SHA256SUMS.txt, extracts it to
  %LOCALAPPDATA%\Programs\wens-nogpu, adds that folder to the user PATH and
  adds a Start menu shortcut for the tray app (wens-nogpu-tray.exe).
.PARAMETER Version
  Release tag such as v0.6.0. Default: the latest release.
.PARAMETER Uninstall
  Removes the installed folder, the PATH entry, the Start menu shortcut and
  the "Start with Windows" entry of the tray app.
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File install.ps1
#>
[CmdletBinding()]
param(
  [string]$Version = "latest",
  [switch]$Uninstall
)
$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$Repo = "wenslink-os/wens-nogpu"
$Dest = Join-Path $env:LOCALAPPDATA "Programs\wens-nogpu"
$Shortcut = Join-Path ([Environment]::GetFolderPath("Programs")) "wens-nogpu.lnk"
$RunKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"

# Stops a tray app started from the install folder, so its files can be replaced.
function Stop-InstalledTray {
  $exe = Join-Path $Dest "wens-nogpu-tray.exe"
  Get-Process -Name "wens-nogpu-tray" -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and ($_.Path -ieq $exe) } |
    ForEach-Object {
      Write-Host "Closing the running wens-nogpu tray (pid $($_.Id))."
      Stop-Process -Id $_.Id -Force
      $_.WaitForExit(5000) | Out-Null
    }
}

function Set-UserPath([string]$dir, [bool]$add) {
  $current = [Environment]::GetEnvironmentVariable("Path", "User")
  $parts = @()
  if ($current) { $parts = $current.Split(";") | Where-Object { $_ -and ($_.TrimEnd("\") -ne $dir.TrimEnd("\")) } }
  if ($add) { $parts += $dir }
  [Environment]::SetEnvironmentVariable("Path", ($parts -join ";"), "User")
}

if ($Uninstall) {
  Stop-InstalledTray
  if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
  Set-UserPath $Dest $false
  if (Test-Path $Shortcut) { Remove-Item -Force $Shortcut }
  Remove-ItemProperty -Path $RunKey -Name "wens-nogpu-tray" -ErrorAction SilentlyContinue
  Write-Host "wens-nogpu removed from $Dest, the user PATH, the Start menu and Windows startup."
  Write-Host "Runtimes and settings in $env:LOCALAPPDATA\wens-nogpu were kept; delete that folder to remove them."
  return
}

$headers = @{ "User-Agent" = "wens-nogpu-installer" }
# Resolve the tag without the GitHub REST API (unauthenticated API calls are
# limited to 60 per hour per IP). github.com/<repo>/releases/latest redirects
# to /releases/tag/<tag>; read that redirect instead.
$tag = $Version
if ($Version -eq "latest") {
  $req = [Net.HttpWebRequest]::Create("https://github.com/$Repo/releases/latest")
  $req.AllowAutoRedirect = $false
  $req.UserAgent = "wens-nogpu-installer"
  $resp = $req.GetResponse()
  try { $location = $resp.Headers["Location"] } finally { $resp.Close() }
  if (-not $location -or $location -notmatch "/releases/tag/([^/?#]+)") { throw "Could not find the latest release of $Repo (redirect: $location)" }
  $tag = [Uri]::UnescapeDataString($Matches[1])
}
$zipName = "wens-nogpu-$tag-windows-x64.zip"
$base = "https://github.com/$Repo/releases/download/$tag"

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("wens-nogpu-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  $zipPath = Join-Path $tmp $zipName
  $sumPath = Join-Path $tmp "SHA256SUMS.txt"
  Write-Host "Downloading $zipName ($tag)..."
  Invoke-WebRequest -Uri "$base/$zipName" -OutFile $zipPath -Headers $headers -UseBasicParsing
  Invoke-WebRequest -Uri "$base/SHA256SUMS.txt" -OutFile $sumPath -Headers $headers -UseBasicParsing

  $expected = $null
  foreach ($line in Get-Content $sumPath) {
    $f = $line.Trim() -split "\s+", 2
    if ($f.Count -eq 2 -and $f[1].TrimStart("*") -eq $zipName) { $expected = $f[0].ToLower() }
  }
  if (-not $expected) { throw "SHA256SUMS.txt has no entry for $zipName" }
  $actual = (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLower()
  if ($actual -ne $expected) { throw "SHA-256 mismatch for ${zipName}: expected $expected, got $actual. Nothing was installed." }
  Write-Host "SHA-256 verified: $actual"

  $stage = Join-Path $tmp "extract"
  Expand-Archive -Path $zipPath -DestinationPath $stage
  if (-not (Test-Path (Join-Path $stage "wens-nogpu.exe"))) { throw "wens-nogpu.exe missing from $zipName" }
  Stop-InstalledTray
  if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
  New-Item -ItemType Directory -Force -Path (Split-Path $Dest) | Out-Null
  Move-Item $stage $Dest
  Set-UserPath $Dest $true
  $env:Path = "$env:Path;$Dest"
  & (Join-Path $Dest "wens-nogpu.exe") version
  $trayExe = Join-Path $Dest "wens-nogpu-tray.exe"
  if (Test-Path $trayExe) {
    $lnk = (New-Object -ComObject WScript.Shell).CreateShortcut($Shortcut)
    $lnk.TargetPath = $trayExe
    $lnk.WorkingDirectory = $Dest
    $lnk.Description = "wens-nogpu tray"
    $ico = Join-Path $Dest "wens-nogpu.ico"
    if (Test-Path $ico) { $lnk.IconLocation = $ico }
    $lnk.Save()
    Write-Host "Start menu shortcut: wens-nogpu (opens the tray app)."
  }
  Write-Host "Installed to $Dest and added to your user PATH. Open a new terminal and run: wens-nogpu profile"
}
finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
