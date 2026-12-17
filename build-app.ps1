<#
.SYNOPSIS
    Builds the native Windows desktop app (bin\wloyal.exe) and per-user NSIS
    installer (dist\wloyal-setup-0.1.0.exe) using portable w64devkit + NSIS.

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\build-app.ps1
    powershell -ExecutionPolicy Bypass -File .\build-app.ps1 -SkipInstaller
#>
[CmdletBinding()]
param(
    [switch]$SkipInstaller
)

$ErrorActionPreference = "Stop"

$Root       = $PSScriptRoot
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

# 2. Ensure w64devkit exists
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

# 3. Ensure webview & WebView2 headers exist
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

# 4. Compile resource + main.cpp -> bin\wloyal.exe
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

    $OutExe = Join-Path $BinDir "wloyal.exe"
    Write-Step "Compiling bin\wloyal.exe (static C++17 + WebView2)"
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
    Write-Host "Built bin\wloyal.exe ($exeKB KB)" -ForegroundColor Green
} finally {
    $env:PATH = $origPath
}

# 5. Build NSIS installer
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
    & $makensis (Join-Path $Root "installer\wloyal.nsi")
    if ($LASTEXITCODE -ne 0) { throw "makensis failed (exit $LASTEXITCODE)" }

    $inst = Join-Path $DistDir "wloyal-setup-0.1.0.exe"
    $instMB = [math]::Round((Get-Item $inst).Length / 1MB, 2)
    Write-Host "Built dist\wloyal-setup-0.1.0.exe ($instMB MB)" -ForegroundColor Green
}

Write-Host ""
Write-Host "Done." -ForegroundColor Green
