<#
.SYNOPSIS
  Start the full TexAu stack in Docker on Windows (PowerShell equivalent of `make up`).

.EXAMPLE
  .\scripts\up.ps1
  .\scripts\up.ps1 -Build
  .\scripts\up.ps1 --build
#>
[CmdletBinding()]
param(
  [switch]$Build,
  [Parameter(ValueFromRemainingArguments = $true)]
  [string[]]$ExtraArgs
)

$ErrorActionPreference = 'Stop'

$Root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Set-Location $Root

$Force = $Build.IsPresent -or ($ExtraArgs -contains '--build')

# --- Docker check ------------------------------------------------------------
docker info *> $null
if ($LASTEXITCODE -ne 0) {
  Write-Error "up: Docker is not running. Start Docker Desktop and run .\scripts\up.ps1 again."
  exit 1
}

# --- .env initialization (mirrors scripts/init-env.sh) -----------------------
$EnvPath = Join-Path $Root '.env'
$EnvExamplePath = Join-Path $Root '.env.example'
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)

$Created = $false
if (-not (Test-Path $EnvPath)) {
  $Created = $true
  if (-not (Test-Path $EnvExamplePath)) {
    Write-Error "init-env: .env.example not found in $Root"
    exit 1
  }
  Copy-Item $EnvExamplePath $EnvPath
}

function Get-EnvValue {
  param([string]$Key)
  if (-not (Test-Path $EnvPath)) { return '' }
  $lines = [System.IO.File]::ReadAllLines($EnvPath)
  $prefix = "$Key="
  $val = ''
  foreach ($line in $lines) {
    if ($line.StartsWith($prefix)) {
      $val = $line.Substring($prefix.Length)
    }
  }
  return $val
}

function Set-EnvValue {
  param([string]$Key, [string]$Value)
  $lines = New-Object System.Collections.Generic.List[string]
  $prefix = "$Key="
  $found = $false
  foreach ($line in [System.IO.File]::ReadAllLines($EnvPath)) {
    if ($line.StartsWith($prefix)) {
      if (-not $found) {
        $lines.Add("$Key=$Value")
        $found = $true
      }
    } else {
      $lines.Add($line)
    }
  }
  if (-not $found) {
    $lines.Add("$Key=$Value")
  }
  [System.IO.File]::WriteAllLines($EnvPath, $lines, $Utf8NoBom)
}

function Set-EnvIfEmpty {
  param([string]$Key, [string]$Value)
  $current = Get-EnvValue -Key $Key
  if ([string]::IsNullOrWhiteSpace($current)) {
    Set-EnvValue -Key $Key -Value $Value
  }
}

function New-RandomHex {
  param([int]$NumBytes)
  $bytes = New-Object byte[] $NumBytes
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  try {
    $rng.GetBytes($bytes)
  } finally {
    $rng.Dispose()
  }
  return ([System.BitConverter]::ToString($bytes) -replace '-', '').ToLowerInvariant()
}

Set-EnvIfEmpty -Key 'JWT_SECRET' -Value (New-RandomHex 32)
Set-EnvIfEmpty -Key 'ENCRYPTION_KEY' -Value (New-RandomHex 16)
Set-EnvIfEmpty -Key 'POSTGRES_PASSWORD' -Value (New-RandomHex 16)
Set-EnvIfEmpty -Key 'REDIS_PASSWORD' -Value (New-RandomHex 16)
Set-EnvIfEmpty -Key 'RABBITMQ_PASSWORD' -Value (New-RandomHex 16)
Set-EnvIfEmpty -Key 'S3_SECRET_ACCESS_KEY' -Value (New-RandomHex 16)
Set-EnvIfEmpty -Key 'WEBHOOK_HMAC_SECRET' -Value (New-RandomHex 32)
Set-EnvIfEmpty -Key 'GRPC_SHARED_SECRET' -Value (New-RandomHex 32)

function Test-ValidOrigin {
  param([string]$Url)
  return ($Url -match '^https?://[^/]+$')
}

function Get-SiblingOrigin {
  param([string]$Origin, [string]$Subdomain)
  $parts = $Origin -split '://', 2
  $scheme = $parts[0]
  $originHost = $parts[1]
  if ($originHost.StartsWith('app.')) {
    $originHost = $originHost.Substring(4)
  }
  return "${scheme}://${Subdomain}.${originHost}"
}

function Read-OriginPrompt {
  param([string]$Prompt, [string]$Default)
  while ($true) {
    $answer = Read-Host "$Prompt [$Default]"
    if ([string]::IsNullOrWhiteSpace($answer)) {
      $answer = $Default
    }
    $answer = $answer.TrimEnd('/')
    if (Test-ValidOrigin $answer) {
      return $answer
    }
    Write-Host "  Enter a URL like https://app.example.com (scheme and host, no path)."
  }
}

