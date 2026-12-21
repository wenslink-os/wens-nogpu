<#
.SYNOPSIS
  Installs wens-nogpu for the current user (no administrator rights needed).
.DESCRIPTION
  Downloads the Windows release zip from github.com/wenslink-os/wens-nogpu,
  verifies its SHA-256 against the release's SHA256SUMS.txt, extracts it to
  %LOCALAPPDATA%\Programs\wens-nogpu and adds that folder to the user PATH.
.PARAMETER Version
  Release tag such as v0.6.0. Default: the latest release.
.PARAMETER Uninstall
  Removes the installed folder and the PATH entry.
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

function Set-UserPath([string]$dir, [bool]$add) {
  $current = [Environment]::GetEnvironmentVariable("Path", "User")
  $parts = @()
  if ($current) { $parts = $current.Split(";") | Where-Object { $_ -and ($_.TrimEnd("\") -ne $dir.TrimEnd("\")) } }
  if ($add) { $parts += $dir }
  [Environment]::SetEnvironmentVariable("Path", ($parts -join ";"), "User")
}

if ($Uninstall) {
  if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
  Set-UserPath $Dest $false
  Write-Host "wens-nogpu removed from $Dest and from the user PATH."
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
  if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
  New-Item -ItemType Directory -Force -Path (Split-Path $Dest) | Out-Null
  Move-Item $stage $Dest
  Set-UserPath $Dest $true
  $env:Path = "$env:Path;$Dest"
  & (Join-Path $Dest "wens-nogpu.exe") version
  Write-Host "Installed to $Dest and added to your user PATH. Open a new terminal and run: wens-nogpu profile"
}
finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
