<#
.SYNOPSIS
  Windows PowerShell bootstrap and local sharing helper for BOS API.

.DESCRIPTION
  Checks Docker Desktop availability (offering winget installation or automatic
  startup), initializes deploy/stack.env when missing, builds and starts the
  local Docker Compose stack, and optionally exposes it over a free Cloudflare
  Tunnel HTTPS URL.

.EXAMPLE
  .\install.ps1
.EXAMPLE
  .\install.ps1 -Share
.EXAMPLE
  .\install.ps1 -ShareUrl
.EXAMPLE
  .\install.ps1 -ShareStop
#>
[CmdletBinding()]
param(
  [switch]$Share,
  [switch]$ShareUrl,
  [switch]$ShareStop,
  [switch]$Status,
  [switch]$Down
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$RepoDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$DeployDir = Join-Path $RepoDir 'deploy'
$EnvFile = Join-Path $DeployDir 'stack.env'
$ComposeFile = Join-Path $DeployDir 'docker-compose.yml'
$TunnelFlag = Join-Path $DeployDir 'tunnel.enabled'

function New-RandomHex {
  param([int]$Bytes = 24)
  $buffer = New-Object byte[] $Bytes
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  try { $rng.GetBytes($buffer) } finally { $rng.Dispose() }
  return ([System.BitConverter]::ToString($buffer) -replace '-', '').ToLowerInvariant()
}

function New-RandomBase64 {
  param([int]$Bytes = 32)
  $buffer = New-Object byte[] $Bytes
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  try { $rng.GetBytes($buffer) } finally { $rng.Dispose() }
  return [System.Convert]::ToBase64String($buffer)
}

function Get-EnvSetting {
  param(
    [string]$Key,
    [string]$Default = ''
  )
  if (-not (Test-Path -LiteralPath $EnvFile)) {
    return $Default
  }
  $value = $Default
  foreach ($line in Get-Content -LiteralPath $EnvFile) {
    if ($line -match "^$([regex]::Escape($Key))=(.*)$") {
      $raw = $Matches[1].Trim()
      $raw = ($raw -split '\s+#', 2)[0].Trim()
      if (($raw.StartsWith('"') -and $raw.EndsWith('"')) -or ($raw.StartsWith("'") -and $raw.EndsWith("'"))) {
        $raw = $raw.Substring(1, $raw.Length - 2)
      }
      $value = $raw
    }
  }
  return $value
}

function Test-DockerReady {
  if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    return $false
  }
  & docker info *> $null
  return ($LASTEXITCODE -eq 0)
}

function Ensure-DockerReady {
  if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    Write-Host 'Docker Desktop is not installed or not on PATH.' -ForegroundColor Yellow
    if (Get-Command winget -ErrorAction SilentlyContinue) {
      $answer = Read-Host 'Install Docker Desktop via winget now? [y/N]'
      if ($answer -match '^(y|yes)$') {
        Write-Host 'Installing Docker Desktop via winget...'
        & winget install -e --id Docker.DockerDesktop --accept-package-agreements --accept-source-agreements
        if ($LASTEXITCODE -ne 0) {
          throw 'Docker Desktop installation failed. Install it manually from https://docs.docker.com/desktop/setup/install/windows-install/'
        }
        Write-Host 'Docker Desktop installed. Launch Docker Desktop (enable WSL2 if prompted), reopen PowerShell, and rerun .\install.ps1.' -ForegroundColor Green
        exit 0
      }
    }
    throw 'Install Docker Desktop (with WSL2) from https://docs.docker.com/desktop/setup/install/windows-install/ and rerun .\install.ps1.'
  }

  if (-not (Test-DockerReady)) {
    $desktopExe = Join-Path $env:ProgramFiles 'Docker\Docker\Docker Desktop.exe'
    if (Test-Path -LiteralPath $desktopExe) {
      Write-Host 'Docker Desktop is not running. Starting Docker Desktop...'
      Start-Process -FilePath $desktopExe | Out-Null
      $elapsed = 0
      while ($elapsed -lt 90) {
        if (Test-DockerReady) {
          Write-Host 'Docker daemon is ready.' -ForegroundColor Green
          break
        }
        Start-Sleep -Seconds 3
        $elapsed += 3
      }
    }
    if (-not (Test-DockerReady)) {
      throw 'Cannot access the Docker daemon. Start Docker Desktop, wait until it is ready, and rerun .\install.ps1.'
    }
  }

  & docker compose version *> $null
  if ($LASTEXITCODE -ne 0) {
    throw 'Docker Compose v2 is unavailable. Update Docker Desktop and retry.'
  }
}

