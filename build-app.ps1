<#
.SYNOPSIS
    Builds the Solusi standalone desktop AI workspace:
      1. UI bundle (ui/ -> harness/webui/dist/)
      2. Static Go harness (bin\solusi-harness.exe)
      3. Native C++17 + WebView2 shell (bin\solusi.exe)
      4. Single per-user NSIS installer (dist\solusi-setup-0.2.0.exe)

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\build-app.ps1
    powershell -ExecutionPolicy Bypass -File .\build-app.ps1 -SkipInstaller
    powershell -ExecutionPolicy Bypass -File .\build-app.ps1 -SkipUI
#>
[CmdletBinding()]
param(
    [switch]$SkipUI,
    [switch]$SkipHarness,
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"

$Root       = $PSScriptRoot
$UiDir      = Join-Path $Root "ui"
$HarnessDir = Join-Path $Root "harness"
$AppDir     = Join-Path $Root "app"
$BinDir     = Join-Path $Root "bin"
$DistDir    = Join-Path $Root "dist"
$BuildRoot  = Join-Path $Root ".build"
$DepsDir    = Join-Path $BuildRoot "deps"
$AppBuild   = Join-Path $BuildRoot "app"
$W64Version = "2.12.1"
$W64Bin     = Join-Path $BuildRoot "w64devkit\bin"
$WvVersion  = "0.12.0"
$Wv2Version = "1.0.2903.40"
$AppVersion = "0.2.0"

function Write-Step([string]$msg) {
    Write-Host ""
    Write-Host "==> $msg" -ForegroundColor Cyan
}

New-Item -ItemType Directory -Force -Path $BinDir, $DistDir, $DepsDir, $AppBuild | Out-Null

# 1. Ensure llama-server.exe exists when building the installer
$ServerExe = Join-Path $BinDir "llama-server.exe"
if (-not $SkipInstaller -and -not (Test-Path $ServerExe)) {
    Write-Host "ERROR: Missing $ServerExe. Run .\setup.ps1 -SkipModel first." -ForegroundColor Red
    exit 1
}

# 2. Build Vite UI bundle into harness/webui/dist
if (-not $SkipUI) {
    $npm = Get-Command "npm.cmd" -ErrorAction SilentlyContinue
    if (-not $npm) { $npm = Get-Command "npm" -ErrorAction SilentlyContinue }
    if (-not $npm) { throw "Node.js / npm is required to build ui/." }
    Push-Location $UiDir
    try {
        if (-not (Test-Path (Join-Path $UiDir "node_modules"))) {
            Write-Step "Installing Solusi UI dependencies (npm install)"
            & $npm.Source install --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw "npm install failed (exit $LASTEXITCODE)" }
        }
        Write-Step "Building Solusi Web UI (ui/ -> harness/webui/dist)"
        & $npm.Source run build
        if ($LASTEXITCODE -ne 0) { throw "UI build failed (exit $LASTEXITCODE)" }
    } finally {
        Pop-Location
    }
}

# 3. Build static Go harness (bin\solusi-harness.exe)
if (-not $SkipHarness) {
    $go = Get-Command "go.exe" -ErrorAction SilentlyContinue
    if (-not $go) { $go = Get-Command "go" -ErrorAction SilentlyContinue }
    if (-not $go) { throw "Go is required to build bin\solusi-harness.exe." }
    $HarnessOut = Join-Path $BinDir "solusi-harness.exe"
    Write-Step "Building bin\solusi-harness.exe (pure-Go static + embedded UI)"
    Push-Location $HarnessDir
    try {
        $prevCgo = $env:CGO_ENABLED
        $env:CGO_ENABLED = "0"
        try {
            & $go.Source build -tags=webui -trimpath -ldflags="-s -w -H=windowsgui" -o $HarnessOut ./cmd/solusi-harness
            if ($LASTEXITCODE -ne 0) { throw "go build failed (exit $LASTEXITCODE)" }
        } finally {
            $env:CGO_ENABLED = $prevCgo
        }
    } finally {
        Pop-Location
    }
    $hMB = [math]::Round((Get-Item $HarnessOut).Length / 1MB, 2)
    Write-Host "Built bin\solusi-harness.exe ($hMB MB)" -ForegroundColor Green
}

