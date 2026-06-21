param(
  [string]$Version = "0.1.0"
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Dist = Join-Path $Root "dist"
$Output = Join-Path $Dist "on-the-go-linux-amd64"
$Commit = "dev"

try {
  $GitCommit = git -C $Root rev-parse --short HEAD 2>$null
  if ($LASTEXITCODE -eq 0 -and $GitCommit) {
    $Commit = $GitCommit.Trim()
  }
} catch {
  $Commit = "dev"
}

New-Item -ItemType Directory -Force -Path $Dist | Out-Null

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

Write-Host "Built $Output"