function Initialize-EnvFile {
  if (Test-Path -LiteralPath $EnvFile) {
    Write-Host "Using existing $EnvFile"
    return
  }
  $mysqlPassword = New-RandomHex -Bytes 24
  $mysqlRootPassword = New-RandomHex -Bytes 24
  $redisPassword = New-RandomHex -Bytes 24
  $jwtKey = New-RandomHex -Bytes 32
  $encryptionKey = New-RandomBase64 -Bytes 32
  $adminPassword = New-RandomHex -Bytes 24

  $content = @"
BOSAPI_PORT=18080
BOS_WEB_DELIVERY=go
BOS_WEB_ROOT=/var/www/bosapi
MYSQL_DATABASE=bosapi
MYSQL_USER=bosapi
MYSQL_PASSWORD=$mysqlPassword
MYSQL_ROOT_PASSWORD=$mysqlRootPassword
REDIS_PASSWORD=$redisPassword
BOS_JWT_SIGNING_KEY=$jwtKey
BOS_ENCRYPTION_KEY=$encryptionKey
BOS_ADMIN_EMAIL=admin@bosapi.local
BOS_ADMIN_PASSWORD=$adminPassword
BOS_ENFORCE_ADMIN_MFA=false
BOS_ALLOWED_UPSTREAM_HOSTS=
# Operator-supplied client required for Gemini subscription sign-in and refresh.
BOS_GEMINI_OAUTH_CLIENT_ID=
BOS_GEMINI_OAUTH_CLIENT_SECRET=
# Operator-supplied client required for Antigravity subscription sign-in and refresh.
BOS_ANTIGRAVITY_OAUTH_CLIENT_ID=
BOS_ANTIGRAVITY_OAUTH_CLIENT_SECRET=
TZ=UTC
"@
  [System.IO.File]::WriteAllText($EnvFile, $content, (New-Object System.Text.UTF8Encoding($false)))
  Write-Host "Created $EnvFile" -ForegroundColor Green
  Write-Host "Keep $EnvFile and its encryption key across restarts."
  Write-Host "Initial administrator credentials: BOS_ADMIN_EMAIL and BOS_ADMIN_PASSWORD in $EnvFile"
}

function Get-TunnelToken {
  if ($env:BOS_CLOUDFLARE_TUNNEL_TOKEN) {
    return $env:BOS_CLOUDFLARE_TUNNEL_TOKEN
  }
  return (Get-EnvSetting -Key 'BOS_CLOUDFLARE_TUNNEL_TOKEN' -Default '')
}

function Get-ComposeBaseArgs {
  $argsList = @('compose', '--env-file', $EnvFile, '-f', $ComposeFile)
  if (Test-Path -LiteralPath $TunnelFlag) {
    if (Get-TunnelToken) {
      $argsList += @('-f', (Join-Path $DeployDir 'compose.tunnel-token.yml'))
    } else {
      $argsList += @('-f', (Join-Path $DeployDir 'compose.tunnel.yml'))
    }
  }
  return ,$argsList
}

function Invoke-Compose {
  param([string[]]$ExtraArgs)
  $baseArgs = Get-ComposeBaseArgs
  & docker @baseArgs @ExtraArgs
  if ($LASTEXITCODE -ne 0) {
    throw "docker compose failed with exit code $LASTEXITCODE"
  }
}

function Get-QuickTunnelUrl {
  $baseArgs = Get-ComposeBaseArgs
  $logs = & docker @baseArgs logs --no-color tunnel 2>&1 | Out-String
  $matches = [regex]::Matches($logs, 'https://[a-z0-9-]+\.trycloudflare\.com')
  if ($matches.Count -gt 0) {
    return $matches[$matches.Count - 1].Value
  }
  return ''
}

