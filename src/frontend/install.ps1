# ProxVN client installer for Windows (PowerShell 5.1+)
#   irm https://__SITE_DOMAIN__/install.ps1 | iex
#   powershell -NoProfile -ExecutionPolicy Bypass -File install.ps1
# Keep this file ASCII-only: Windows PowerShell 5.1 reads BOM-less files with
# the ANSI code page, so UTF-8 text would break string literals under -File.
# Vietnamese messages are stored as \uXXXX escapes and decoded at runtime.
$ErrorActionPreference = 'Stop'
$lang = if ($env:PROXVN_LANG) { $env:PROXVN_LANG } else { (Get-Culture).Name }
$vi = $lang -like 'vi*'
function L([string]$en, [string]$vn) { if ($vi) { [regex]::Unescape($vn) } else { $en } }

$base = if ($env:PROXVN_BASE) { $env:PROXVN_BASE } else { 'https://__SITE_DOMAIN__' }
$base = $base.TrimEnd('/')
$sourceUri = $null
if (-not [Uri]::TryCreate($base, [UriKind]::Absolute, [ref]$sourceUri) -or $sourceUri.Scheme -ne 'https' -or $sourceUri.Query -or $sourceUri.Fragment) {
  throw (L 'The download source must be a valid HTTPS URL' 'Ngu\u1ed3n t\u1ea3i ph\u1ea3i l\u00e0 \u0111\u1ecba ch\u1ec9 HTTPS h\u1ee3p l\u1ec7')
}
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

if (-not [Environment]::Is64BitOperatingSystem) { throw (L 'ProxVN supports 64-bit Windows only' 'ProxVN ch\u1ec9 h\u1ed7 tr\u1ee3 Windows 64-bit') }
$dir = Join-Path $env:LOCALAPPDATA 'ProxVN'
$exe = Join-Path $dir 'proxvn.exe'
$file = 'proxvn-windows-amd64.exe'
$temporary = Join-Path ([IO.Path]::GetTempPath()) ('proxvn-' + [Guid]::NewGuid().ToString('N'))
$download = Join-Path $temporary $file

Write-Host ''
Write-Host (L '  ProxVN Tunnel - installing for Windows' '  ProxVN Tunnel - \u0111ang c\u00e0i \u0111\u1eb7t cho Windows') -ForegroundColor Cyan
$ProgressPreference = 'SilentlyContinue'
try {
  New-Item -ItemType Directory -Path $temporary | Out-Null
  # Use the canonical HTTPS source and reject redirects, including TLS downgrades.
  $sums = (Invoke-WebRequest -UseBasicParsing -MaximumRedirection 0 -TimeoutSec 300 -Uri "$base/bin/SHA256SUMS-client.txt").Content
  if ($sums -is [byte[]]) { $sums = [Text.Encoding]::ASCII.GetString($sums) }
  $escapedFile = [regex]::Escape($file)
  $entries = @($sums -split '\r?\n' | Where-Object { $_ -match ("\s\*?" + $escapedFile + '\s*$') })
  if ($entries.Count -ne 1 -or $entries[0] -notmatch ('^(?<hash>[0-9a-fA-F]{64})[ \t]+\*?' + $escapedFile + '[ \t]*$')) {
    throw ((L 'SHA-256 checksum for {0} is missing or invalid' 'Checksum SHA-256 cho {0} b\u1ecb thi\u1ebfu ho\u1eb7c kh\u00f4ng h\u1ee3p l\u1ec7') -f $file)
  }
  $want = $Matches['hash'].ToLowerInvariant()
  # The expected hash in the query gives every release its own URL, so a CDN
  # copy of the previous binary can never be served against the new checksums.
  Invoke-WebRequest -UseBasicParsing -MaximumRedirection 0 -TimeoutSec 300 -Uri "$base/bin/client/${file}?sha256=$want" -OutFile $download
  $got = (Get-FileHash $download -Algorithm SHA256).Hash.ToLowerInvariant()
  if ($want -ne $got) { throw (L 'Checksum mismatch - the download may be corrupted' 'Checksum kh\u00f4ng kh\u1edbp - file t\u1ea3i v\u1ec1 c\u00f3 th\u1ec3 b\u1ecb h\u1ecfng') }
  Write-Host (L '  SHA-256 checksum verified' '  \u0110\u00e3 ki\u1ec3m tra checksum SHA-256')
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  Move-Item -Force $download $exe
} finally {
  if (Test-Path -LiteralPath $temporary) { Remove-Item -LiteralPath $temporary -Recurse -Force }
}
Unblock-File $exe -ErrorAction SilentlyContinue

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
  $newPath = if ($userPath) { $userPath.TrimEnd(';') + ';' + $dir } else { $dir }
  [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
  $env:Path = "$env:Path;$dir"
  Write-Host ((L '  Added {0} to PATH (open a new window to use it)' '  \u0110\u00e3 th\u00eam {0} v\u00e0o PATH (m\u1edf c\u1eeda s\u1ed5 m\u1edbi \u0111\u1ec3 d\u00f9ng)') -f $dir)
}

Write-Host ((L '  Installed: {0}' '  \u0110\u00e3 c\u00e0i: {0}') -f $exe) -ForegroundColor Green
Write-Host (L '  Compatible updates download automatically and apply on the next run. Disable with PROXVN_AUTO_UPDATE=false.' '  T\u1ef1 t\u1ea3i b\u1ea3n t\u01b0\u01a1ng th\u00edch; \u00e1p d\u1ee5ng \u1edf l\u1ea7n ch\u1ea1y ti\u1ebfp theo. T\u1eaft b\u1eb1ng PROXVN_AUTO_UPDATE=false.')
Write-Host ''
Write-Host (L '  Get started:' '  B\u1eaft \u0111\u1ea7u:')
Write-Host (L '    proxvn                 # step-by-step guide' '    proxvn                 # h\u01b0\u1edbng d\u1eabn t\u1eebng b\u01b0\u1edbc')
Write-Host '    proxvn http 3000       # web -> https://xxx.__HTTP_DOMAIN__'
Write-Host '    proxvn tcp 3389        # Remote Desktop'
Write-Host ''
Write-Host ((L '  Docs: {0}' '  T\u00e0i li\u1ec7u: {0}') -f "$base/docs/")
