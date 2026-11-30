# ProxVN client installer for Windows
#   irm https://__SITE_DOMAIN__/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$base = if ($env:PROXVN_BASE) { $env:PROXVN_BASE } else { 'https://__SITE_DOMAIN__' }
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

if (-not [Environment]::Is64BitOperatingSystem) { throw 'ProxVN chỉ hỗ trợ Windows 64-bit' }
$dir = Join-Path $env:LOCALAPPDATA 'ProxVN'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $dir 'proxvn.exe'
$file = 'proxvn-windows-amd64.exe'

Write-Host ''
Write-Host '  ProxVN Tunnel — đang cài đặt cho Windows' -ForegroundColor Cyan
$ProgressPreference = 'SilentlyContinue'
Invoke-WebRequest -UseBasicParsing -Uri "$base/bin/client/$file" -OutFile "$exe.download"

try {
  $sums = (Invoke-WebRequest -UseBasicParsing -Uri "$base/bin/SHA256SUMS-client.txt").Content
  $line = ($sums -split "`n") | Where-Object { $_ -match " $([regex]::Escape($file))\s*$" } | Select-Object -First 1
  if ($line) {
    $want = ($line -split '\s+')[0].ToLower()
    $got = (Get-FileHash "$exe.download" -Algorithm SHA256).Hash.ToLower()
    if ($want -ne $got) { Remove-Item "$exe.download"; throw 'Checksum không khớp — file tải về có thể bị hỏng' }
    Write-Host '  Đã kiểm tra checksum SHA-256'
  }
} catch [System.Net.WebException] { }

Move-Item -Force "$exe.download" $exe
Unblock-File $exe -ErrorAction SilentlyContinue

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
  [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
  $env:Path = "$env:Path;$dir"
  Write-Host "  Đã thêm $dir vào PATH (mở cửa sổ mới để dùng)"
}

Write-Host "  Đã cài: $exe" -ForegroundColor Green
Write-Host ''
Write-Host '  Bắt đầu:'
Write-Host '    proxvn                 # hướng dẫn từng bước'
Write-Host '    proxvn http 3000       # web -> https://xxx.__HTTP_DOMAIN__'
Write-Host '    proxvn tcp 3389        # Remote Desktop'
Write-Host ''
Write-Host "  Tài liệu: $base/docs/"
