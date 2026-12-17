#ifndef UNICODE
#define UNICODE
#endif
#ifndef _UNICODE
#define _UNICODE
#endif
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX

#include <winsock2.h>
#include <ws2tcpip.h>
#include <windows.h>
#include <commdlg.h>
#include <shellapi.h>
#include <shlobj.h>
#include <bcrypt.h>

#include <webview/webview.h>

#include <atomic>
#include <chrono>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <fstream>
#include <iomanip>
#include <mutex>
#include <sstream>
#include <string>
#include <thread>
#include <vector>

namespace {

constexpr int64_t kModelBytes = 6163839520LL;
constexpr wchar_t kModelUrl[] = L"https://huggingface.co/LoyalAI/loyal-6gb/resolve/main/loyal-6gb.gguf";
constexpr char kDefaultSha256[] = "fd6c4ab8bad7bd626b70c14fe139818b2501c54ced96130672afc01aed8ec079";
constexpr wchar_t kAppTitle[] = L"Loyal 6GB";
constexpr wchar_t kAppVersion[] = L"0.1.0";

enum MenuId : UINT {
    ID_FILE_BROWSER = 1001,
    ID_FILE_DATA    = 1002,
    ID_FILE_MODEL   = 1003,
    ID_FILE_RESTART = 1004,
    ID_FILE_EXIT    = 1005,
    ID_SET_THINK    = 1101,
    ID_CTX_4K       = 1110,
    ID_CTX_8K       = 1111,
    ID_CTX_16K      = 1112,
    ID_HELP_LOG     = 1201,
    ID_HELP_GH      = 1202,
    ID_HELP_ABOUT   = 1203
};

struct AppState {
    std::wstring exeDir;
    std::wstring dataDir;
    std::wstring modelDir;
    std::wstring defaultModelPath;
    std::wstring modelPath;
    std::wstring serverExe;
    std::wstring configPath;
    std::wstring logPath;
    std::string expectedSha256 = kDefaultSha256;

    bool thinking = false;
    int ctxSize = 4096;
    int threads = 4;
    int port = 8080;

    HANDLE hJob = nullptr;
    HANDLE hServerProc = nullptr;
    HANDLE hCurlProc = nullptr;
    std::mutex procMu;

    std::atomic<bool> shuttingDown{false};
    std::atomic<bool> cancelDownload{false};
    std::atomic<int> generation{0};

    HWND hwnd = nullptr;
    HMENU hMenu = nullptr;
    WNDPROC origWndProc = nullptr;
    webview::webview *wv = nullptr;
};

AppState g;

std::string WideToUtf8(const std::wstring &w) {
    if (w.empty()) return {};
    int len = WideCharToMultiByte(CP_UTF8, 0, w.data(), (int)w.size(), nullptr, 0, nullptr, nullptr);
    std::string s(len, '\0');
    WideCharToMultiByte(CP_UTF8, 0, w.data(), (int)w.size(), s.data(), len, nullptr, nullptr);
    return s;
}

std::wstring Utf8ToWide(const std::string &s) {
    if (s.empty()) return {};
    int len = MultiByteToWideChar(CP_UTF8, 0, s.data(), (int)s.size(), nullptr, 0);
    std::wstring w(len, L'\0');
    MultiByteToWideChar(CP_UTF8, 0, s.data(), (int)s.size(), w.data(), len);
    return w;
}

std::string JsonEscape(const std::string &in) {
    std::string out;
    out.reserve(in.size() + 16);
    for (unsigned char c : in) {
        switch (c) {
            case '\"': out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\b': out += "\\b"; break;
            case '\f': out += "\\f"; break;
            case '\n': out += "\\n"; break;
            case '\r': out += "\\r"; break;
            case '\t': out += "\\t"; break;
            default:
                if (c < 0x20) {
                    char buf[8];
                    std::snprintf(buf, sizeof(buf), "\\u%04x", c);
                    out += buf;
                } else {
                    out += (char)c;
                }
        }
    }
    return out;
}

bool FileExists(const std::wstring &path) {
    DWORD attr = GetFileAttributesW(path.c_str());
    return attr != INVALID_FILE_ATTRIBUTES && !(attr & FILE_ATTRIBUTE_DIRECTORY);
}

int64_t GetFileSize64(const std::wstring &path) {
    WIN32_FILE_ATTRIBUTE_DATA fad{};
    if (!GetFileAttributesExW(path.c_str(), GetFileExInfoStandard, &fad)) return -1;
    LARGE_INTEGER li{};
    li.HighPart = (LONG)fad.nFileSizeHigh;
    li.LowPart = fad.nFileSizeLow;
    return li.QuadPart;
}

void EnsureDir(const std::wstring &path) {
    SHCreateDirectoryExW(nullptr, path.c_str(), nullptr);
}

int DetectPhysicalCores() {
    DWORD len = 0;
    GetLogicalProcessorInformation(nullptr, &len);
    if (GetLastError() != ERROR_INSUFFICIENT_BUFFER || len == 0) return 4;
    std::vector<SYSTEM_LOGICAL_PROCESSOR_INFORMATION> buf(len / sizeof(SYSTEM_LOGICAL_PROCESSOR_INFORMATION));
    if (!GetLogicalProcessorInformation(buf.data(), &len)) return 4;
    int cores = 0;
    for (const auto &info : buf) {
        if (info.Relationship == RelationProcessorCore) ++cores;
    }
    return cores >= 1 ? cores : 4;
}

int PickFreePort(int preferred) {
    auto canBind = [](int p) -> int {
        SOCKET s = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
        if (s == INVALID_SOCKET) return 0;
        sockaddr_in addr{};
        addr.sin_family = AF_INET;
        addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
        addr.sin_port = htons((u_short)p);
        int chosen = 0;
        if (bind(s, (sockaddr *)&addr, sizeof(addr)) == 0) {
            int alen = sizeof(addr);
            if (getsockname(s, (sockaddr *)&addr, &alen) == 0) {
                chosen = ntohs(addr.sin_port);
            }
        }
        closesocket(s);
        return chosen;
    };
    if (preferred > 0) {
        int p = canBind(preferred);
        if (p == preferred) return p;
    }
    int p = canBind(0);
    return p > 0 ? p : 8080;
}

bool CheckServerHealth(int port) {
    SOCKET s = socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
    if (s == INVALID_SOCKET) return false;
    DWORD timeout = 800;
    setsockopt(s, SOL_SOCKET, SO_RCVTIMEO, (const char *)&timeout, sizeof(timeout));
    setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, (const char *)&timeout, sizeof(timeout));

