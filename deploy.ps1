param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('docker', 'podman')]
    [string]$Provider
)

$ErrorActionPreference = 'Stop'
if (-not (Get-Command $Provider -CommandType Application -ErrorAction SilentlyContinue)) {
    throw 'Selected container provider is not installed or not in PATH.'
}
if ([string]::IsNullOrEmpty($env:SEED_PASSWORD) -or $env:SEED_PASSWORD.Length -lt 12) {
    throw 'Set SEED_PASSWORD in the environment to at least 12 characters.'
}

Push-Location $PSScriptRoot
try {
    & $Provider compose version 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Compose is unavailable for the selected provider.' }
    & $Provider compose -f compose.yaml config --quiet 2>$null | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Compose configuration validation failed; check .env and provider compatibility.' }
    & $Provider compose -f compose.yaml up --build -d
    if ($LASTEXITCODE -ne 0) { throw 'Compose deployment failed.' }
} finally {
    Pop-Location
}