# 4. Ensure w64devkit exists
$Gxx = Join-Path $W64Bin "g++.exe"
$Windres = Join-Path $W64Bin "windres.exe"
if (-not (Test-Path $Gxx)) {
    $W64Archive = Join-Path $BuildRoot "w64devkit-x64-$W64Version.7z.exe"
    if (-not (Test-Path $W64Archive)) {
        Write-Step "Downloading portable w64devkit v$W64Version (~66 MB)"
        & curl.exe -fL -C - --retry 5 "https://github.com/skeeto/w64devkit/releases/download/v$W64Version/w64devkit-x64-$W64Version.7z.exe" -o $W64Archive
        if ($LASTEXITCODE -ne 0) { throw "w64devkit download failed" }
    }
    Write-Step "Extracting w64devkit"
    $p = Start-Process -FilePath $W64Archive -ArgumentList "-o`"$BuildRoot`"", "-y" -Wait -PassThru -NoNewWindow
    if ($p.ExitCode -ne 0) { throw "w64devkit extract failed" }
}

# 5. Ensure webview & WebView2 headers exist
$WvInc = Join-Path $DepsDir "webview-$WvVersion\core\include"
if (-not (Test-Path (Join-Path $WvInc "webview\webview.h"))) {
    Write-Step "Downloading webview v$WvVersion headers"
    $tar = Join-Path $DepsDir "webview.tar.gz"
    & curl.exe -fsSL "https://github.com/webview/webview/archive/refs/tags/$WvVersion.tar.gz" -o $tar
    if ($LASTEXITCODE -ne 0) { throw "webview download failed" }
    & tar.exe -xzf $tar -C $DepsDir
    if ($LASTEXITCODE -ne 0) { throw "webview extract failed" }
}

$Wv2Inc = Join-Path $DepsDir "wv2\build\native\include"
if (-not (Test-Path (Join-Path $Wv2Inc "WebView2.h"))) {
    Write-Step "Downloading Microsoft.Web.WebView2 v$Wv2Version header"
    $zip = Join-Path $DepsDir "wv2.zip"
    & curl.exe -fsSL "https://www.nuget.org/api/v2/package/Microsoft.Web.WebView2/$Wv2Version" -o $zip
    if ($LASTEXITCODE -ne 0) { throw "WebView2 NuGet download failed" }
    New-Item -ItemType Directory -Force -Path (Join-Path $DepsDir "wv2") | Out-Null
    & tar.exe -xf $zip -C (Join-Path $DepsDir "wv2") "build/native/include/WebView2.h"
    if ($LASTEXITCODE -ne 0) { throw "WebView2.h extract failed" }
}

# 6. Compile resource + main.cpp -> bin\solusi.exe
$origPath = $env:PATH
$env:PATH = "$W64Bin;$origPath"
try {
    $ResObj = Join-Path $AppBuild "resource.o"
    Write-Step "Compiling Windows resources (icon + manifest)"
    Push-Location $AppDir
    try {
        & $Windres "resource.rc" "-O" "coff" "-o" $ResObj
        if ($LASTEXITCODE -ne 0) { throw "windres failed (exit $LASTEXITCODE)" }
    } finally {
        Pop-Location
    }

    $OutExe = Join-Path $BinDir "solusi.exe"
    Write-Step "Compiling bin\solusi.exe (static C++17 + WebView2)"
    $cxxArgs = @(
        "-std=c++17", "-O2", "-s", "-mwindows", "-municode", "-static",
        "-DUNICODE", "-D_UNICODE",
        "-I$WvInc", "-I$Wv2Inc",
        (Join-Path $AppDir "main.cpp"),
        $ResObj,
        "-o", $OutExe,
        "-lole32", "-loleaut32", "-luuid", "-lshell32", "-lshlwapi",
        "-ladvapi32", "-lversion", "-lcomdlg32", "-lws2_32", "-lbcrypt",
        "-luser32", "-lgdi32"
    )
    & $Gxx @cxxArgs
    if ($LASTEXITCODE -ne 0) { throw "g++ failed (exit $LASTEXITCODE)" }

    $exeKB = [math]::Round((Get-Item $OutExe).Length / 1KB, 1)
    Write-Host "Built bin\solusi.exe ($exeKB KB)" -ForegroundColor Green
} finally {
    $env:PATH = $origPath
}

# 7. Build NSIS installer
if (-not $SkipInstaller) {
    $makensis = $null
    $cmd = Get-Command "makensis.exe" -ErrorAction SilentlyContinue
    if ($cmd) {
        $makensis = $cmd.Source
    } else {
        foreach ($cand in @(
            "${env:ProgramFiles(x86)}\NSIS\makensis.exe",
            "$env:ProgramFiles\NSIS\makensis.exe"
        )) {
            if (Test-Path $cand) { $makensis = $cand; break }
        }
    }
    if (-not $makensis) {
        Write-Host "ERROR: NSIS (makensis.exe) not found. Install via: winget install -e --id NSIS.NSIS" -ForegroundColor Red
        exit 1
    }

    Write-Step "Building NSIS installer (LZMA solid compression)"
    & $makensis (Join-Path $Root "installer\solusi.nsi")
    if ($LASTEXITCODE -ne 0) { throw "makensis failed (exit $LASTEXITCODE)" }

    $inst = Join-Path $DistDir "solusi-setup-$AppVersion.exe"
    $instMB = [math]::Round((Get-Item $inst).Length / 1MB, 2)
    Write-Host "Built dist\solusi-setup-$AppVersion.exe ($instMB MB)" -ForegroundColor Green
}

Write-Host ""
Write-Host "Done." -ForegroundColor Green