    sockaddr_in addr{};
    addr.sin_family = AF_INET;
    addr.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    addr.sin_port = htons((u_short)port);
    if (connect(s, (sockaddr *)&addr, sizeof(addr)) != 0) {
        closesocket(s);
        return false;
    }
    const char req[] = "GET /health HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n";
    send(s, req, (int)sizeof(req) - 1, 0);
    char buf[512]{};
    int n = recv(s, buf, (int)sizeof(buf) - 1, 0);
    closesocket(s);
    if (n <= 0) return false;
    std::string resp(buf, n);
    return resp.find("200") != std::string::npos && resp.find("\"ok\"") != std::string::npos;
}

std::string ReadTailUtf8(const std::wstring &path, size_t maxBytes = 1400) {
    std::ifstream f(WideToUtf8(path), std::ios::binary);
    if (!f) {
        HANDLE h = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_WRITE, nullptr, OPEN_EXISTING, 0, nullptr);
        if (h == INVALID_HANDLE_VALUE) return "(no log output)";
        LARGE_INTEGER sz{};
        GetFileSizeEx(h, &sz);
        int64_t start = sz.QuadPart > (int64_t)maxBytes ? sz.QuadPart - (int64_t)maxBytes : 0;
        LARGE_INTEGER pos{};
        pos.QuadPart = start;
        SetFilePointerEx(h, pos, nullptr, FILE_BEGIN);
        std::string buf((size_t)(sz.QuadPart - start), '\0');
        DWORD got = 0;
        ReadFile(h, buf.data(), (DWORD)buf.size(), &got, nullptr);
        CloseHandle(h);
        buf.resize(got);
        return buf.empty() ? "(empty log)" : buf;
    }
    f.seekg(0, std::ios::end);
    auto sz = f.tellg();
    size_t len = (size_t)sz;
    if (len > maxBytes) {
        f.seekg((std::streamoff)(len - maxBytes));
        len = maxBytes;
    } else {
        f.seekg(0);
    }
    std::string buf(len, '\0');
    f.read(buf.data(), (std::streamsize)len);
    return buf.empty() ? "(empty log)" : buf;
}

void LoadConfig() {
    wchar_t buf[MAX_PATH * 4]{};
    GetPrivateProfileStringW(L"loyal", L"model_path", L"", buf, (DWORD)std::size(buf), g.configPath.c_str());
    if (buf[0] != L'\0' && FileExists(buf)) {
        g.modelPath = buf;
    }
    g.thinking = GetPrivateProfileIntW(L"loyal", L"thinking", 0, g.configPath.c_str()) != 0;
    int ctx = (int)GetPrivateProfileIntW(L"loyal", L"ctx_size", 4096, g.configPath.c_str());
    if (ctx == 4096 || ctx == 8192 || ctx == 16384 || ctx == 32768) {
        g.ctxSize = ctx;
    }
}

void SaveConfig() {
    EnsureDir(g.dataDir);
    WritePrivateProfileStringW(L"loyal", L"model_path", g.modelPath.c_str(), g.configPath.c_str());
    WritePrivateProfileStringW(L"loyal", L"thinking", g.thinking ? L"1" : L"0", g.configPath.c_str());
    WritePrivateProfileStringW(L"loyal", L"ctx_size", std::to_wstring(g.ctxSize).c_str(), g.configPath.c_str());
}

void ResolveInitialModel() {
    if (!g.modelPath.empty() && FileExists(g.modelPath)) return;
    std::vector<std::wstring> candidates = {
        g.exeDir + L"\\model\\loyal-6gb.gguf",
        g.exeDir + L"\\..\\model\\loyal-6gb.gguf",
        g.defaultModelPath
    };
    for (const auto &c : candidates) {
        wchar_t full[MAX_PATH * 4]{};
        if (GetFullPathNameW(c.c_str(), (DWORD)std::size(full), full, nullptr) > 0 && FileExists(full)) {
            if (GetFileSize64(full) == kModelBytes) {
                g.modelPath = full;
                return;
            }
        }
    }
}

void LoadExpectedSha256() {
    std::vector<std::wstring> candidates = {
        g.exeDir + L"\\runtime\\SHA256SUMS",
        g.exeDir + L"\\..\\runtime\\SHA256SUMS"
    };
    for (const auto &c : candidates) {
        if (!FileExists(c)) continue;
        std::string txt = ReadTailUtf8(c, 256);
        auto sp = txt.find_first_of(" \t\r\n");
        std::string sha = (sp == std::string::npos) ? txt : txt.substr(0, sp);
        if (sha.size() == 64) {
            for (char &ch : sha) {
                if (ch >= 'A' && ch <= 'F') ch = (char)(ch - 'A' + 'a');
            }
            g.expectedSha256 = sha;
            return;
        }
    }
}

void StopProcessHandle(HANDLE &h) {
    if (!h) return;
    TerminateProcess(h, 0);
    WaitForSingleObject(h, 3000);
    CloseHandle(h);
    h = nullptr;
}

