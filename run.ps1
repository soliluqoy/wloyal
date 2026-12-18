<#
.SYNOPSIS
    Starts the local llama-server.exe with model-tuned defaults for CPU-only Windows laptops.
    Supports Loyal 6GB (default) and Nanbeige4.3-3B (Q6_K / Q4_K_M).

.EXAMPLE
    .\run.ps1
    .\run.ps1 -Model nanbeige-4.3-3b-q6
    .\run.ps1 -Model nanbeige-4.3-3b-q4 -NoThink -CtxSize 16384
#>
[CmdletBinding()]
param(
    [ValidateSet("loyal-6gb", "nanbeige-4.3-3b-q6", "nanbeige-4.3-3b-q4")]
    [string]$Model = "loyal-6gb",
    [int]$CtxSize = 16384,
    [int]$Threads = 0,
    [string]$Bind = "127.0.0.1",
    [int]$Port = 8080,
    [double]$PresencePenalty = -1,
    [switch]$NoThink,
    [int]$GpuLayers = 0
)

$ErrorActionPreference = "Stop"

$Root      = $PSScriptRoot
$ServerExe = Join-Path $Root "bin\llama-server.exe"

$ModelMap = @{
    "loyal-6gb" = @{
        Name        = "Loyal 6GB"
        File        = "loyal-6gb.gguf"
        Alias       = "loyal"
        CacheK      = "q8_0"
        CacheV      = "q4_0"
        Checkpoints = $true
        Temp        = "0.7"
        Penalty     = 1.5
    }
    "nanbeige-4.3-3b-q6" = @{
        Name        = "Nanbeige4.3-3B (Q6_K)"
        File        = "Nanbeige4.3-3B-Q6_K.gguf"
        Alias       = "nanbeige-4.3-3b-q6"
        CacheK      = "q8_0"
        CacheV      = "q5_1"
        Checkpoints = $false
        Temp        = "0.6"
        Penalty     = 0.0
    }
    "nanbeige-4.3-3b-q4" = @{
        Name        = "Nanbeige4.3-3B (Q4_K_M)"
        File        = "Nanbeige4.3-3B-Q4_K_M.gguf"
        Alias       = "nanbeige-4.3-3b-q4"
        CacheK      = "q5_1"
        CacheV      = "q5_1"
        Checkpoints = $false
        Temp        = "0.6"
        Penalty     = 0.0
    }
}

$Spec      = $ModelMap[$Model]
$ModelFile = Join-Path $Root ("model\" + $Spec.File)
if ($PresencePenalty -lt 0) { $PresencePenalty = $Spec.Penalty }

if (-not (Test-Path $ServerExe)) {
    Write-Host "ERROR: Missing $ServerExe. Run .\setup.ps1 first." -ForegroundColor Red
    exit 1
}
if (-not (Test-Path $ModelFile)) {
    Write-Host "ERROR: Missing $ModelFile. Run .\setup.ps1 -Model $Model first." -ForegroundColor Red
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
    "--alias", $Spec.Alias,
    "--ctx-size", $CtxSize,
    "--parallel", "1",
    "--batch-size", "512",
    "--ubatch-size", "128",
    "--cache-type-k", $Spec.CacheK,
    "--cache-type-v", $Spec.CacheV,
    "--cache-ram", "1536",
    "--threads", $Threads,
    "--threads-batch", $Threads,
    "--gpu-layers", $GpuLayers,
    "--flash-attn", "on",
    "--jinja",
    "--reasoning-format", "deepseek",
    "--temp", $Spec.Temp,
    "--top-p", "0.95",
    "--top-k", "20",
    "--min-p", "0",
    "--presence-penalty", $PresencePenalty,
    "--host", $Bind,
    "--port", $Port
)

if ($Spec.Checkpoints) {
    $serverArgs += @("--ctx-checkpoints", "16", "--checkpoint-min-step", "256")
}

if ($NoThink) {
    $serverArgs += @("--chat-template-kwargs", '{\"enable_thinking\":false}')
}

Write-Host "Starting $($Spec.Name) on http://$Bind`:$Port" -ForegroundColor Cyan
Write-Host "  Model   : $ModelFile"
Write-Host "  CtxSize : $CtxSize ($($Spec.CacheK)/$($Spec.CacheV) KV) | Threads: $Threads | GpuLayers: $GpuLayers | Thinking: $(if ($NoThink) { 'OFF' } else { 'ON' })"
Write-Host "  Press Ctrl+C to stop."
Write-Host ""

& $ServerExe @serverArgs
