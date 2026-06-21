param(
  [string]$Version = ""
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Dist = Join-Path $Root "dist"
$Commit = "dev"

try {
  $GitCommit = git -C $Root rev-parse --short HEAD 2>$null
  if ($LASTEXITCODE -eq 0 -and $GitCommit) {
    $Commit = $GitCommit.Trim()
  }
} catch {
  $Commit = "dev"
}

if ([string]::IsNullOrWhiteSpace($Version)) {
  try {
    $GitTag = git -C $Root describe --tags --exact-match 2>$null
    if ($LASTEXITCODE -eq 0 -and $GitTag) {
      $Version = $GitTag.Trim()
    }
  } catch {
    $Version = ""
  }
}

if ([string]::IsNullOrWhiteSpace($Version)) {
  try {
    $GitTag = git -C $Root describe --tags --abbrev=0 2>$null
    if ($LASTEXITCODE -eq 0 -and $GitTag) {
      $Version = ($GitTag.Trim() + "-dev")
    }
  } catch {
    $Version = ""
  }
}

if ([string]::IsNullOrWhiteSpace($Version)) {
  $Version = "v0.0.0"
}

if ($Version.StartsWith("V")) {
  $Version = "v" + $Version.Substring(1)
} elseif (-not $Version.StartsWith("v")) {
  $Version = "v$Version"
}

New-Item -ItemType Directory -Force -Path $Dist | Out-Null
$OutputName = "on-the-go-$Version-linux-amd64"
$Output = Join-Path $Dist $OutputName

$oldGOOS = $env:GOOS
$oldGOARCH = $env:GOARCH
$oldCGO = $env:CGO_ENABLED
$pushed = $false
try {
  Push-Location $Root
  $pushed = $true
  go test ./...
  if ($LASTEXITCODE -ne 0) {
    throw "go test failed"
  }

  $env:GOOS = "linux"
  $env:GOARCH = "amd64"
  $env:CGO_ENABLED = "0"

  go build -trimpath -ldflags "-s -w -X main.version=$Version -X main.commit=$Commit" -o $Output .
  if ($LASTEXITCODE -ne 0) {
    throw "go build failed"
  }
  Pop-Location
  $pushed = $false
} finally {
  if ($pushed) {
    Pop-Location -ErrorAction SilentlyContinue
  }
  $env:GOOS = $oldGOOS
  $env:GOARCH = $oldGOARCH
  $env:CGO_ENABLED = $oldCGO
}

Write-Host "Built $Output ($Version)"