void StopServer() {
    std::lock_guard<std::mutex> lk(g.procMu);
    StopProcessHandle(g.hServerProc);
}

void StopCurl() {
    std::lock_guard<std::mutex> lk(g.procMu);
    StopProcessHandle(g.hCurlProc);
}

void UpdateMenuChecks() {
    if (!g.hMenu) return;
    CheckMenuItem(g.hMenu, ID_SET_THINK, MF_BYCOMMAND | (g.thinking ? MF_CHECKED : MF_UNCHECKED));
    CheckMenuRadioItem(g.hMenu, ID_CTX_4K, ID_CTX_16K,
                       g.ctxSize >= 16384 ? ID_CTX_16K : (g.ctxSize >= 8192 ? ID_CTX_8K : ID_CTX_4K),
                       MF_BYCOMMAND);
}

void DispatchJs(const std::string &js) {
    if (g.shuttingDown || !g.wv) return;
    g.wv->dispatch([js]() {
        if (!g.shuttingDown && g.wv) {
            g.wv->eval(js);
        }
    });
}

void SetUiState(const std::string &mode, const std::string &title, const std::string &detail,
                double pct = -1.0, const std::string &sub = "") {
    std::ostringstream oss;
    oss << "if(window.__setState)window.__setState("
        << "\"" << JsonEscape(mode) << "\","
        << "\"" << JsonEscape(title) << "\","
        << "\"" << JsonEscape(detail) << "\","
        << std::fixed << std::setprecision(1) << pct << ","
        << "\"" << JsonEscape(sub) << "\");";
    DispatchJs(oss.str());
}

