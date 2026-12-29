param(
  [ValidateSet('run', 'install', 'join-install')]
  [string]$Mode = 'install',
  [string]$Version = 'latest',
  [string]$GithubProxy = '',
  [string]$DownloadUrl = '',
  [string]$Repo = 'moyefu/frp-panel',
  [ValidateSet('agent', 'full')]
  [string]$BinaryType = 'agent',
  [string]$InstallDir = '',
  [switch]$Insecure,
  [Parameter(ValueFromRemainingArguments = $true)]
  [string[]]$AgentArgs
)

$ErrorActionPreference = 'Stop'

# Strip leading '--' separator if forwarded via -File or scriptblock invocation.
if ($AgentArgs -and $AgentArgs.Count -gt 0 -and $AgentArgs[0] -eq '--') {
  if ($AgentArgs.Count -gt 1) {
    $AgentArgs = $AgentArgs[1..($AgentArgs.Count - 1)]
  } else {
    $AgentArgs = @()
  }
}

[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
if ($Insecure) {
  [Net.ServicePointManager]::ServerCertificateValidationCallback = { $true }
}

$rawArch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($rawArch.ToUpper()) {
  'AMD64' { 'amd64' }
  'ARM64' { 'arm64' }
  default { throw "Unsupported Windows architecture: $rawArch" }
}

$prefix = if ($BinaryType -eq 'full') { 'frp-panel' } else { 'frp-panel-agent' }
if ([string]::IsNullOrWhiteSpace($DownloadUrl)) {
  $proxyPrefix = if ([string]::IsNullOrWhiteSpace($GithubProxy)) { '' } else { $GithubProxy.Trim().TrimEnd('/') + '/' }
  $ver = if ([string]::IsNullOrWhiteSpace($Version)) { 'latest' } else { $Version.Trim() }
  $releasePath = if ($ver -eq 'latest') { 'latest/download' } else { "download/$ver" }
  $url = "${proxyPrefix}https://github.com/$Repo/releases/$releasePath/$prefix-windows-$arch.exe"
} else {
  $url = $DownloadUrl.Trim()
}

Write-Host "Detected platform: windows/$arch"
Write-Host "Downloading binary from: $url"

if ($Mode -eq 'run') {
  $targetDir = if ([string]::IsNullOrWhiteSpace($InstallDir)) { (Get-Location).Path } else { $InstallDir }
  New-Item -ItemType Directory -Force -Path $targetDir -ErrorAction Stop | Out-Null
  $bin = Join-Path $targetDir 'frp-panel.exe'
  $tmp = "$bin.new"
  Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing -ErrorAction Stop
  Move-Item -LiteralPath $tmp -Destination $bin -Force -ErrorAction Stop
  Write-Host "Starting $bin..."
  & $bin @AgentArgs
  exit $LASTEXITCODE
}

$targetDir = if ([string]::IsNullOrWhiteSpace($InstallDir)) { Join-Path $env:ProgramData 'frpp-agent-v02' } else { $InstallDir }
New-Item -ItemType Directory -Force -Path $targetDir -ErrorAction Stop | Out-Null
icacls $targetDir /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
if ($LASTEXITCODE -ne 0) { throw 'Cannot protect Agent installation directory' }

$bin = Join-Path $targetDir 'frp-panel.exe'
$tmp = "$bin.new"
Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing -ErrorAction Stop
if (Test-Path $bin) {
  try { & $bin stop agent } catch {}
}
Move-Item -LiteralPath $tmp -Destination $bin -Force -ErrorAction Stop

if ($Mode -eq 'install') {
  & $bin install @AgentArgs
  if ($LASTEXITCODE -ne 0) { throw 'Installation failed' }
  & $bin start agent
  if ($LASTEXITCODE -ne 0) { throw 'Start failed' }
  Write-Host "frp-panel Agent service installed and started: $bin"
  exit 0
}

# join-install mode: join using --join-token and persist identity to agent.json
$joinArgs = @($AgentArgs)
if ($joinArgs.Count -gt 0 -and $joinArgs[0] -eq 'agent') {
  if ($joinArgs.Count -gt 1) {
    $joinArgs = $joinArgs[1..($joinArgs.Count - 1)]
  } else {
    $joinArgs = @()
  }
}
$stateFile = Join-Path $targetDir 'agent.json'
& $bin join --state-file $stateFile @joinArgs
if ($LASTEXITCODE -ne 0) { throw 'Join failed' }
& $bin install agent --state-file $stateFile
if ($LASTEXITCODE -ne 0) { throw 'Installation failed' }
& $bin start agent
if ($LASTEXITCODE -ne 0) { throw 'Start failed' }
Write-Host "frp-panel Agent joined, installed as service, and started: $bin"
