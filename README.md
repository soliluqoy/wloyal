# Solusi — Standalone Private Desktop AI Workspace

**Solusi** (built on the `wloyal` engine for **[Loyal 6GB](https://huggingface.co/LoyalAI/loyal-6gb)**) is a single-installer, zero-runtime-dependency Windows desktop AI harness designed for **non-coding knowledge work** — reading documents, running cited research, querying spreadsheets with exact SQL, drafting deliverables, and connecting MCP servers.

- **Single per-user installer** (`dist\solusi-setup-0.2.0.exe`, no admin/UAC, no Python, no Node.js, no Docker, no Ollama).
- **One-time model download (with built-in model switcher):** On first launch (or anytime in **Settings → Local Model**), choose between:
  - **[Loyal 6GB](https://huggingface.co/LoyalAI/loyal-6gb)** (`loyal-6gb.gguf`, 6.16 GB, 26.9B ternary `Qwen3.8-27B`, Apache 2.0) — flagship depth for 16 GB+ laptops.
  - **[Nanbeige4.3-3B (Q6_K)](https://huggingface.co/Nanbeige/Nanbeige4.3-3B-GGUF)** (`Nanbeige4.3-3B-Q6_K.gguf`, 3.72 GB, 3B looped agentic transformer, Apache 2.0, QAD+RL-QAT with `q8_0/q5_1` KV) — recommended compact option for 8–16 GB laptops.
  - **[Nanbeige4.3-3B (Q4_K_M)](https://huggingface.co/Nanbeige/Nanbeige4.3-3B-GGUF)** (`Nanbeige4.3-3B-Q4_K_M.gguf`, 2.79 GB, `q5_1/q5_1` KV) — ultra-lightweight option for 8 GB laptops or longer context windows.
  - All downloads are resumable, SHA-256 verified, and automatically reuse existing files from `model\` or `%LOCALAPPDATA%\Solusi\model\`.
- **Lean native stack:**
  - `solusi.exe` — Static C++17 + Microsoft Edge WebView2 shell (~1.2 MB) managing both sidecars inside a Windows Job Object (zero orphan processes on exit), with RAM-adaptive context & cache sizing (`8K`/`16K`/`32K`/`64K`) and native folder picker / external link bindings.
  - `solusi-harness.exe` — Pure-Go static AI harness daemon with embedded React + Tailwind 3-pane UI, `pi`-style streaming agent loop, **immutable prefix caching + sticky per-thread tool sets**, automatic context compaction at 75% budget, branchable session trees, SQLite + FTS5 Knowledge Vault, pure-Go document/export/SQL tools, and native MCP Host.
  - `llama-server.exe` — Patched `llama.cpp` server with explicit-post Hadamard support + **custom portable AVX2 `TQ1_0` tiled GEMM** (`runtime\llama-cpp-tq1-avx2.patch`), hybrid DeltaNet checkpoints (`--ctx-checkpoints 16 --checkpoint-min-step 256`), persistent `--slot-save-path`, `--cache-type-k q8_0 --cache-type-v q4_0`, and `--flash-attn on` (supporting up to `65536` context on 16 GB laptops).

## Features

- **3-Pane Antigravity / ChatGPT-Style UI:**
  - **Left Sidebar:** Workspaces (linked to real Windows folders), searchable & pinnable threads, Knowledge Vault file list with drag-and-drop & background sync, plus drawers for **Plugins & MCP**, **Skills**, **Memory**, and **Settings** (Dark/Light theme, Local Loyal 6GB or optional Cloud OpenAI-compatible API).
  - **Center Agent Stream:** Per-message **Fast vs. Deep Think** toggle, collapsible thinking trace, live **Task Progress** checklist (`update_steps`), collapsible tool activity cards, clickable `[Filename, p. N]` citation chips, inline **Approval Cards** before workspace file edits, `pi`-style turn branching (`< 1/2 >`), `@file` mentions, and `/slash` autocomplete.
  - **Right Artifacts Canvas:** Live side-by-side preview & inline versioned editing (`v1`, `v2`, …) for **Markdown reports** (GFM + KaTeX + Mermaid), **sortable/filterable Data Tables**, **sandboxed interactive HTML/Chart widgets**, **Mermaid diagrams**, and **Source Citation page viewer** — with 1-click export to **`.docx` (Word), `.xlsx` (Excel), `.md`, `.html`, `.csv`, and Print/PDF**.
- **Built-In Zero-Dependency Plugins (Toggleable):**
  - *Documents & Office Pack* — Reads `.pdf`, `.docx`, `.xlsx`, `.pptx`, `.csv`, `.tsv`, `.epub`, `.html`, `.md`, `.txt` and writes real `.docx` / `.xlsx` files without MS Office.
  - *Knowledge Vault (FTS5)* — Local background indexer with instant BM25 full-text search and page citations.
  - *Spreadsheet & SQL Analyst* — Loads CSV/XLSX into ephemeral read-only SQLite for exact math and aggregations.
  - *Deep Web Research* — Enabled by default with DuckDuckGo (zero API key) + optional Brave / Tavily / SearXNG, plus a **1-click Offline Privacy Lock** in the header that physically blocks all outbound calls.
  - *Academic & Literature* — ArXiv, Crossref DOIs, and Wikipedia search.
  - *Personal Memory & Notes* — Cross-session preferences, facts, glossary, and workspace notes.
  - *Workspace File Organizer* — Strictly sandboxed to the linked folder with dry-run preview & visual approval cards.
- **Bundled `SKILL.md` Workflows:** `/research`, `/summarize`, `/compare`, `/draft`, `/analyze`, and `/compact` (plus custom user skills saved to `%LOCALAPPDATA%\Solusi\skills\`).
- **Native MCP Host:** Connects `stdio` (`npx`/`uvx`/local binaries) and `Streamable HTTP` / `SSE` MCP servers configured in `%LOCALAPPDATA%\Solusi\mcp.json` (Claude Desktop / Antigravity compatible).

## Building from Source (Windows)

Prerequisites: **CMake**, **Go 1.25+**, **Node.js 20+**, and **NSIS** (`winget install -e --id NSIS.NSIS`). Portable `w64devkit` is downloaded automatically.

```powershell
# 1. Build patched bin\llama-server.exe (once)
powershell -ExecutionPolicy Bypass -File .\setup.ps1 -SkipModel

# 2. Build UI, bin\solusi-harness.exe, bin\solusi.exe, and dist\solusi-setup-0.2.0.exe
powershell -ExecutionPolicy Bypass -File .\build-app.ps1
```

Optional `build-app.ps1` flags: `-SkipUI`, `-SkipHarness`, `-SkipInstaller`.

## CLI / Headless Engine (`setup.ps1` & `run.ps1`)

The original lean CLI launcher remains available if you only want `llama-server.exe` on `http://127.0.0.1:8080/v1`:

```powershell
powershell -ExecutionPolicy Bypass -File .\setup.ps1                              # Loyal 6GB (default)
powershell -ExecutionPolicy Bypass -File .\setup.ps1 -Model nanbeige-4.3-3b-q6    # Nanbeige4.3-3B Q6_K (3.72 GB)
powershell -ExecutionPolicy Bypass -File .\run.ps1 -Model nanbeige-4.3-3b-q6 -NoThink
```

## Folder Layout

```text
wloyal\
├── app\               # Native C++17 + WebView2 shell (solusi.exe)
├── harness\           # Pure-Go AI harness (agent loop, SQLite/FTS5, docs/data/research/MCP, embedded UI)
├── ui\                # Vite + React + TypeScript + Tailwind desktop frontend
├── installer\         # Per-user NSIS installer script (solusi.nsi)
├── runtime\           # Pinned llama.cpp commit, explicit-post Hadamard patch, SHA256SUMS
├── build-app.ps1      # Full one-command build + installer pipeline
├── setup.ps1          # Compiles patched llama-server.exe and downloads/verifies loyal-6gb.gguf
└── run.ps1            # Optional CLI-only llama-server launcher
```