const char kLauncherHtml[] = R"HTML(<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>Loyal 6GB</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
    background: radial-gradient(circle at top, #13203a 0%, #0b1120 65%);
    color: #e2e8f0; font-family: "Segoe UI", system-ui, -apple-system, sans-serif;
    padding: 24px;
  }
  .card {
    width: 100%; max-width: 520px; background: rgba(17, 24, 39, 0.92);
    border: 1px solid rgba(56, 189, 248, 0.22); border-radius: 16px;
    padding: 32px; box-shadow: 0 24px 60px rgba(0, 0, 0, 0.45);
  }
  .brand { display: flex; align-items: center; gap: 14px; margin-bottom: 18px; }
  .logo {
    width: 46px; height: 46px; border-radius: 12px; position: relative; flex: none;
    background: linear-gradient(135deg, #0f172a, #1e293b);
    border: 1px solid rgba(56, 189, 248, 0.45);
  }
  .logo::before {
    content: ""; position: absolute; left: 13px; top: 10px; width: 7px; height: 24px;
    background: linear-gradient(135deg, #38bdf8, #818cf8); border-radius: 2px;
  }
  .logo::after {
    content: ""; position: absolute; left: 13px; top: 27px; width: 20px; height: 7px;
    background: linear-gradient(135deg, #38bdf8, #818cf8); border-radius: 2px;
  }
  .dot {
    position: absolute; right: 11px; top: 11px; width: 7px; height: 7px;
    background: #34d399; border-radius: 50%;
  }
  h1 { margin: 0; font-size: 21px; font-weight: 650; letter-spacing: -0.01em; }
  .tag { font-size: 12px; color: #94a3b8; margin-top: 2px; }
  .title { font-size: 16px; font-weight: 600; margin: 14px 0 8px; color: #f8fafc; }
  .detail {
    font-size: 13.5px; line-height: 1.55; color: #cbd5e1; margin: 0 0 18px;
    white-space: pre-wrap; word-break: break-word;
  }
  .logbox {
    display: none; background: #020617; border: 1px solid #334155; border-radius: 8px;
    padding: 12px; font-family: Consolas, monospace; font-size: 11.5px; color: #fca5a5;
    max-height: 180px; overflow: auto; white-space: pre-wrap; margin-bottom: 16px;
  }
  .bar-wrap {
    display: none; height: 10px; background: #1e293b; border-radius: 999px;
    overflow: hidden; margin-bottom: 10px; border: 1px solid rgba(148,163,184,0.15);
  }
  .bar {
    height: 100%; width: 0%; border-radius: 999px;
    background: linear-gradient(90deg, #38bdf8, #818cf8, #34d399);
    transition: width 0.25s ease;
  }
  .bar.indet {
    width: 38%; animation: slide 1.2s ease-in-out infinite;
  }
  @keyframes slide {
    0% { transform: translateX(-110%); }
    100% { transform: translateX(280%); }
  }
  .sub { font-size: 12px; color: #94a3b8; min-height: 18px; margin-bottom: 18px; }
  .actions { display: flex; flex-wrap: wrap; gap: 10px; }
  button {
    border: 0; border-radius: 9px; padding: 10px 16px; font-size: 13.5px; font-weight: 600;
    cursor: pointer; transition: opacity 0.15s, transform 0.05s;
  }
  button:active { transform: translateY(1px); }
  button.primary { background: linear-gradient(135deg, #0ea5e9, #6366f1); color: #fff; }
  button.secondary { background: #1e293b; color: #e2e8f0; border: 1px solid #334155; }
  button.danger { background: #7f1d1d; color: #fecaca; }
  button:hover { opacity: 0.92; }
  .hint { margin-top: 18px; font-size: 11.5px; color: #64748b; line-height: 1.5; }
</style>
</head>
<body>
<div class="card">
  <div class="brand">
    <div class="logo"><div class="dot"></div></div>
    <div>
      <h1>Loyal 6GB</h1>
      <div class="tag">27B ternary local AI &middot; 100% offline after download</div>
    </div>
  </div>
  <div id="title" class="title">Preparing&hellip;</div>
  <div id="detail" class="detail">Checking local model files.</div>
  <div id="logbox" class="logbox"></div>
  <div id="barWrap" class="bar-wrap"><div id="bar" class="bar indet"></div></div>
  <div id="sub" class="sub"></div>
  <div id="actions" class="actions"></div>
  <div class="hint">Tip: Use the <b>Settings</b> menu above anytime to toggle Thinking Mode (off by default for faster CPU replies) or change context size.</div>
</div>
<script>
window.__setState = function(mode, title, detail, pct, sub) {
  document.getElementById('title').textContent = title;
  var det = document.getElementById('detail');
  var log = document.getElementById('logbox');
  if (mode === 'error') {
    det.textContent = 'Loyal 6GB could not start. Details:';
    log.style.display = 'block';
    log.textContent = detail;
  } else {
    det.textContent = detail;
    log.style.display = 'none';
  }
  var bw = document.getElementById('barWrap');
  var bar = document.getElementById('bar');
  if (mode === 'loading' || mode === 'downloading') {
    bw.style.display = 'block';
    if (pct < 0) {
      bar.className = 'bar indet';
      bar.style.width = '38%';
    } else {
      bar.className = 'bar';
      bar.style.width = Math.max(0, Math.min(100, pct)) + '%';
    }
  } else {
    bw.style.display = 'none';
  }
  document.getElementById('sub').textContent = sub || '';
  var act = document.getElementById('actions');
  act.innerHTML = '';
  function addBtn(label, cls, fn) {
    var b = document.createElement('button');
    b.className = cls; b.textContent = label; b.onclick = fn;
    act.appendChild(b);
  }
  if (mode === 'setup') {
    addBtn(pct > 0 ? 'Resume Download' : 'Download Model (6.16 GB)', 'primary', function(){ appStartDownload(); });
    addBtn('Select Existing .gguf\u2026', 'secondary', function(){ appBrowseModel(); });
  } else if (mode === 'downloading') {
    addBtn('Cancel', 'danger', function(){ appCancelDownload(); });
  } else if (mode === 'error') {
    addBtn('Retry', 'primary', function(){ appRetry(); });
    addBtn('Select Model\u2026', 'secondary', function(){ appBrowseModel(); });
    addBtn('Open Log', 'secondary', function(){ appOpenLog(); });
  }
};
window.addEventListener('DOMContentLoaded', function() {
  if (window.appReady) appReady();
});
</script>
</body>
</html>)HTML";

void ShowLauncherHtml() {
    if (g.shuttingDown || !g.wv) return;
    g.wv->dispatch([]() {
        if (!g.shuttingDown && g.wv) {
            g.wv->set_html(kLauncherHtml);
        }
    });
}

void ShowSetupScreen() {
    int64_t partial = GetFileSize64(g.defaultModelPath);
    double pct = (partial > 0 && partial < kModelBytes) ? (100.0 * (double)partial / (double)kModelBytes) : 0.0;
    std::ostringstream detail;
    detail << "Download the official Loyal 6GB model once (6.16 GB, Apache 2.0) to run completely offline.\n\n"
           << "Save location:\n" << WideToUtf8(g.defaultModelPath);
    std::ostringstream sub;
    if (pct > 0.0) {
        sub << "Partial download found: " << std::fixed << std::setprecision(2)
            << ((double)partial / (1024.0 * 1024.0 * 1024.0)) << " / 5.74 GiB (" << std::setprecision(1) << pct << "%)";
    } else {
        sub << "Resumable download with automatic SHA-256 verification.";
    }
    SetUiState("setup", "One-time model setup", detail.str(), pct, sub.str());
}

void LaunchServerAsync(bool reloadHtml) {
    int gen = ++g.generation;
    StopServer();
    StopCurl();

    if (reloadHtml) {
        // DOMContentLoaded in kLauncherHtml calls appReady(), which calls LaunchServerAsync(false) once.
        ShowLauncherHtml();
        return;
    }

    if (!FileExists(g.serverExe)) {
        SetUiState("error", "Missing llama-server.exe",
                   "Expected server binary at:\n" + WideToUtf8(g.serverExe) + "\n\nPlease reinstall Loyal 6GB.");
        return;
    }

    if (g.modelPath.empty() || !FileExists(g.modelPath)) {
        ShowSetupScreen();
        return;
    }

    std::ostringstream detail;
    detail << "Loading model into memory (usually 5-15 seconds on SSD).\n"
           << "Context: " << g.ctxSize << " tokens  |  Threads: " << g.threads
           << "  |  Thinking: " << (g.thinking ? "ON" : "OFF");
    SetUiState("loading", "Starting Loyal 6GB\u2026", detail.str(), -1.0, WideToUtf8(g.modelPath));

    std::thread([gen]() {
        EnsureDir(g.dataDir);
        g.port = PickFreePort(8080);

        SECURITY_ATTRIBUTES sa{};
        sa.nLength = sizeof(sa);
        sa.bInheritHandle = TRUE;
        HANDLE hLog = CreateFileW(g.logPath.c_str(), GENERIC_WRITE, FILE_SHARE_READ, &sa,
                                  CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);

        std::wostringstream cmd;
        cmd << L"\"" << g.serverExe << L"\""
            << L" --model \"" << g.modelPath << L"\""
            << L" --alias loyal"
            << L" --ctx-size " << g.ctxSize
            << L" --threads " << g.threads
            << L" --gpu-layers 0"
            << L" --flash-attn auto"
            << L" --jinja"
            << L" --reasoning-format deepseek"
            << L" --temp 1.0 --top-p 0.95 --top-k 20 --min-p 0"
            << L" --presence-penalty 1.5"
            << L" --host 127.0.0.1"
            << L" --port " << g.port;
        if (!g.thinking) {
            cmd << L" --chat-template-kwargs \"{\\\"enable_thinking\\\":false}\"";
        }
        std::wstring cmdStr = cmd.str();

        STARTUPINFOW si{};
        si.cb = sizeof(si);
        si.dwFlags = STARTF_USESHOWWINDOW;
        si.wShowWindow = SW_HIDE;
        if (hLog != INVALID_HANDLE_VALUE) {
            si.dwFlags |= STARTF_USESTDHANDLES;
            si.hStdOutput = hLog;
            si.hStdError = hLog;
            si.hStdInput = GetStdHandle(STD_INPUT_HANDLE);
        }

        PROCESS_INFORMATION pi{};
        BOOL ok = CreateProcessW(g.serverExe.c_str(), cmdStr.data(), nullptr, nullptr,
                                 hLog != INVALID_HANDLE_VALUE, CREATE_NO_WINDOW,
                                 nullptr, g.exeDir.c_str(), &si, &pi);
        if (hLog != INVALID_HANDLE_VALUE) CloseHandle(hLog);

        if (!ok) {
            SetUiState("error", "Failed to start server",
                       "CreateProcessW failed with error " + std::to_string(GetLastError()));
            return;
        }
        if (g.hJob) AssignProcessToJobObject(g.hJob, pi.hProcess);
        CloseHandle(pi.hThread);
        {
            std::lock_guard<std::mutex> lk(g.procMu);
            g.hServerProc = pi.hProcess;
        }

        auto t0 = std::chrono::steady_clock::now();
        while (!g.shuttingDown && g.generation.load() == gen) {
            DWORD code = STILL_ACTIVE;
            {
                std::lock_guard<std::mutex> lk(g.procMu);
                if (!g.hServerProc) return;
                GetExitCodeProcess(g.hServerProc, &code);
            }
            if (code != STILL_ACTIVE) {
                SetUiState("error", "Server exited unexpectedly",
                           "Exit code: " + std::to_string(code) + "\n\n" + ReadTailUtf8(g.logPath));
                return;
            }
            if (CheckServerHealth(g.port)) {
                std::string url = "http://127.0.0.1:" + std::to_string(g.port) + "/";
                g.wv->dispatch([gen, url]() {
                    if (!g.shuttingDown && g.generation.load() == gen && g.wv) {
                        g.wv->navigate(url);
                    }
                });
                return;
            }
            auto elapsed = std::chrono::duration_cast<std::chrono::seconds>(
                               std::chrono::steady_clock::now() - t0).count();
            if (elapsed > 180) {
                SetUiState("error", "Server startup timed out", ReadTailUtf8(g.logPath));
                return;
            }
            std::this_thread::sleep_for(std::chrono::milliseconds(300));
        }
    }).detach();
}

bool VerifySha256File(const std::wstring &path, const std::string &expected, int gen, std::string &outHex) {
    BCRYPT_ALG_HANDLE hAlg = nullptr;
    BCRYPT_HASH_HANDLE hHash = nullptr;
    DWORD objLen = 0, cbData = 0, hashLen = 0;
    if (BCryptOpenAlgorithmProvider(&hAlg, BCRYPT_SHA256_ALGORITHM, nullptr, 0) != 0) return false;
    BCryptGetProperty(hAlg, BCRYPT_OBJECT_LENGTH, (PUCHAR)&objLen, sizeof(objLen), &cbData, 0);
    BCryptGetProperty(hAlg, BCRYPT_HASH_LENGTH, (PUCHAR)&hashLen, sizeof(hashLen), &cbData, 0);
    std::vector<BYTE> hashObj(objLen), hash(hashLen);
    if (BCryptCreateHash(hAlg, &hHash, hashObj.data(), objLen, nullptr, 0, 0) != 0) {
        BCryptCloseAlgorithmProvider(hAlg, 0);
        return false;
    }

    HANDLE hFile = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr,
                               OPEN_EXISTING, FILE_FLAG_SEQUENTIAL_SCAN, nullptr);
    if (hFile == INVALID_HANDLE_VALUE) {
        BCryptDestroyHash(hHash);
        BCryptCloseAlgorithmProvider(hAlg, 0);
        return false;
    }

    std::vector<BYTE> buf(4 * 1024 * 1024);
    int64_t total = GetFileSize64(path);
    int64_t done = 0;
    auto lastUi = std::chrono::steady_clock::now();
    bool ok = true;
    while (!g.shuttingDown && !g.cancelDownload && g.generation.load() == gen) {
        DWORD got = 0;
        if (!ReadFile(hFile, buf.data(), (DWORD)buf.size(), &got, nullptr)) { ok = false; break; }
        if (got == 0) break;
        if (BCryptHashData(hHash, buf.data(), got, 0) != 0) { ok = false; break; }
        done += got;
        auto now = std::chrono::steady_clock::now();
        if (now - lastUi >= std::chrono::milliseconds(300) && total > 0) {
            lastUi = now;
            double pct = 100.0 * (double)done / (double)total;
            std::ostringstream sub;
            sub << std::fixed << std::setprecision(1) << pct << "% verified";
            SetUiState("downloading", "Verifying SHA-256\u2026",
                       "Checking file integrity against the official Loyal 6GB checksum.", pct, sub.str());
        }
    }
    CloseHandle(hFile);

    if (ok && !g.shuttingDown && !g.cancelDownload && g.generation.load() == gen) {
        ok = (BCryptFinishHash(hHash, hash.data(), hashLen, 0) == 0);
    } else {
        ok = false;
    }
    BCryptDestroyHash(hHash);
    BCryptCloseAlgorithmProvider(hAlg, 0);
    if (!ok) return false;

    std::ostringstream hex;
    hex << std::hex << std::setfill('0');
    for (BYTE b : hash) hex << std::setw(2) << (int)b;
    outHex = hex.str();
    return outHex == expected;
}

void StartDownloadAsync() {
    int gen = ++g.generation;
    g.cancelDownload = false;
    StopServer();
    StopCurl();

    std::thread([gen]() {
        EnsureDir(g.modelDir);
        int64_t existing = GetFileSize64(g.defaultModelPath);
        if (existing > kModelBytes) {
            DeleteFileW(g.defaultModelPath.c_str());
            existing = 0;
        }

        if (existing != kModelBytes) {
            SetUiState("downloading", "Downloading Loyal 6GB\u2026",
                       "Fetching loyal-6gb.gguf from Hugging Face (resumable if interrupted).",
                       existing > 0 ? 100.0 * (double)existing / (double)kModelBytes : 0.0,
                       "Connecting\u2026");

            std::wostringstream cmd;
            cmd << L"curl.exe -fsSL -C - --retry 5 --retry-delay 3 \"" << kModelUrl
                << L"\" -o \"" << g.defaultModelPath << L"\"";
            std::wstring cmdStr = cmd.str();

            STARTUPINFOW si{};
            si.cb = sizeof(si);
            si.dwFlags = STARTF_USESHOWWINDOW;
            si.wShowWindow = SW_HIDE;
            PROCESS_INFORMATION pi{};
            BOOL ok = CreateProcessW(nullptr, cmdStr.data(), nullptr, nullptr, FALSE,
                                     CREATE_NO_WINDOW, nullptr, g.modelDir.c_str(), &si, &pi);
            if (!ok) {
                SetUiState("error", "Download failed", "Could not start curl.exe (error " + std::to_string(GetLastError()) + ").");
                return;
            }
            if (g.hJob) AssignProcessToJobObject(g.hJob, pi.hProcess);
            CloseHandle(pi.hThread);
            {
                std::lock_guard<std::mutex> lk(g.procMu);
                g.hCurlProc = pi.hProcess;
            }

            int64_t prevBytes = existing > 0 ? existing : 0;
            auto prevTime = std::chrono::steady_clock::now();
            double smoothBps = 0.0;

            while (!g.shuttingDown && !g.cancelDownload && g.generation.load() == gen) {
                DWORD code = STILL_ACTIVE;
                {
                    std::lock_guard<std::mutex> lk(g.procMu);
                    if (!g.hCurlProc) break;
                    GetExitCodeProcess(g.hCurlProc, &code);
                }
                int64_t cur = GetFileSize64(g.defaultModelPath);
                if (cur < 0) cur = 0;
                auto now = std::chrono::steady_clock::now();
                double dt = std::chrono::duration<double>(now - prevTime).count();
                if (dt >= 0.8) {
                    double inst = (double)(cur - prevBytes) / dt;
                    smoothBps = (smoothBps <= 0.0) ? inst : (0.7 * smoothBps + 0.3 * inst);
                    prevBytes = cur;
                    prevTime = now;
                }
                double pct = 100.0 * (double)cur / (double)kModelBytes;
                std::ostringstream sub;
                sub << std::fixed << std::setprecision(2)
                    << ((double)cur / (1024.0 * 1024.0 * 1024.0)) << " / 5.74 GiB ("
                    << std::setprecision(1) << pct << "%)";
                if (smoothBps > 1024.0) {
                    sub << "  \xC2\xB7  " << std::setprecision(2) << (smoothBps / (1024.0 * 1024.0)) << " MB/s";
                    int64_t eta = (int64_t)((double)(kModelBytes - cur) / smoothBps);
                    if (eta > 0 && eta < 86400) {
                        int m = (int)(eta / 60);
                        int s = (int)(eta % 60);
                        sub << "  \xC2\xB7  ETA " << m << "m " << s << "s";
                    }
                }
                SetUiState("downloading", "Downloading Loyal 6GB\u2026",
                           "Fetching loyal-6gb.gguf from Hugging Face (resumable if interrupted).", pct, sub.str());

                if (code != STILL_ACTIVE) {
                    StopCurl();
                    if (code != 0) {
                        SetUiState("error", "Download interrupted",
                                   "curl.exe exited with code " + std::to_string(code) +
                                   ". Click Retry or Restart to resume from where it stopped.");
                        return;
                    }
                    break;
                }
                std::this_thread::sleep_for(std::chrono::milliseconds(500));
            }
            if (g.cancelDownload || g.shuttingDown || g.generation.load() != gen) {
                StopCurl();
                if (!g.shuttingDown && g.generation.load() == gen) ShowSetupScreen();
                return;
            }
        }

        std::string actualHex;
        if (!VerifySha256File(g.defaultModelPath, g.expectedSha256, gen, actualHex)) {
            if (!g.shuttingDown && g.generation.load() == gen) {
                if (g.cancelDownload) {
                    ShowSetupScreen();
                } else {
                    SetUiState("error", "SHA-256 verification failed",
                               "Expected: " + g.expectedSha256 + "\nActual  : " + actualHex +
                               "\n\nDelete or re-download:\n" + WideToUtf8(g.defaultModelPath));
                }
            }
            return;
        }

        g.modelPath = g.defaultModelPath;
        SaveConfig();
        LaunchServerAsync(false);
    }).detach();
}

void BrowseForModel() {
    wchar_t fileBuf[MAX_PATH * 4]{};
    OPENFILENAMEW ofn{};
    ofn.lStructSize = sizeof(ofn);
    ofn.hwndOwner = g.hwnd;
    ofn.lpstrFilter = L"GGUF Model (*.gguf)\0*.gguf\0All Files (*.*)\0*.*\0";
    ofn.lpstrFile = fileBuf;
    ofn.nMaxFile = (DWORD)std::size(fileBuf);
    ofn.lpstrTitle = L"Select loyal-6gb.gguf";
    ofn.Flags = OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR;
    if (GetOpenFileNameW(&ofn)) {
        g.modelPath = fileBuf;
        SaveConfig();
        LaunchServerAsync(true);
    }
}

LRESULT CALLBACK SubclassWndProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    if (msg == WM_COMMAND) {
        switch (LOWORD(wp)) {
            case ID_FILE_BROWSER: {
                std::wstring url = L"http://127.0.0.1:" + std::to_wstring(g.port) + L"/";
                ShellExecuteW(hwnd, L"open", url.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            }
            case ID_FILE_DATA:
                EnsureDir(g.dataDir);
                ShellExecuteW(hwnd, L"open", g.dataDir.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_FILE_MODEL:
                BrowseForModel();
                return 0;
            case ID_FILE_RESTART:
                LaunchServerAsync(true);
                return 0;
            case ID_FILE_EXIT:
                DestroyWindow(hwnd);
                return 0;
            case ID_SET_THINK:
                g.thinking = !g.thinking;
                SaveConfig();
                UpdateMenuChecks();
                if (!g.modelPath.empty() && FileExists(g.modelPath)) LaunchServerAsync(true);
                return 0;
            case ID_CTX_4K:
            case ID_CTX_8K:
            case ID_CTX_16K:
                g.ctxSize = (LOWORD(wp) == ID_CTX_16K) ? 16384 : (LOWORD(wp) == ID_CTX_8K ? 8192 : 4096);
                SaveConfig();
                UpdateMenuChecks();
                if (!g.modelPath.empty() && FileExists(g.modelPath)) LaunchServerAsync(true);
                return 0;
            case ID_HELP_LOG:
                ShellExecuteW(hwnd, L"open", g.logPath.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_HELP_GH:
                ShellExecuteW(hwnd, L"open", L"https://github.com/soliluqoy/wloyal", nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_HELP_ABOUT: {
                std::wstring about = std::wstring(kAppTitle) + L" v" + kAppVersion +
                    L"\n\nLocal 27B ternary AI (LoyalAI/loyal-6gb, Apache 2.0)\n"
                    L"Powered by patched llama.cpp + WebView2.\n\n"
                    L"OpenAI-compatible API:\nhttp://127.0.0.1:" + std::to_wstring(g.port) + L"/v1";
                MessageBoxW(hwnd, about.c_str(), L"About Loyal 6GB", MB_OK | MB_ICONINFORMATION);
                return 0;
            }
        }
    }
    return CallWindowProcW(g.origWndProc, hwnd, msg, wp, lp);
}

BOOL CALLBACK FocusExistingEnum(HWND hwnd, LPARAM) {
    wchar_t title[128]{};
    if (IsWindowVisible(hwnd) && GetWindowTextW(hwnd, title, 128) > 0) {
        if (wcsncmp(title, kAppTitle, wcslen(kAppTitle)) == 0) {
            ShowWindow(hwnd, SW_RESTORE);
            SetForegroundWindow(hwnd);
            return FALSE;
        }
    }
    return TRUE;
}

void ApplyWindowChrome(HWND hwnd) {
    HINSTANCE hInst = GetModuleHandleW(nullptr);
    HICON hBig = (HICON)LoadImageW(hInst, MAKEINTRESOURCEW(101), IMAGE_ICON, 32, 32, LR_DEFAULTCOLOR);
    HICON hSmall = (HICON)LoadImageW(hInst, MAKEINTRESOURCEW(101), IMAGE_ICON, 16, 16, LR_DEFAULTCOLOR);
    if (hBig) SendMessageW(hwnd, WM_SETICON, ICON_BIG, (LPARAM)hBig);
    if (hSmall) SendMessageW(hwnd, WM_SETICON, ICON_SMALL, (LPARAM)hSmall);

    HMODULE hDwm = LoadLibraryW(L"dwmapi.dll");
    if (hDwm) {
        using DwmSetFn = HRESULT(WINAPI *)(HWND, DWORD, LPCVOID, DWORD);
        auto fn = (DwmSetFn)GetProcAddress(hDwm, "DwmSetWindowAttribute");
        if (fn) {
            BOOL dark = TRUE;
            if (FAILED(fn(hwnd, 20, &dark, sizeof(dark)))) {
                fn(hwnd, 19, &dark, sizeof(dark));
            }
        }
        FreeLibrary(hDwm);
    }

    HMENU hBar = CreateMenu();
    HMENU hFile = CreatePopupMenu();
    AppendMenuW(hFile, MF_STRING, ID_FILE_BROWSER, L"Open in &Browser");
    AppendMenuW(hFile, MF_STRING, ID_FILE_DATA, L"Open &Data Folder");
    AppendMenuW(hFile, MF_STRING, ID_FILE_MODEL, L"Select &Model File...");
    AppendMenuW(hFile, MF_SEPARATOR, 0, nullptr);
    AppendMenuW(hFile, MF_STRING, ID_FILE_RESTART, L"&Restart Server");
    AppendMenuW(hFile, MF_STRING, ID_FILE_EXIT, L"E&xit");
    AppendMenuW(hBar, MF_POPUP, (UINT_PTR)hFile, L"&File");

    HMENU hSet = CreatePopupMenu();
    AppendMenuW(hSet, MF_STRING, ID_SET_THINK, L"&Thinking Mode (slower, deeper)");
    HMENU hCtx = CreatePopupMenu();
    AppendMenuW(hCtx, MF_STRING, ID_CTX_4K, L"4096 (Default - 16 GB RAM)");
    AppendMenuW(hCtx, MF_STRING, ID_CTX_8K, L"8192 (Medium)");
    AppendMenuW(hCtx, MF_STRING, ID_CTX_16K, L"16384 (Large / for omp)");
    AppendMenuW(hSet, MF_POPUP, (UINT_PTR)hCtx, L"&Context Window");
    AppendMenuW(hBar, MF_POPUP, (UINT_PTR)hSet, L"&Settings");

    HMENU hHelp = CreatePopupMenu();
    AppendMenuW(hHelp, MF_STRING, ID_HELP_LOG, L"View Server &Log");
    AppendMenuW(hHelp, MF_STRING, ID_HELP_GH, L"&GitHub Repository");
    AppendMenuW(hHelp, MF_SEPARATOR, 0, nullptr);
    AppendMenuW(hHelp, MF_STRING, ID_HELP_ABOUT, L"&About Loyal 6GB");
    AppendMenuW(hBar, MF_POPUP, (UINT_PTR)hHelp, L"&Help");

    g.hMenu = hBar;
    SetMenu(hwnd, hBar);
    UpdateMenuChecks();

    g.origWndProc = (WNDPROC)SetWindowLongPtrW(hwnd, GWLP_WNDPROC, (LONG_PTR)SubclassWndProc);
    SetWindowPos(hwnd, nullptr, 0, 0, 0, 0, SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_FRAMECHANGED);

    RECT rc{};
    GetClientRect(hwnd, &rc);
    PostMessageW(hwnd, WM_SIZE, SIZE_RESTORED, MAKELPARAM(rc.right - rc.left, rc.bottom - rc.top));
}

} // namespace

int WINAPI wWinMain(HINSTANCE, HINSTANCE, PWSTR, int) {
    HANDLE hMutex = CreateMutexW(nullptr, TRUE, L"Local\\wloyal_desktop_app_v1");
    if (GetLastError() == ERROR_ALREADY_EXISTS) {
        EnumWindows(FocusExistingEnum, 0);
        if (hMutex) CloseHandle(hMutex);
        return 0;
    }

    WSADATA wsa{};
    WSAStartup(MAKEWORD(2, 2), &wsa);

    wchar_t exeBuf[MAX_PATH * 4]{};
    GetModuleFileNameW(nullptr, exeBuf, (DWORD)std::size(exeBuf));
    g.exeDir = exeBuf;
    auto slash = g.exeDir.find_last_of(L"\\/");
    if (slash != std::wstring::npos) g.exeDir.resize(slash);

    PWSTR localAppData = nullptr;
    if (SUCCEEDED(SHGetKnownFolderPath(FOLDERID_LocalAppData, 0, nullptr, &localAppData)) && localAppData) {
        g.dataDir = std::wstring(localAppData) + L"\\wloyal";
        CoTaskMemFree(localAppData);
    } else {
        g.dataDir = g.exeDir + L"\\data";
    }
    g.modelDir = g.dataDir + L"\\model";
    g.defaultModelPath = g.modelDir + L"\\loyal-6gb.gguf";
    g.serverExe = g.exeDir + L"\\llama-server.exe";
    g.configPath = g.dataDir + L"\\config.ini";
    g.logPath = g.dataDir + L"\\server.log";
    g.threads = DetectPhysicalCores();

    EnsureDir(g.dataDir);
    std::wstring wvData = g.dataDir + L"\\webview2";
    EnsureDir(wvData);
    SetEnvironmentVariableW(L"WEBVIEW2_USER_DATA_FOLDER", wvData.c_str());

    g.hJob = CreateJobObjectW(nullptr, nullptr);
    if (g.hJob) {
        JOBOBJECT_EXTENDED_LIMIT_INFORMATION jeli{};
        jeli.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
        SetInformationJobObject(g.hJob, JobObjectExtendedLimitInformation, &jeli, sizeof(jeli));
    }

    LoadExpectedSha256();
    LoadConfig();
    ResolveInitialModel();

    try {
        webview::webview w(false, nullptr);
        g.wv = &w;
        w.set_title("Loyal 6GB");
        w.set_size(1120, 760, WEBVIEW_HINT_NONE);

        auto winRes = w.window();
        if (winRes.ok() && winRes.value()) {
            g.hwnd = (HWND)winRes.value();
            ApplyWindowChrome(g.hwnd);
        }

        w.bind("appReady", [](const std::string &) -> std::string {
            if (!g.modelPath.empty() && FileExists(g.modelPath)) {
                LaunchServerAsync(false);
            } else {
                ShowSetupScreen();
            }
            return "null";
        });
        w.bind("appStartDownload", [](const std::string &) -> std::string {
            StartDownloadAsync();
            return "null";
        });
        w.bind("appCancelDownload", [](const std::string &) -> std::string {
            g.cancelDownload = true;
            StopCurl();
            return "null";
        });
        w.bind("appBrowseModel", [](const std::string &) -> std::string {
            if (g.wv) g.wv->dispatch([]() { BrowseForModel(); });
            return "null";
        });
        w.bind("appRetry", [](const std::string &) -> std::string {
            LaunchServerAsync(false);
            return "null";
        });
        w.bind("appOpenLog", [](const std::string &) -> std::string {
            ShellExecuteW(g.hwnd, L"open", g.logPath.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
            return "null";
        });

        w.set_html(kLauncherHtml);
        w.run();
    } catch (const std::exception &ex) {
        std::wstring msg = L"Could not initialize Microsoft Edge WebView2:\n" + Utf8ToWide(ex.what()) +
            L"\n\nPlease install the WebView2 Runtime from:\nhttps://developer.microsoft.com/microsoft-edge/webview2/";
        MessageBoxW(nullptr, msg.c_str(), kAppTitle, MB_OK | MB_ICONERROR);
    }

    g.shuttingDown = true;
    g.wv = nullptr;
    StopServer();
    StopCurl();
    if (g.hJob) CloseHandle(g.hJob);
    WSACleanup();
    if (hMutex) CloseHandle(hMutex);
    return 0;
}
