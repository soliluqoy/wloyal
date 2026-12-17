<#
.SYNOPSIS
    Starts the local Loyal 6GB server (bin\llama-server.exe) with safe defaults
    for a 16 GB RAM CPU-only Windows laptop.

.EXAMPLE
    .\run.ps1
    .\run.ps1 -NoThink
    .\run.ps1 -NoThink -CtxSize 8192 -Port 8081
#>
[CmdletBinding()]
param(
    [int]$CtxSize = 4096,
    [int]$Threads = 0,
    [string]$Bind = "127.0.0.1",
    [int]$Port = 8080,
    [double]$PresencePenalty = 1.5,
    [switch]$NoThink,
    [int]$GpuLayers = 0
)

$ErrorActionPreference = "Stop"

$Root      = $PSScriptRoot
$ServerExe = Join-Path $Root "bin\llama-server.exe"
$ModelFile = Join-Path $Root "model\loyal-6gb.gguf"

if (-not (Test-Path $ServerExe)) {
    Write-Host "ERROR: Missing $ServerExe. Run .\setup.ps1 first." -ForegroundColor Red
    exit 1
}
if (-not (Test-Path $ModelFile)) {
    Write-Host "ERROR: Missing $ModelFile. Run .\setup.ps1 first." -ForegroundColor Red
    exit 1
}

if ($Threads -le 0) {
    try {
        $cores = (Get-CimInstance Win32_Processor | Measure-Object -Property NumberOfCores -Sum).Sum
        $Threads = if ($cores -ge 1) { [int]$cores } else { 4 }
    } catch {
        $Threads = 4
    }
}

$serverArgs = @(
    "--model", $ModelFile,
    "--alias", "loyal",
    "--ctx-size", $CtxSize,
    "--threads", $Threads,
    "--gpu-layers", $GpuLayers,
    "--flash-attn", "auto",
    "--jinja",
    "--reasoning-format", "deepseek",
    "--temp", "1.0",
    "--top-p", "0.95",
    "--top-k", "20",
    "--min-p", "0",
    "--presence-penalty", $PresencePenalty,
    "--host", $Bind,
    "--port", $Port
)

if ($NoThink) {
    $serverArgs += @("--chat-template-kwargs", '{\"enable_thinking\":false}')
}

Write-Host "Starting Loyal 6GB on http://$Bind`:$Port" -ForegroundColor Cyan
Write-Host "  Model   : $ModelFile"
Write-Host "  CtxSize : $CtxSize | Threads: $Threads | GpuLayers: $GpuLayers | Thinking: $(if ($NoThink) { 'OFF' } else { 'ON' })"
Write-Host "  Press Ctrl+C to stop."
Write-Host ""

& $ServerExe @serverArgs
