# Run with: pwsh -NoProfile -File scripts/test-up.ps1
# Exercise the real startup script in a disposable checkout without Docker.
$ErrorActionPreference = 'Stop'
$root = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
$stampFile = Join-Path $root 'tmp/up/build-stamp'

function docker {
  if ($args[0] -eq 'info') {
    return '8589934592'
  }
  if ($args[0] -ne 'compose') { throw "Unexpected Docker command: $args" }
  return $args -join ' '
}

function git {
  # Keep the source fingerprint stable across runs.
  if ($args[0] -eq 'rev-parse') { return 'test-revision' }
}

function Assert-Startup {
  param([string]$Case, [string]$Expected, [switch]$Build)
  $LASTEXITCODE = 0
  $composeArgs = & "$root/scripts/up.ps1" -Build:$Build 6>$null
  if ($composeArgs -ne $Expected) {
    throw "$Case expected '$Expected', got '$composeArgs'"
  }
  if ([System.IO.File]::ReadAllText($stampFile).Trim() -notmatch '^[0-9a-f]{64}$') {
    throw "$Case did not leave a valid build stamp"
  }
  Write-Host "PASS: $Case"
}

Push-Location
try {
  New-Item -ItemType Directory -Path "$root/scripts" | Out-Null
  Copy-Item "$PSScriptRoot/up.ps1" "$root/scripts/up.ps1"
  New-Item -ItemType File -Path "$root/.env" | Out-Null

  $rebuild = 'compose up -d --build --wait'
  Assert-Startup 'missing stamp' $rebuild
  [System.IO.File]::WriteAllText($stampFile, '')
  Assert-Startup 'empty stamp' $rebuild
  Assert-Startup 'matching stamp' 'compose up -d --wait'
  Assert-Startup 'forced build' $rebuild -Build
  [System.IO.File]::WriteAllText($stampFile, 'stale')
  Assert-Startup 'stale stamp' $rebuild
} finally {
  Pop-Location
  if ((Test-Path -LiteralPath $root) -and
      (Split-Path $root -Parent) -eq [System.IO.Path]::GetTempPath().TrimEnd('\', '/') -and
      (Split-Path $root -Leaf) -match '^[0-9a-f-]{36}$') {
    Remove-Item -LiteralPath $root -Recurse -Force
  }
}