Ensure-DockerReady
Push-Location $RepoDir
try {
  if ($Status) {
    if (-not (Test-Path -LiteralPath $EnvFile)) { throw "Missing $EnvFile. Run .\install.ps1 first." }
    Invoke-Compose -ExtraArgs @('ps')
    exit 0
  }

  if ($Down) {
    if (-not (Test-Path -LiteralPath $EnvFile)) { throw "Missing $EnvFile." }
    Invoke-Compose -ExtraArgs @('down')
    exit 0
  }

  if ($ShareStop) {
    if (-not (Test-Path -LiteralPath $EnvFile)) { throw "Missing $EnvFile." }
    if (Test-Path -LiteralPath $TunnelFlag) {
      Invoke-Compose -ExtraArgs @('rm', '-sf', 'tunnel')
      Remove-Item -LiteralPath $TunnelFlag -Force
      Write-Host 'Cloudflare Tunnel stopped and removed.' -ForegroundColor Green
    } else {
      Write-Host 'Cloudflare Tunnel sharing is not enabled.'
    }
    exit 0
  }

  if ($ShareUrl) {
    if (-not (Test-Path -LiteralPath $EnvFile)) { throw "Missing $EnvFile." }
    if (-not (Test-Path -LiteralPath $TunnelFlag)) {
      throw 'Cloudflare Tunnel sharing is not enabled. Run .\install.ps1 -Share first.'
    }
    if (Get-TunnelToken) {
      Write-Host 'Named Cloudflare Tunnel is active (configured via BOS_CLOUDFLARE_TUNNEL_TOKEN).'
    } else {
      $url = Get-QuickTunnelUrl
      if (-not $url) { throw 'No trycloudflare.com URL found in tunnel logs yet.' }
      Write-Host $url
    }
    exit 0
  }

  if ($Share) {
    if (-not (Test-Path -LiteralPath $EnvFile)) {
      throw "Missing $EnvFile. Run .\install.ps1 first."
    }
    $baseArgs = Get-ComposeBaseArgs
    $appId = (& docker @baseArgs ps -q app 2>$null | Out-String).Trim()
    if (-not $appId) {
      throw 'BOS API is not running. Start it first with .\install.ps1'
    }
    New-Item -ItemType File -Path $TunnelFlag -Force | Out-Null
    Invoke-Compose -ExtraArgs @('up', '-d', '--no-build', '--no-deps', 'tunnel')
    if (Get-TunnelToken) {
      Write-Host 'Cloudflare Named Tunnel started.' -ForegroundColor Green
      Write-Host 'Point your Cloudflare Zero Trust Public Hostname service to http://app:8081'
      Write-Host 'Run .\install.ps1 -ShareStop to stop the tunnel.'
    } else {
      $url = ''
      for ($i = 0; $i -lt 30; $i++) {
        $url = Get-QuickTunnelUrl
        if ($url) { break }
        Start-Sleep -Seconds 1
      }
      if (-not $url) {
        throw 'Tunnel container started, but no trycloudflare.com URL appeared within 30s. Retry .\install.ps1 -ShareUrl.'
      }
      Write-Host ''
      Write-Host 'Cloudflare Quick Tunnel is live (free temporary HTTPS URL):' -ForegroundColor Green
      Write-Host "  Public Base URL: $url"
      Write-Host ''
      Write-Host 'Share with teammates or friends using a scoped Gateway API Key:'
      Write-Host "  Claude Code:  ANTHROPIC_BASE_URL=$url ANTHROPIC_AUTH_TOKEN=YOUR_GATEWAY_API_KEY"
      Write-Host "  OpenAI SDK:   OPENAI_BASE_URL=$url/v1 OPENAI_API_KEY=YOUR_GATEWAY_API_KEY"
      Write-Host ''
      Write-Host 'Run .\install.ps1 -ShareStop to close public access.'
    }
    exit 0
  }

  Initialize-EnvFile
  $services = @('app')
  if (Test-Path -LiteralPath $TunnelFlag) { $services += 'tunnel' }
  Invoke-Compose -ExtraArgs (@('up', '-d', '--build', '--wait') + $services)
  Invoke-Compose -ExtraArgs @('ps')
  Write-Host ''
  Write-Host 'BOS API is ready at http://127.0.0.1:18080/login' -ForegroundColor Green
  Write-Host "Initial administrator credentials: BOS_ADMIN_EMAIL and BOS_ADMIN_PASSWORD in $EnvFile"
  Write-Host 'No server? Run .\install.ps1 -Share to get a free temporary Cloudflare Tunnel HTTPS URL.'
} finally {
  Pop-Location
}
