<#
.SYNOPSIS
    Lean, standalone Windows setup for Loyal 6GB (LoyalAI/loyal-6gb).
    Downloads portable w64devkit (GCC/MinGW-w64), a single-commit llama.cpp archive,
    applies the official explicit-post Hadamard patch, builds llama-server.exe,
    and downloads + SHA-256 verifies loyal-6gb.gguf.

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\setup.ps1
    powershell -ExecutionPolicy Bypass -File .\setup.ps1 -SkipModel
    powershell -ExecutionPolicy Bypass -File .\setup.ps1 -CleanBuild
#>
[CmdletBinding()]
param(
    [switch]$SkipModel,
    [switch]$SkipBuild,
    [switch]$SkipVerify,
    [switch]$Native,
    [switch]$NoUI,
    [switch]$CleanBuild,
    [int]$Jobs = [Environment]::ProcessorCount
)

$ErrorActionPreference = "Stop"

$Root        = $PSScriptRoot
$RuntimeDir  = Join-Path $Root "runtime"
$BinDir      = Join-Path $Root "bin"
$ModelDir    = Join-Path $Root "model"
$BuildRoot   = Join-Path $Root ".build"

$HfBase      = "https://huggingface.co/LoyalAI/loyal-6gb/resolve/main"
$ModelUrl    = "$HfBase/loyal-6gb.gguf"
$ModelFile   = Join-Path $ModelDir "loyal-6gb.gguf"
$ModelBytes  = [int64]6163839520

$W64Version  = "2.12.1"
$W64ExeName  = "w64devkit-x64-$W64Version.7z.exe"
$W64Url      = "https://github.com/skeeto/w64devkit/releases/download/v$W64Version/$W64ExeName"
$W64Archive  = Join-Path $BuildRoot $W64ExeName
$W64Bin      = Join-Path $BuildRoot "w64devkit\bin"

function Write-Step([string]$msg) {
    Write-Host ""
    Write-Host "==> $msg" -ForegroundColor Cyan
}

function Require-Command([string]$name, [string]$hint) {
    $cmd = Get-Command $name -ErrorAction SilentlyContinue
    if (-not $cmd) {
        Write-Host "ERROR: Missing required tool '$name'." -ForegroundColor Red
        if ($hint) { Write-Host "       $hint" -ForegroundColor Yellow }
        exit 1
    }
    return $cmd.Source
}

function Invoke-Download([string]$url, [string]$dest, [switch]$Resume) {
    $parent = Split-Path -Parent $dest
    if (-not (Test-Path $parent)) {
        New-Item -ItemType Directory -Force -Path $parent | Out-Null
    }
    $curlArgs = @("-fL", "--retry", "5", "--retry-delay", "3", "--progress-bar")
    if ($Resume) {
        $curlArgs += @("-C", "-")
    }
    $curlArgs += @($url, "-o", $dest)
    & curl.exe @curlArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Download failed (exit $LASTEXITCODE): $url"
    }
}

# 1. Check built-in prerequisites
$null = Require-Command "curl.exe" "Included with Windows 10 1803+ and Windows 11."
$null = Require-Command "tar.exe"  "Included with Windows 10 1803+ and Windows 11."

# 2. Ensure official runtime metadata exists (download verbatim if missing)
New-Item -ItemType Directory -Force -Path $RuntimeDir | Out-Null
$CommitFile = Join-Path $RuntimeDir "llama-cpp-base-commit.txt"
$PatchFile  = Join-Path $RuntimeDir "llama-cpp-explicit-post.patch"
$ShaFile    = Join-Path $RuntimeDir "SHA256SUMS"

if (-not (Test-Path $CommitFile)) { Invoke-Download "$HfBase/runtime/llama-cpp-base-commit.txt" $CommitFile }
if (-not (Test-Path $PatchFile))  { Invoke-Download "$HfBase/runtime/llama-cpp-explicit-post.patch" $PatchFile }
if (-not (Test-Path $ShaFile))    { Invoke-Download "$HfBase/SHA256SUMS" $ShaFile }

$BaseCommit = (Get-Content -Raw $CommitFile).Trim()
$ExpectedSha = ((Get-Content -Raw $ShaFile).Trim() -split "\s+")[0].ToLowerInvariant()

Write-Host "Workspace   : $Root"
Write-Host "Base commit : $BaseCommit"
Write-Host "Model SHA256: $ExpectedSha"

