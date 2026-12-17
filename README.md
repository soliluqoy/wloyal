# wloyal — Standalone Lean Setup for Loyal 6GB on Windows

Run **[Loyal 6GB](https://huggingface.co/LoyalAI/loyal-6gb)** (26.9B ternary `TQ1_0` model based on `Qwen3.8-27B`, 6.16 GB GGUF, Apache 2.0) natively on Windows 10/11 — without Visual Studio Build Tools, Python packages, Docker, WSL2, or Ollama.

> **Why a custom build?** Loyal 6GB stores ternary weights in a rotated Hadamard basis (`explicit-post`), so stock `llama.cpp`, Ollama, and LM Studio cannot load it yet. `setup.ps1` compiles **only** `llama-server.exe` from the official pinned `llama.cpp` commit + 16 KB patch using portable `w64devkit` (66 MB).

## Desktop App & Installer (Easiest for End Users)

Download and run the latest installer (**`wloyal-setup-0.1.0.exe`**, **~8.4 MB**, no admin/UAC required) from the **[GitHub Releases page](https://github.com/soliluqoy/wloyal/releases/latest)**. *(Because the `.exe` is unsigned, click **More info -> Run anyway** if Windows SmartScreen prompts.)*

To rebuild the native Windows app (`bin\wloyal.exe`, **~1.2 MB**, WebView2, zero external DLLs) and per-user NSIS installer yourself:

```powershell
# Prerequisite: build bin\llama-server.exe first if not already built
powershell -ExecutionPolicy Bypass -File .\setup.ps1 -SkipModel

# Prerequisite: NSIS (if not installed: winget install -e --id NSIS.NSIS)
powershell -ExecutionPolicy Bypass -File .\build-app.ps1
```

On first launch after installing, **Loyal 6GB** prompts to download `loyal-6gb.gguf` (6.16 GB, resumable, SHA-256 verified) or select an existing `.gguf` file. Use the **Settings** menu to toggle Thinking Mode (off by default for faster CPU replies) or change context size (`4096` / `8192` / `16384`). Closing the window automatically stops `llama-server.exe` and frees RAM.

*(Note: Because GitHub Releases limits files to 2 GB, the 6.16 GB model is fetched on first launch rather than embedded in the installer.)*

---

## Quick Start (CLI / PowerShell)

### 1. Prerequisites
- **Windows 10 (1803+) or Windows 11** (64-bit, x64 CPU with AVX2 — Intel 2013+ / AMD 2015+)
- **16 GB RAM recommended** (model is 6.16 GB; 8 GB RAM will heavily swap)
- **~8 GB free disk space** during build (**~6.2 GB** kept after `-CleanBuild`)
- **CMake** (if not installed: `winget install -e --id Kitware.CMake`)
  - *Built-in `curl.exe` and `tar.exe` are used automatically. `ninja` and `git` are used if present, otherwise `setup.ps1` falls back to `w64devkit`'s `make` and `patch`.*

### 2. Build & Download (One Command)
Open PowerShell inside this folder:

```powershell
powershell -ExecutionPolicy Bypass -File .\setup.ps1
```

Optional flags:
- `-SkipModel` — build `bin\llama-server.exe` only (skip the 6.16 GB model download).
- `-SkipBuild` — download & verify `model\loyal-6gb.gguf` only.
- `-SkipVerify` — skip SHA-256 verification.
- `-Native` — tune binary for your exact CPU instead of portable AVX2/FMA/F16C.
- `-NoUI` — build API-only without the embedded web chat UI.
- `-CleanBuild` — delete `.build\` (~1 GB of temporary toolchain + source) after building.

### 3. Run
```powershell
# Default (thinking ON — higher quality, slower on CPU)
powershell -ExecutionPolicy Bypass -File .\run.ps1

# Faster replies on CPU (thinking OFF)
powershell -ExecutionPolicy Bypass -File .\run.ps1 -NoThink
```

Then open **http://127.0.0.1:8080** in your browser, or use the OpenAI-compatible API at `http://127.0.0.1:8080/v1`.

## Launcher Options (`run.ps1`)

| Flag | Default | Notes |
|---|---|---|
| `-CtxSize` | `4096` | Context window in tokens. Increase to `8192` or `16384` if you have spare RAM (the README's `262144` will exceed 16 GB RAM). |
| `-Threads` | Physical cores | Auto-detected. On laptops with hyper-threading, physical cores are usually faster than logical threads. |
| `-NoThink` | Off | Disables chain-of-thought reasoning via `chat_template_kwargs`. Recommended on CPU so answers don't take minutes. |
| `-PresencePenalty` | `1.5` | Official default for chat/tool calls. Lower toward `0` if copying exact code/IDs. |
| `-Bind` / `-Port` | `127.0.0.1` / `8080` | Localhost-only by default. |
| `-GpuLayers` | `0` | CPU-only by default. |

## API Example (`curl.exe`)

```powershell
curl.exe http://127.0.0.1:8080/v1/chat/completions `
  -H "Content-Type: application/json" `
  -d "{\"model\":\"loyal\",\"chat_template_kwargs\":{\"enable_thinking\":false},\"messages\":[{\"role\":\"user\",\"content\":\"Say hello in one sentence.\"}]}"
```

## Folder Layout

```text
wloyal\
├── README.md          # This guide
├── .gitignore         # Excludes bin/, model/, .build/
├── setup.ps1          # Idempotent build + download + SHA-256 verification
├── run.ps1            # Server launcher
├── runtime\           # Official pinned commit, patch, and SHA256SUMS (16 KB)
├── bin\               # [generated] llama-server.exe
├── model\             # [generated] loyal-6gb.gguf (6.16 GB)
└── .build\            # [temporary] w64devkit + llama.cpp source (safe to delete)
```

## Sharing / Rebuilding for Someone Else
Copy or zip this folder **excluding** `bin\`, `model\`, and `.build\` (~25 KB total). On the target Windows PC, run `.\setup.ps1` then `.\run.ps1`. (Or also copy `bin\llama-server.exe` to skip compiling on any other AVX2 x64 Windows PC.)

### Note for NVIDIA GPU Users
This setup is intentionally CPU-only so it needs zero GPU SDKs. On a PC with an NVIDIA GPU + CUDA Toolkit + Visual Studio Build Tools installed, build directly from the patched `llama.cpp` source inside `.build\` with `-DGGML_CUDA=ON` and launch with `-GpuLayers 99`.