$IsInteractive = [Environment]::UserInteractive -and -not [Console]::IsInputRedirected
if ($Created -and ($env:TEXAU_NONINTERACTIVE -ne '1') -and $IsInteractive) {
  Write-Host ""
  Write-Host "Where will people open TexAu?"
  Write-Host "  Press Enter to use it on this computer only (http://localhost:3000)."
  Write-Host "  On a server, enter the public URL of the web app, for example"
  Write-Host "  https://app.example.com. You can change it later in .env."
  $appUrl = (Read-Host "Web app URL [http://localhost:3000]").TrimEnd('/')
  if ($appUrl -and ($appUrl -ne 'http://localhost:3000')) {
    while (-not (Test-ValidOrigin $appUrl)) {
      Write-Host "  Enter a URL like https://app.example.com (scheme and host, no path)."
      $appUrl = (Read-Host "Web app URL").TrimEnd('/')
    }
    $apiUrl = Read-OriginPrompt -Prompt 'Backend (API) URL' -Default (Get-SiblingOrigin $appUrl 'api')
    $filesUrl = Read-OriginPrompt -Prompt 'File download URL (MinIO)' -Default (Get-SiblingOrigin $appUrl 'files')
    Set-EnvValue -Key 'FRONTEND_URL' -Value $appUrl
    Set-EnvValue -Key 'BACKEND_URL' -Value $apiUrl
    Set-EnvValue -Key 'S3_PUBLIC_ENDPOINT' -Value $filesUrl
    Write-Host ""
    Write-Host "Saved to .env. Point those three names at this server through a reverse"
    Write-Host "proxy with TLS (web app -> port 3000, API -> 8080, files -> 9000), then add"
    Write-Host "the proxy's address to TRUSTED_PROXIES. See docs/public/self-hosting.md."
    Write-Host ""
  }
}

if ([string]::IsNullOrWhiteSpace((Get-EnvValue -Key 'OPENROUTER_API_KEY'))) {
  Write-Host "Left for you to set in .env: OPENROUTER_API_KEY"
}

# --- memory check ------------------------------------------------------------
$MinGiB = 6
$MemRaw = (docker info --format '{{.MemTotal}}' 2>$null | Out-String).Trim()
$MemBytes = 0L
[void][long]::TryParse($MemRaw, [ref]$MemBytes)
if ($MemBytes -gt 0 -and ([math]::Floor($MemBytes / 1048576) -lt 5632)) {
  $MemGiB = [math]::Floor(($MemBytes + 536870912) / 1073741824)
  Write-Warning "up: Docker has $MemGiB GB of memory; building the web app needs about $MinGiB GB."
  Write-Warning "    Docker Desktop: Settings > Resources > Memory. Then run .\scripts\up.ps1 again."
  Write-Warning "    To try anyway: `$env:TEXAU_SKIP_MEMORY_CHECK='1'; .\scripts\up.ps1"
  if ($env:TEXAU_SKIP_MEMORY_CHECK -ne '1') {
    exit 1
  }
}

# --- build stamp -------------------------------------------------------------
function Get-Sha256Hex {
  param([string]$Text)
  $sha = [System.Security.Cryptography.SHA256]::Create()
  try {
    $bytes = $Utf8NoBom.GetBytes($Text)
    $hash = $sha.ComputeHash($bytes)
    return ([System.BitConverter]::ToString($hash) -replace '-', '').ToLowerInvariant()
  } finally {
    $sha.Dispose()
  }
}

$stampParts = New-Object System.Collections.Generic.List[string]
foreach ($key in @('EDITION', 'SUPPORT_EMAIL', 'DOCS_URL')) {
  $stampParts.Add("$key=$(Get-EnvValue -Key $key)")
}

$inGit = $false
git rev-parse --is-inside-work-tree *> $null
if ($LASTEXITCODE -eq 0) {
  $inGit = $true
}

if ($inGit) {
  $stampParts.Add((git rev-parse HEAD | Out-String).Trim())
  $stampParts.Add((Get-Sha256Hex ((git status --porcelain=v1 --untracked-files=all | Out-String))))
  $stampParts.Add((Get-Sha256Hex ((git diff HEAD | Out-String))))
} else {
  $stampParts.Add([DateTimeOffset]::UtcNow.ToUnixTimeSeconds().ToString())
}

$StampDir = Join-Path $Root 'tmp\up'
$StampFile = Join-Path $StampDir 'build-stamp'
if (-not (Test-Path $StampDir)) {
  New-Item -ItemType Directory -Path $StampDir -Force | Out-Null
}
$Stamp = Get-Sha256Hex ($stampParts -join "`n")

$ShouldBuild = $Force
if (-not $ShouldBuild) {
  if (-not (Test-Path $StampFile) -or ([System.IO.File]::ReadAllText($StampFile).Trim() -ne $Stamp)) {
    $ShouldBuild = $true
  }
}

if ($ShouldBuild) {
  Write-Host "==> building and starting TexAu (the first build takes several minutes)"
  docker compose up -d --build --wait
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  [System.IO.File]::WriteAllText($StampFile, "$Stamp`n", $Utf8NoBom)
} else {
  Write-Host "==> starting TexAu (no changes since the last build; .\scripts\up.ps1 -Build forces one)"
  docker compose up -d --wait
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

$AppUrlOut = Get-EnvValue -Key 'FRONTEND_URL'
if (-not $AppUrlOut) { $AppUrlOut = 'http://localhost:3000' }
$ApiUrlOut = Get-EnvValue -Key 'BACKEND_URL'
if (-not $ApiUrlOut) { $ApiUrlOut = 'http://localhost:8080' }
$RmqPort = Get-EnvValue -Key 'RABBITMQ_UI_PORT'
if (-not $RmqPort) { $RmqPort = '15672' }
$MinioPort = Get-EnvValue -Key 'MINIO_CONSOLE_PORT'
if (-not $MinioPort) { $MinioPort = '9001' }

Write-Host ""
Write-Host "TexAu is up."
Write-Host "  App:         $AppUrlOut  (the first account you create is the admin)"
Write-Host "  API:         $ApiUrlOut/api/v1"
Write-Host "  RabbitMQ UI: http://localhost:$RmqPort"
Write-Host "  MinIO:       http://localhost:$MinioPort"
Write-Host "  Logs: docker compose logs -f --tail=100    Stop: docker compose down    Force a rebuild: .\scripts\up.ps1 -Build"