# 3. Build patched llama-server.exe
if (-not $SkipBuild) {
    $null = Require-Command "cmake" "Install CMake first: winget install -e --id Kitware.CMake"
    New-Item -ItemType Directory -Force -Path $BuildRoot, $BinDir | Out-Null

    # 3a. Portable w64devkit (GCC/MinGW-w64)
    $GccExe = Join-Path $W64Bin "gcc.exe"
    if (-not (Test-Path $GccExe)) {
        if (-not (Test-Path $W64Archive)) {
            Write-Step "Downloading portable w64devkit v$W64Version (~66 MB)"
            Invoke-Download $W64Url $W64Archive -Resume
        }
        Write-Step "Extracting w64devkit into .build\w64devkit"
        $proc = Start-Process -FilePath $W64Archive -ArgumentList "-o`"$BuildRoot`"", "-y" -Wait -PassThru -NoNewWindow
        if ($proc.ExitCode -ne 0) {
            throw "w64devkit extraction failed with exit code $($proc.ExitCode)"
        }
        if (-not (Test-Path $GccExe)) {
            throw "Expected compiler not found after extraction: $GccExe"
        }
    } else {
        Write-Step "Using existing w64devkit at $W64Bin"
    }

    # 3b. Single-commit llama.cpp source archive (~25 MB)
    $SrcTar = Join-Path $BuildRoot "llama.cpp-$BaseCommit.tar.gz"
    $SrcDir = Join-Path $BuildRoot "llama.cpp-$BaseCommit"
    if (-not (Test-Path (Join-Path $SrcDir "CMakeLists.txt"))) {
        if (-not (Test-Path $SrcTar)) {
            Write-Step "Downloading llama.cpp source tarball for commit $($BaseCommit.Substring(0, 12))"
            Invoke-Download "https://github.com/ggml-org/llama.cpp/archive/$BaseCommit.tar.gz" $SrcTar
        }
        Write-Step "Extracting llama.cpp source"
        & tar.exe -xzf $SrcTar -C $BuildRoot
        if ($LASTEXITCODE -ne 0) {
            throw "tar extraction failed with exit code $LASTEXITCODE"
        }
    } else {
        Write-Step "Using existing llama.cpp source at $SrcDir"
    }

    # 3c. Apply official explicit-post patch (idempotent)
    $PatchMarker = Join-Path $SrcDir ".loyal-patched"
    if (-not (Test-Path $PatchMarker)) {
        Write-Step "Applying runtime\llama-cpp-explicit-post.patch"
        $gitCmd = Get-Command "git" -ErrorAction SilentlyContinue
        Push-Location $SrcDir
        try {
            if ($gitCmd) {
                & git apply --check $PatchFile 2>$null
                if ($LASTEXITCODE -eq 0) {
                    & git apply $PatchFile
                    if ($LASTEXITCODE -ne 0) { throw "git apply failed (exit $LASTEXITCODE)" }
                } else {
                    # Check if already applied
                    & git apply --reverse --check $PatchFile 2>$null
                    if ($LASTEXITCODE -ne 0) {
                        & git apply --check $PatchFile
                        throw "Patch did not apply cleanly to $SrcDir"
                    }
                    Write-Host "Patch was already applied."
                }
            } else {
                $patchExe = Join-Path $W64Bin "patch.exe"
                if (-not (Test-Path $patchExe)) {
                    throw "Neither git nor patch.exe found to apply $PatchFile"
                }
                & $patchExe -p1 --forward -i $PatchFile
                if ($LASTEXITCODE -ne 0) { throw "patch.exe failed (exit $LASTEXITCODE)" }
            }
            Set-Content -Path $PatchMarker -Value "applied" -Encoding Ascii
        } finally {
            Pop-Location
        }
    } else {
        Write-Step "Patch already applied ($PatchMarker)"
    }

    # 3d. Configure & build llama-server (CPU-only, static, AVX2)
    $origPath = $env:PATH
    $env:PATH = "$W64Bin;$origPath"
    try {
        $ninjaCmd = Get-Command "ninja" -ErrorAction SilentlyContinue
        $generator = if ($ninjaCmd) { "Ninja" } else { "Unix Makefiles" }
        $CmakeBuildDir = Join-Path $BuildRoot "cmake-build"

        $gccForward = ($GccExe -replace "\\", "/")
        $gxxForward = ((Join-Path $W64Bin "g++.exe") -replace "\\", "/")
        $uiFlag = if ($NoUI) { "OFF" } else { "ON" }

        $cmakeArgs = @(
            "-S", $SrcDir,
            "-B", $CmakeBuildDir,
            "-G", $generator,
            "-DCMAKE_BUILD_TYPE=Release",
            "-DCMAKE_C_COMPILER=$gccForward",
            "-DCMAKE_CXX_COMPILER=$gxxForward",
            "-DBUILD_SHARED_LIBS=OFF",
            "-DGGML_STATIC=ON",
            "-DCMAKE_EXE_LINKER_FLAGS=-static",
            "-DGGML_CUDA=OFF",
            "-DGGML_VULKAN=OFF",
            "-DGGML_OPENMP=OFF",
            "-DLLAMA_OPENSSL=OFF",
            "-DLLAMA_BUILD_TESTS=OFF",
            "-DLLAMA_BUILD_EXAMPLES=OFF",
            "-DLLAMA_BUILD_APP=OFF",
            "-DLLAMA_BUILD_SERVER=ON",
            "-DLLAMA_BUILD_UI=OFF",
            "-DLLAMA_USE_PREBUILT_UI=$uiFlag"
        )

        if ($Native) {
            $cmakeArgs += @("-DGGML_NATIVE=ON")
        } else {
            $cmakeArgs += @(
                "-DGGML_NATIVE=OFF",
                "-DGGML_AVX=ON",
                "-DGGML_AVX2=ON",
                "-DGGML_FMA=ON",
                "-DGGML_F16C=ON"
            )
        }

        if ($generator -eq "Unix Makefiles") {
            $makeForward = ((Join-Path $W64Bin "make.exe") -replace "\\", "/")
            $cmakeArgs += "-DCMAKE_MAKE_PROGRAM=$makeForward"
        }

        Write-Step "Configuring llama.cpp with CMake ($generator, UI=$uiFlag, Native=$Native)"
        & cmake @cmakeArgs
        if ($LASTEXITCODE -ne 0) {
            throw "CMake configure failed with exit code $LASTEXITCODE"
        }

        Write-Step "Building llama-server.exe with $Jobs job(s)"
        & cmake --build $CmakeBuildDir --target llama-server -j $Jobs
        if ($LASTEXITCODE -ne 0) {
            throw "CMake build failed with exit code $LASTEXITCODE"
        }

        $builtExe = $null
        foreach ($cand in @(
            (Join-Path $CmakeBuildDir "bin\llama-server.exe"),
            (Join-Path $CmakeBuildDir "bin\Release\llama-server.exe")
        )) {
            if (Test-Path $cand) { $builtExe = $cand; break }
        }
        if (-not $builtExe) {
            throw "Build finished, but llama-server.exe was not found under $CmakeBuildDir\bin"
        }

        Copy-Item -Force $builtExe (Join-Path $BinDir "llama-server.exe")
        $sizeMB = [math]::Round((Get-Item (Join-Path $BinDir "llama-server.exe")).Length / 1MB, 1)
        Write-Host "Copied bin\llama-server.exe ($sizeMB MB)" -ForegroundColor Green
    } finally {
        $env:PATH = $origPath
    }
}

# 4. Download & verify loyal-6gb.gguf
if (-not $SkipModel) {
    New-Item -ItemType Directory -Force -Path $ModelDir | Out-Null
    $needDownload = $true
    if (Test-Path $ModelFile) {
        $curLen = (Get-Item $ModelFile).Length
        if ($curLen -eq $ModelBytes) {
            Write-Step "Model file already matches expected size ($ModelBytes bytes)"
            $needDownload = $false
        } elseif ($curLen -gt $ModelBytes) {
            Write-Host "Existing model file is larger than expected ($curLen > $ModelBytes); re-downloading." -ForegroundColor Yellow
            Remove-Item -Force $ModelFile
        } else {
            Write-Step "Resuming partial model download ($([math]::Round($curLen / 1GB, 2)) / 5.74 GiB)"
        }
    } else {
        Write-Step "Downloading loyal-6gb.gguf (6.16 GB / 5.74 GiB, resumable)"
    }

    if ($needDownload) {
        Invoke-Download $ModelUrl $ModelFile -Resume
    }

    if (-not $SkipVerify) {
        Write-Step "Verifying SHA-256 of model\loyal-6gb.gguf (takes ~20-40s)"
        $actualSha = (Get-FileHash -Algorithm SHA256 -Path $ModelFile).Hash.ToLowerInvariant()
        if ($actualSha -ne $ExpectedSha) {
            throw "SHA-256 mismatch!`n  Expected: $ExpectedSha`n  Actual  : $actualSha"
        }
        Write-Host "SHA-256 OK: $actualSha" -ForegroundColor Green
    }
}

# 5. Optional cleanup
if ($CleanBuild) {
    if (Test-Path $BuildRoot) {
        Write-Step "Removing temporary .build folder"
        Remove-Item -Recurse -Force $BuildRoot
        Write-Host "Removed .build" -ForegroundColor Green
    }
}

Write-Host ""
Write-Host "Setup complete. Run .\run.ps1 (or .\run.ps1 -NoThink) to start Loyal 6GB." -ForegroundColor Green
