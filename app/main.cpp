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

struct ModelSpec {
    const char *id;
    const char *name;
    const char *subtitle;
    const char *sizeLabel;
    const char *gibLabel;
    const wchar_t *filename;
    const wchar_t *url;
    int64_t bytes;
    const char *defaultSha256;
    const char *alias;
    const char *family;
    const wchar_t *cacheTypeK;
    const wchar_t *cacheTypeV;
    bool useDeltaNetCheckpoints;
    bool noReasoningPreserve;
    const wchar_t *defaultTemp;
    const wchar_t *presencePenalty;
};

constexpr ModelSpec kModels[] = {
    {
        "loyal-6gb",
        "Loyal 6GB",
        "27B Ternary \xC2\xB7 Flagship depth \xC2\xB7 16 GB+ RAM",
        "6.16 GB",
        "5.74 GiB",
        L"loyal-6gb.gguf",
        L"https://huggingface.co/LoyalAI/loyal-6gb/resolve/main/loyal-6gb.gguf",
        6163839520LL,
        "fd6c4ab8bad7bd626b70c14fe139818b2501c54ced96130672afc01aed8ec079",
        "loyal",
        "loyal",
        L"q8_0",
        L"q4_0",
        true,
        true,
        L"0.7",
        L"1.5"
    },
    {
        "nanbeige-4.3-3b-q6",
        "Nanbeige4.3-3B (Q6_K)",
        "3B Looped \xC2\xB7 Recommended compact \xC2\xB7 8\xE2\x80\x93" "16 GB RAM",
        "3.72 GB",
        "3.47 GiB",
        L"Nanbeige4.3-3B-Q6_K.gguf",
        L"https://huggingface.co/Nanbeige/Nanbeige4.3-3B-GGUF/resolve/main/Nanbeige4.3-3B-Q6_K.gguf",
        3722832480LL,
        "5d89fb9600b8ffa82a5291f13b5f1f7f6a3ff38d1c6158668621fbbff4bfca1c",
        "nanbeige-4.3-3b-q6",
        "nanbeige",
        L"q8_0",
        L"q5_1",
        false,
        false,
        L"0.6",
        L"0"
    },
    {
        "nanbeige-4.3-3b-q4",
        "Nanbeige4.3-3B (Q4_K_M)",
        "3B Looped \xC2\xB7 Ultra-light \xC2\xB7 8 GB RAM / longer context",
        "2.79 GB",
        "2.60 GiB",
        L"Nanbeige4.3-3B-Q4_K_M.gguf",
        L"https://huggingface.co/Nanbeige/Nanbeige4.3-3B-GGUF/resolve/main/Nanbeige4.3-3B-Q4_K_M.gguf",
        2793675360LL,
        "13e6af49c47760a4f05cb438ca6d0828ff351f937e9f3fd78ae87a54b23c67d8",
        "nanbeige-4.3-3b-q4",
        "nanbeige",
        L"q5_1",
        L"q5_1",
        false,
        false,
        L"0.6",
        L"0"
    }
};

constexpr size_t kModelCount = sizeof(kModels) / sizeof(kModels[0]);
constexpr wchar_t kAppTitle[] = L"Solusi";
constexpr wchar_t kAppVersion[] = L"0.2.0";

enum MenuId : UINT {
    ID_FILE_BROWSER    = 1001,
    ID_FILE_DATA       = 1002,
    ID_FILE_MODEL      = 1003,
    ID_FILE_RESTART    = 1004,
    ID_FILE_EXIT       = 1005,
    ID_SET_THINK       = 1101,
    ID_CTX_8K          = 1110,
    ID_CTX_16K         = 1111,
    ID_CTX_32K         = 1112,
    ID_CTX_64K         = 1113,
    ID_MODEL_LOYAL     = 1120,
    ID_MODEL_NB_Q6     = 1121,
    ID_MODEL_NB_Q4     = 1122,
    ID_MODEL_CUSTOM    = 1123,
    ID_HELP_LOG        = 1201,
    ID_HELP_HLOG       = 1202,
    ID_HELP_GH         = 1203,
    ID_HELP_ABOUT      = 1204
};

struct RuntimeProfile {
    std::string id;
    std::string label;
    std::string alias;
    std::string family;
    std::wstring cacheTypeK;
    std::wstring cacheTypeV;
    bool useDeltaNetCheckpoints = false;
    bool noReasoningPreserve = false;
    std::wstring defaultTemp;
    std::wstring presencePenalty;
};

struct AppState {
    std::wstring exeDir;
    std::wstring dataDir;
    std::wstring legacyDataDir;
    std::wstring modelDir;
    std::wstring modelPath;
    std::string selectedModelId = "loyal-6gb";
    std::wstring serverExe;
    std::wstring harnessExe;
    std::wstring configPath;
    std::wstring logPath;
    std::wstring harnessLogPath;

    bool thinking = false;
    int ctxSize = 16384; // Safe with quantized KV cache on 16 GB RAM
    int threads = 4;
    int port = 8080;
    int harnessPort = 8787;

    HANDLE hJob = nullptr;
    HANDLE hServerProc = nullptr;
    HANDLE hHarnessProc = nullptr;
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

// Extracts the first JSON string element from a webview binding req array like ["https://..."].
std::string ParseFirstJsonStringArg(const std::string &req) {
    auto q1 = req.find('\"');
    if (q1 == std::string::npos) return {};
    std::string out;
    for (size_t i = q1 + 1; i < req.size(); ++i) {
        char c = req[i];
        if (c == '\\' && i + 1 < req.size()) {
            char n = req[++i];
            if (n == '\"' || n == '\\' || n == '/') out += n;
            else if (n == 'n') out += '\n';
            else if (n == 'r') out += '\r';
            else if (n == 't') out += '\t';
        } else if (c == '\"') {
            break;
        } else {
            out += c;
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

int DetectTotalRamGB() {
    MEMORYSTATUSEX ms{};
    ms.dwLength = sizeof(ms);
    if (!GlobalMemoryStatusEx(&ms)) return 16;
    return (int)((ms.ullTotalPhys + (512ULL * 1024 * 1024)) / (1024ULL * 1024 * 1024));
}

int RecommendedDefaultCtx(int ramGB) {
    if (ramGB <= 10) return 8192;
    if (ramGB >= 24) return 32768;
    return 16384;
}

int RecommendedCacheRamMiB(int ramGB) {
    if (ramGB <= 10) return 512;
    if (ramGB <= 20) return 1536;
    return 2048;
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

int PickFreePort(int preferred, int avoid = 0) {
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
    if (preferred > 0 && preferred != avoid) {
        int p = canBind(preferred);
        if (p == preferred) return p;
    }
    for (int i = 0; i < 8; ++i) {
        int p = canBind(0);
        if (p > 0 && p != avoid) return p;
    }
    return preferred > 0 ? preferred : 8080;
}

bool CheckHttpHealth(int port, const char *path) {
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
    std::string req = std::string("GET ") + path + " HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n";
    send(s, req.c_str(), (int)req.size(), 0);
    char buf[1024]{};
    int n = recv(s, buf, (int)sizeof(buf) - 1, 0);
    closesocket(s);
    if (n <= 0) return false;
    std::string resp(buf, n);
    return resp.find("200") != std::string::npos && resp.find("\"ok\"") != std::string::npos;
}

std::string ReadTailUtf8(const std::wstring &path, size_t maxBytes = 1600) {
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

const ModelSpec &GetModelSpec(const std::string &id) {
    for (size_t i = 0; i < kModelCount; ++i) {
        if (id == kModels[i].id) return kModels[i];
    }
    return kModels[0];
}

std::string ToLowerAscii(std::string s) {
    for (char &ch : s) {
        if (ch >= 'A' && ch <= 'Z') ch = (char)(ch - 'A' + 'a');
    }
    return s;
}

std::wstring DefaultPathForSpec(const ModelSpec &spec) {
    return g.modelDir + L"\\" + spec.filename;
}

std::wstring FindExistingSpecPath(const ModelSpec &spec) {
    std::vector<std::wstring> candidates = {
        g.exeDir + L"\\model\\" + spec.filename,
        g.exeDir + L"\\..\\" L"model\\" + spec.filename,
        DefaultPathForSpec(spec)
    };
    if (!g.legacyDataDir.empty()) {
        candidates.push_back(g.legacyDataDir + L"\\model\\" + spec.filename);
    }
    for (const auto &c : candidates) {
        wchar_t full[MAX_PATH * 4]{};
        if (GetFullPathNameW(c.c_str(), (DWORD)std::size(full), full, nullptr) > 0 && FileExists(full)) {
            if (GetFileSize64(full) == spec.bytes) {
                return std::wstring(full);
            }
        }
    }
    return {};
}

RuntimeProfile DetectRuntimeProfile(const std::wstring &modelPath) {
    std::string fname = WideToUtf8(modelPath);
    auto slash = fname.find_last_of("\\/");
    std::string base = (slash == std::string::npos) ? fname : fname.substr(slash + 1);
    std::string low = ToLowerAscii(base);

    for (size_t i = 0; i < kModelCount; ++i) {
        if (low == ToLowerAscii(WideToUtf8(kModels[i].filename))) {
            const auto &m = kModels[i];
            return {m.id, m.name, m.alias, m.family, m.cacheTypeK, m.cacheTypeV,
                    m.useDeltaNetCheckpoints, m.noReasoningPreserve, m.defaultTemp, m.presencePenalty};
        }
    }

    std::string stem = base;
    if (stem.size() > 5 && ToLowerAscii(stem.substr(stem.size() - 5)) == ".gguf") {
        stem.resize(stem.size() - 5);
    }
    if (low.find("nanbeige") != std::string::npos) {
        std::wstring ctk = L"q8_0";
        std::wstring ctv = L"q8_0";
        if (low.find("q4") != std::string::npos) {
            ctk = L"q5_1";
            ctv = L"q5_1";
        } else if (low.find("q6") != std::string::npos) {
            ctk = L"q8_0";
            ctv = L"q5_1";
        }
        return {"custom-nanbeige", stem.empty() ? "Nanbeige4.3-3B" : stem, "nanbeige", "nanbeige",
                ctk, ctv, false, false, L"0.6", L"0"};
    }
    if (low.find("loyal") != std::string::npos) {
        const auto &m = kModels[0];
        return {m.id, stem.empty() ? m.name : stem, m.alias, m.family, m.cacheTypeK, m.cacheTypeV,
                m.useDeltaNetCheckpoints, m.noReasoningPreserve, m.defaultTemp, m.presencePenalty};
    }
    return {"custom", stem.empty() ? "Custom GGUF" : stem, "local", "generic",
            L"q8_0", L"q8_0", false, false, L"0.7", L"0"};
}

std::string LoadExpectedSha256ForSpec(const ModelSpec &spec) {
    std::string targetLow = ToLowerAscii(WideToUtf8(spec.filename));
    std::vector<std::wstring> candidates = {
        g.exeDir + L"\\runtime\\SHA256SUMS",
        g.exeDir + L"\\..\\" L"runtime\\SHA256SUMS"
    };
    for (const auto &c : candidates) {
        if (!FileExists(c)) continue;
        std::string txt = ReadTailUtf8(c, 4096);
        std::istringstream iss(txt);
        std::string line;
        while (std::getline(iss, line)) {
            std::istringstream lss(line);
            std::string sha, fname;
            if (lss >> sha >> fname) {
                if (sha.size() == 64 && ToLowerAscii(fname) == targetLow) {
                    return ToLowerAscii(sha);
                }
            }
        }
    }
    return spec.defaultSha256;
}

void LoadConfig() {
    wchar_t idBuf[128]{};
    GetPrivateProfileStringW(L"solusi", L"model_id", L"", idBuf, (DWORD)std::size(idBuf), g.configPath.c_str());
    if (idBuf[0] != L'\0') {
        g.selectedModelId = WideToUtf8(idBuf);
    }

    wchar_t buf[MAX_PATH * 4]{};
    GetPrivateProfileStringW(L"solusi", L"model_path", L"", buf, (DWORD)std::size(buf), g.configPath.c_str());
    if (buf[0] != L'\0' && FileExists(buf)) {
        g.modelPath = buf;
        if (idBuf[0] == L'\0') {
            g.selectedModelId = DetectRuntimeProfile(g.modelPath).id;
        }
    }
    g.thinking = GetPrivateProfileIntW(L"solusi", L"thinking", 0, g.configPath.c_str()) != 0;
    int defCtx = RecommendedDefaultCtx(DetectTotalRamGB());
    int ctx = (int)GetPrivateProfileIntW(L"solusi", L"ctx_size", defCtx, g.configPath.c_str());
    if (ctx == 4096 || ctx == 8192 || ctx == 16384 || ctx == 32768 || ctx == 65536) {
        g.ctxSize = ctx;
    } else {
        g.ctxSize = defCtx;
    }
}

void SaveConfig() {
    EnsureDir(g.dataDir);
    WritePrivateProfileStringW(L"solusi", L"model_id", Utf8ToWide(g.selectedModelId).c_str(), g.configPath.c_str());
    WritePrivateProfileStringW(L"solusi", L"model_path", g.modelPath.c_str(), g.configPath.c_str());
    WritePrivateProfileStringW(L"solusi", L"thinking", g.thinking ? L"1" : L"0", g.configPath.c_str());
    WritePrivateProfileStringW(L"solusi", L"ctx_size", std::to_wstring(g.ctxSize).c_str(), g.configPath.c_str());
}

void ResolveInitialModel() {
    if (!g.modelPath.empty() && FileExists(g.modelPath)) return;
    // First check the selected preset on disk.
    const auto &sel = GetModelSpec(g.selectedModelId);
    std::wstring found = FindExistingSpecPath(sel);
    if (!found.empty()) {
        g.modelPath = found;
        return;
    }
    // Otherwise reuse any already-downloaded built-in model so returning users never re-download unnecessarily.
    for (size_t i = 0; i < kModelCount; ++i) {
        found = FindExistingSpecPath(kModels[i]);
        if (!found.empty()) {
            g.selectedModelId = kModels[i].id;
            g.modelPath = found;
            return;
        }
    }
}

std::string BuildModelsJson() {
    RuntimeProfile active = g.modelPath.empty() ? RuntimeProfile{} : DetectRuntimeProfile(g.modelPath);
    std::ostringstream oss;
    oss << "{\"active_id\":\"" << JsonEscape(active.id.empty() ? g.selectedModelId : active.id)
        << "\",\"active_label\":\"" << JsonEscape(active.label.empty() ? GetModelSpec(g.selectedModelId).name : active.label)
        << "\",\"active_family\":\"" << JsonEscape(active.family.empty() ? GetModelSpec(g.selectedModelId).family : active.family)
        << "\",\"active_path\":\"" << JsonEscape(WideToUtf8(g.modelPath))
        << "\",\"selected_id\":\"" << JsonEscape(g.selectedModelId)
        << "\",\"ctx_size\":" << g.ctxSize
        << ",\"models\":[";
    for (size_t i = 0; i < kModelCount; ++i) {
        if (i > 0) oss << ",";
        const auto &m = kModels[i];
        std::wstring existing = FindExistingSpecPath(m);
        bool downloaded = !existing.empty();
        int64_t partial = downloaded ? m.bytes : GetFileSize64(DefaultPathForSpec(m));
        double pct = (!downloaded && partial > 0 && partial < m.bytes)
                         ? (100.0 * (double)partial / (double)m.bytes)
                         : 0.0;
        bool isActive = (!g.modelPath.empty() && active.id == m.id);
        oss << "{\"id\":\"" << JsonEscape(m.id)
            << "\",\"name\":\"" << JsonEscape(m.name)
            << "\",\"subtitle\":\"" << JsonEscape(m.subtitle)
            << "\",\"size_label\":\"" << JsonEscape(m.sizeLabel)
            << "\",\"filename\":\"" << JsonEscape(WideToUtf8(m.filename))
            << "\",\"family\":\"" << JsonEscape(m.family)
            << "\",\"size_bytes\":" << m.bytes
            << ",\"downloaded\":" << (downloaded ? "true" : "false")
            << ",\"partial_pct\":" << std::fixed << std::setprecision(1) << pct
            << ",\"active\":" << (isActive ? "true" : "false")
            << ",\"path\":\"" << JsonEscape(WideToUtf8(existing)) << "\"}";
    }
    oss << "]}";
    return oss.str();
}

void StopProcessHandle(HANDLE &h) {
    if (!h) return;
    TerminateProcess(h, 0);
    WaitForSingleObject(h, 3000);
    CloseHandle(h);
    h = nullptr;
}

void StopAllEngines() {
    std::lock_guard<std::mutex> lk(g.procMu);
    StopProcessHandle(g.hHarnessProc);
    StopProcessHandle(g.hServerProc);
}

void StopCurl() {
    std::lock_guard<std::mutex> lk(g.procMu);
    StopProcessHandle(g.hCurlProc);
}

void UpdateMenuChecks() {
    if (!g.hMenu) return;
    CheckMenuItem(g.hMenu, ID_SET_THINK, MF_BYCOMMAND | (g.thinking ? MF_CHECKED : MF_UNCHECKED));
    UINT ctxId = ID_CTX_16K;
    if (g.ctxSize >= 65536) ctxId = ID_CTX_64K;
    else if (g.ctxSize >= 32768) ctxId = ID_CTX_32K;
    else if (g.ctxSize <= 8192) ctxId = ID_CTX_8K;
    CheckMenuRadioItem(g.hMenu, ID_CTX_8K, ID_CTX_64K, ctxId, MF_BYCOMMAND);

    std::string activeId = g.modelPath.empty() ? g.selectedModelId : DetectRuntimeProfile(g.modelPath).id;
    UINT modelId = ID_MODEL_CUSTOM;
    if (activeId == "loyal-6gb") modelId = ID_MODEL_LOYAL;
    else if (activeId == "nanbeige-4.3-3b-q6") modelId = ID_MODEL_NB_Q6;
    else if (activeId == "nanbeige-4.3-3b-q4") modelId = ID_MODEL_NB_Q4;
    CheckMenuRadioItem(g.hMenu, ID_MODEL_LOYAL, ID_MODEL_CUSTOM, modelId, MF_BYCOMMAND);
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

HANDLE SpawnLoggedHidden(const std::wstring &exePath, const std::wstring &cmdLine, const std::wstring &workDir, const std::wstring &logFile, DWORD &outErr) {
    SECURITY_ATTRIBUTES sa{};
    sa.nLength = sizeof(sa);
    sa.bInheritHandle = TRUE;
    HANDLE hLog = CreateFileW(logFile.c_str(), GENERIC_WRITE, FILE_SHARE_READ | FILE_SHARE_WRITE, &sa,
                              CREATE_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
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
    std::wstring mutableCmd = cmdLine;
    PROCESS_INFORMATION pi{};
    BOOL ok = CreateProcessW(exePath.empty() ? nullptr : exePath.c_str(), mutableCmd.data(),
                             nullptr, nullptr, hLog != INVALID_HANDLE_VALUE, CREATE_NO_WINDOW,
                             nullptr, workDir.c_str(), &si, &pi);
    outErr = ok ? 0 : GetLastError();
    if (hLog != INVALID_HANDLE_VALUE) CloseHandle(hLog);
    if (!ok) return nullptr;
    if (g.hJob) AssignProcessToJobObject(g.hJob, pi.hProcess);
    CloseHandle(pi.hThread);
    return pi.hProcess;
}

const char kLauncherHtml[] = R"HTML(<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>Solusi</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center;
    background: radial-gradient(circle at 50% 0%, #1c1f2b 0%, #111216 68%);
    color: #f2f4f8; font-family: "Segoe UI Variable Text", "Segoe UI", "Inter", system-ui, sans-serif;
    padding: 24px; -webkit-font-smoothing: antialiased;
  }
  .card {
    width: 100%; max-width: 520px; background: #1b1d25;
    border: 1px solid rgba(255, 255, 255, 0.1); border-radius: 20px;
    padding: 32px; box-shadow: 0 28px 72px rgba(0, 0, 0, 0.55), 0 4px 16px rgba(0, 0, 0, 0.3);
  }
  .brand { display: flex; align-items: center; gap: 14px; margin-bottom: 20px; }
  .logo {
    width: 44px; height: 44px; border-radius: 13px; flex: none;
    display: flex; align-items: center; justify-content: center;
    background: #5b5ef0; color: #fff;
    box-shadow: 0 8px 22px rgba(91, 94, 240, 0.34);
  }
  h1 { margin: 0; font-size: 22px; font-weight: 650; letter-spacing: -0.02em; color: #f2f4f8; }
  .tag { font-size: 13px; color: #939db0; margin-top: 2px; }
  .title { font-size: 16px; font-weight: 600; margin: 16px 0 8px; color: #f2f4f8; }
  .detail {
    font-size: 14px; line-height: 1.6; color: #c8cfdc; margin: 0 0 18px;
    white-space: pre-wrap; word-break: break-word;
  }
  .logbox {
    display: none; background: #0e1015; border: 1px solid rgba(255, 255, 255, 0.12); border-radius: 12px;
    padding: 12px 14px; font-family: "Cascadia Code", Consolas, monospace; font-size: 12px; color: #fda4af;
    max-height: 190px; overflow: auto; white-space: pre-wrap; margin-bottom: 16px; line-height: 1.55;
  }
  .bar-wrap {
    display: none; height: 8px; background: #232630; border-radius: 999px;
    overflow: hidden; margin-bottom: 10px; border: 1px solid rgba(255, 255, 255, 0.08);
  }
  .bar {
    height: 100%; width: 0%; border-radius: 999px;
    background: #5b5ef0;
    transition: width 0.25s ease;
  }
  .bar.indet { width: 38%; animation: slide 1.2s ease-in-out infinite; }
  @keyframes slide { 0% { transform: translateX(-110%); } 100% { transform: translateX(280%); } }
  .sub { font-size: 12.5px; color: #939db0; min-height: 18px; margin-bottom: 18px; font-variant-numeric: tabular-nums; }
  .actions { display: flex; flex-wrap: wrap; gap: 10px; }
  button {
    height: 38px; border: 0; border-radius: 10px; padding: 0 16px; font-size: 13.5px; font-weight: 600;
    cursor: pointer; transition: background 0.15s, border-color 0.15s, transform 0.05s;
  }
  button:active { transform: translateY(1px); }
  button:focus-visible { outline: 2px solid #6d70f5; outline-offset: 2px; }
  button.primary { background: #5b5ef0; color: #fff; }
  button.primary:hover { background: #6d70f5; }
  button.secondary { background: #232630; color: #f2f4f8; border: 1px solid rgba(255, 255, 255, 0.12); }
  button.secondary:hover { background: #2a2e3b; }
  button.danger { background: rgba(244, 63, 94, 0.16); color: #fda4af; border: 1px solid rgba(251, 113, 133, 0.34); }
  button.danger:hover { background: rgba(244, 63, 94, 0.24); }
  .hint { margin-top: 20px; font-size: 12.5px; color: #939db0; line-height: 1.55; }
  .models { display: none; flex-direction: column; gap: 8px; margin-bottom: 16px; }
  .mcard {
    display: flex; align-items: center; justify-content: space-between; gap: 12px;
    padding: 11px 13px; border-radius: 12px; cursor: pointer; text-align: left;
    background: #14161d; border: 1px solid rgba(255, 255, 255, 0.1); color: #f2f4f8;
    transition: border-color 0.15s, background 0.15s;
  }
  .mcard:hover { background: #1f222c; border-color: rgba(255, 255, 255, 0.22); }
  .mcard.sel { border-color: #6d70f5; background: rgba(91, 94, 240, 0.14); }
  .mname { font-size: 13.5px; font-weight: 600; color: #f2f4f8; }
  .msub { font-size: 11.5px; color: #939db0; margin-top: 2px; }
  .mbadge {
    font-size: 11px; font-weight: 600; padding: 3px 8px; border-radius: 999px; white-space: nowrap;
    background: #232630; color: #c8cfdc; border: 1px solid rgba(255, 255, 255, 0.1);
  }
  .mbadge.ready { background: rgba(16, 185, 129, 0.15); color: #6ee7b7; border-color: rgba(16, 185, 129, 0.35); }
</style>
</head>
<body>
<div class="card">
  <div class="brand">
    <div class="logo"><svg width="24" height="24" viewBox="0 0 24 24" fill="none"><path d="M12 3L19.5 7.5V16.5L12 21L4.5 16.5V7.5L12 3Z" stroke="currentColor" stroke-width="1.9" stroke-linejoin="round"/><path d="M12 7.2L15.8 12L12 16.8L8.2 12L12 7.2Z" fill="currentColor" fill-opacity="0.92"/></svg></div>
    <div>
      <h1>Solusi</h1>
      <div class="tag">Private desktop AI workspace &middot; Documents, research &amp; MCP</div>
    </div>
  </div>
  <div id="title" class="title">Preparing workspace&hellip;</div>
  <div id="detail" class="detail">Checking local AI model files.</div>
  <div id="models" class="models"></div>
  <div id="logbox" class="logbox"></div>
  <div id="barWrap" class="bar-wrap"><div id="bar" class="bar indet"></div></div>
  <div id="sub" class="sub"></div>
  <div id="actions" class="actions"></div>
  <div class="hint">Tip: After this one-time download, Solusi runs your documents and spreadsheets privately on this PC. Switch models anytime in Settings or toggle <b>Offline Lock</b>.</div>
</div>
<script>
window.__modelsInfo = null;
window.__setModels = function(info) {
  window.__modelsInfo = info;
  var box = document.getElementById('models');
  if (!box || !info || !info.models) return;
  box.innerHTML = '';
  info.models.forEach(function(m) {
    var sel = (m.id === info.selected_id);
    var el = document.createElement('div');
    el.className = 'mcard' + (sel ? ' sel' : '');
    el.onclick = function() { if (window.appPickSetupModel) appPickSetupModel(m.id); };
    var left = document.createElement('div');
    left.innerHTML = '<div class="mname"></div><div class="msub"></div>';
    left.querySelector('.mname').textContent = m.name;
    left.querySelector('.msub').textContent = m.subtitle;
    var badge = document.createElement('span');
    badge.className = 'mbadge' + (m.downloaded ? ' ready' : '');
    badge.textContent = m.downloaded ? 'Installed' : (m.partial_pct > 0 ? ('Resume ' + m.partial_pct + '%') : m.size_label);
    el.appendChild(left);
    el.appendChild(badge);
    box.appendChild(el);
  });
};
window.__setState = function(mode, title, detail, pct, sub) {
  document.getElementById('title').textContent = title;
  var det = document.getElementById('detail');
  var log = document.getElementById('logbox');
  var mbox = document.getElementById('models');
  if (mbox) mbox.style.display = (mode === 'setup' && window.__modelsInfo) ? 'flex' : 'none';
  if (mode === 'error') {
    det.textContent = 'Solusi could not start. Details:';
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
    var sel = null;
    if (window.__modelsInfo && window.__modelsInfo.models) {
      sel = window.__modelsInfo.models.find(function(x){ return x.id === window.__modelsInfo.selected_id; });
    }
    var primaryLabel = sel
      ? (sel.downloaded ? ('Launch ' + sel.name) : (pct > 0 ? ('Resume ' + sel.name) : ('Download ' + sel.name + ' (' + sel.size_label + ')')))
      : (pct > 0 ? 'Resume Download' : 'Download Model');
    addBtn(primaryLabel, 'primary', function(){ appStartDownload(); });
    addBtn('Select Existing .gguf\u2026', 'secondary', function(){ appBrowseModel(); });
  } else if (mode === 'downloading') {
    addBtn('Cancel', 'danger', function(){ appCancelDownload(); });
  } else if (mode === 'error') {
    addBtn('Retry', 'primary', function(){ appRetry(); });
    addBtn('Select Model\u2026', 'secondary', function(){ appBrowseModel(); });
    addBtn('Open Engine Log', 'secondary', function(){ appOpenLog(); });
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
    const auto &spec = GetModelSpec(g.selectedModelId);
    std::wstring existing = FindExistingSpecPath(spec);
    std::wstring targetPath = existing.empty() ? DefaultPathForSpec(spec) : existing;
    int64_t partial = existing.empty() ? GetFileSize64(targetPath) : spec.bytes;
    double pct = (existing.empty() && partial > 0 && partial < spec.bytes)
                     ? (100.0 * (double)partial / (double)spec.bytes)
                     : 0.0;

    DispatchJs("if(window.__setModels)window.__setModels(" + BuildModelsJson() + ");");

    std::ostringstream detail;
    if (!existing.empty()) {
        detail << spec.name << " is already installed on this PC. Click Launch to start, or pick another local model below.";
    } else {
        detail << "Choose a local Apache 2.0 model to power Solusi privately on your PC (one-time download):\n"
               << "Save location: " << WideToUtf8(targetPath);
    }
    std::ostringstream sub;
    if (!existing.empty()) {
        sub << "Ready on disk: " << WideToUtf8(existing);
    } else if (pct > 0.0) {
        sub << "Partial download found: " << std::fixed << std::setprecision(2)
            << ((double)partial / (1024.0 * 1024.0 * 1024.0)) << " / " << spec.gibLabel
            << " (" << std::setprecision(1) << pct << "%)";
    } else {
        sub << "Resumable download with automatic SHA-256 integrity verification.";
    }
    SetUiState("setup", "Choose your local AI model", detail.str(), pct, sub.str());
}

void LaunchEnginesAsync(bool reloadHtml) {
    int gen = ++g.generation;
    StopAllEngines();
    StopCurl();

    if (reloadHtml) {
        ShowLauncherHtml();
        return;
    }

    if (!FileExists(g.serverExe)) {
        SetUiState("error", "Missing llama-server.exe",
                   "Expected inference engine at:\n" + WideToUtf8(g.serverExe) + "\n\nPlease reinstall Solusi.");
        return;
    }
    if (!FileExists(g.harnessExe)) {
        SetUiState("error", "Missing solusi-harness.exe",
                   "Expected Solusi harness binary at:\n" + WideToUtf8(g.harnessExe) + "\n\nPlease reinstall Solusi.");
        return;
    }

    if (g.modelPath.empty() || !FileExists(g.modelPath)) {
        ShowSetupScreen();
        return;
    }

    RuntimeProfile prof = DetectRuntimeProfile(g.modelPath);
    std::ostringstream detail;
    detail << "Loading " << prof.label << " into memory and starting Solusi harness (usually 5\xE2\x80\x93" "15 seconds on SSD).\n"
           << "Context: " << g.ctxSize << " tokens ("
           << WideToUtf8(prof.cacheTypeK) << "/" << WideToUtf8(prof.cacheTypeV) << " KV)  |  Threads: " << g.threads
           << "  |  Default Thinking: " << (g.thinking ? "ON" : "OFF");
    SetUiState("loading", "Starting Solusi\u2026", detail.str(), -1.0, WideToUtf8(g.modelPath));

    std::thread([gen, prof]() {
        EnsureDir(g.dataDir);
        std::wstring kvCacheDir = g.dataDir + L"\\kv_cache";
        EnsureDir(kvCacheDir);
        g.port = PickFreePort(8080);
        g.harnessPort = PickFreePort(8787, g.port);

        // 1. Start patched llama-server.exe with model-specific KV cache, checkpoints, and sampling flags.
        int ramGB = DetectTotalRamGB();
        int cacheRamMiB = RecommendedCacheRamMiB(ramGB);
        // Physical cores avoid AVX2 thermal throttling & L1/L2 thrashing on 15W ultrabooks.
        int batchThreads = g.threads;

        std::wostringstream llamaCmd;
        llamaCmd << L"\"" << g.serverExe << L"\""
                 << L" --model \"" << g.modelPath << L"\""
                 << L" --alias " << Utf8ToWide(prof.alias)
                 << L" --ctx-size " << g.ctxSize
                 << L" --parallel 1"
                 << L" --batch-size 512 --ubatch-size 128"
                 << L" --cache-type-k " << prof.cacheTypeK
                 << L" --cache-type-v " << prof.cacheTypeV;
        if (prof.useDeltaNetCheckpoints) {
            llamaCmd << L" --ctx-checkpoints 16 --checkpoint-min-step 256";
        }
        llamaCmd << L" --cache-ram " << cacheRamMiB
                 << L" --slot-save-path \"" << kvCacheDir << L"\""
                 << L" --threads " << g.threads
                 << L" --threads-batch " << batchThreads
                 << L" --gpu-layers 0"
                 << L" --flash-attn on"
                 << L" --jinja"
                 << L" --reasoning " << (g.thinking ? L"on" : L"off")
                 << L" --reasoning-format deepseek";
        if (prof.noReasoningPreserve) {
            llamaCmd << L" --no-reasoning-preserve";
        }
        llamaCmd << L" --temp " << prof.defaultTemp
                 << L" --top-p 0.95 --top-k 20 --min-p 0"
                 << L" --presence-penalty " << prof.presencePenalty
                 << L" --host 127.0.0.1"
                 << L" --port " << g.port;

        DWORD err = 0;
        HANDLE hLlama = SpawnLoggedHidden(g.serverExe, llamaCmd.str(), g.exeDir, g.logPath, err);
        if (!hLlama) {
            SetUiState("error", "Failed to start local AI engine",
                       "CreateProcessW(llama-server.exe) failed with error " + std::to_string(err));
            return;
        }
        {
            std::lock_guard<std::mutex> lk(g.procMu);
            g.hServerProc = hLlama;
        }

        // 2. Start solusi-harness.exe
        std::wostringstream harnessCmd;
        harnessCmd << L"\"" << g.harnessExe << L"\""
                   << L" --host 127.0.0.1"
                   << L" --port " << g.harnessPort
                   << L" --llama-url http://127.0.0.1:" << g.port
                   << L" --data-dir \"" << g.dataDir << L"\""
                   << L" --model-id \"" << Utf8ToWide(prof.id) << L"\""
                   << L" --model-name \"" << Utf8ToWide(prof.alias) << L"\""
                   << L" --model-label \"" << Utf8ToWide(prof.label) << L"\""
                   << L" --model-family \"" << Utf8ToWide(prof.family) << L"\"";

        HANDLE hHarness = SpawnLoggedHidden(g.harnessExe, harnessCmd.str(), g.exeDir, g.harnessLogPath, err);
        if (!hHarness) {
            SetUiState("error", "Failed to start Solusi harness",
                       "CreateProcessW(solusi-harness.exe) failed with error " + std::to_string(err));
            return;
        }
        {
            std::lock_guard<std::mutex> lk(g.procMu);
            g.hHarnessProc = hHarness;
        }

        auto t0 = std::chrono::steady_clock::now();
        bool llamaReady = false;
        bool harnessReady = false;
        while (!g.shuttingDown && g.generation.load() == gen) {
            {
                std::lock_guard<std::mutex> lk(g.procMu);
                if (!g.hServerProc || !g.hHarnessProc) return;
                DWORD lc = STILL_ACTIVE, hc = STILL_ACTIVE;
                GetExitCodeProcess(g.hServerProc, &lc);
                GetExitCodeProcess(g.hHarnessProc, &hc);
                if (lc != STILL_ACTIVE) {
                    SetUiState("error", "Local AI engine exited unexpectedly",
                               "llama-server.exe exit code: " + std::to_string(lc) + "\n\n" + ReadTailUtf8(g.logPath));
                    return;
                }
                if (hc != STILL_ACTIVE) {
                    SetUiState("error", "Solusi harness exited unexpectedly",
                               "solusi-harness.exe exit code: " + std::to_string(hc) + "\n\n" + ReadTailUtf8(g.harnessLogPath));
                    return;
                }
            }

            if (!harnessReady) harnessReady = CheckHttpHealth(g.harnessPort, "/api/health");
            if (!llamaReady) llamaReady = CheckHttpHealth(g.port, "/health");

            if (harnessReady && llamaReady) {
                std::string url = "http://127.0.0.1:" + std::to_string(g.harnessPort) + "/";
                g.wv->dispatch([gen, url]() {
                    if (!g.shuttingDown && g.generation.load() == gen && g.wv) {
                        g.wv->navigate(url);
                    }
                });
                return;
            }

            auto elapsed = std::chrono::duration_cast<std::chrono::seconds>(
                               std::chrono::steady_clock::now() - t0).count();
            if (elapsed > 240) {
                std::string diag = "Harness ready: " + std::string(harnessReady ? "yes" : "no") +
                                   " | Engine ready: " + std::string(llamaReady ? "yes" : "no") +
                                   "\n\n--- llama-server.log ---\n" + ReadTailUtf8(g.logPath, 800) +
                                   "\n\n--- harness.log ---\n" + ReadTailUtf8(g.harnessLogPath, 800);
                SetUiState("error", "Startup timed out", diag);
                return;
            }
            std::this_thread::sleep_for(std::chrono::milliseconds(300));
        }
    }).detach();
}

bool VerifySha256File(const std::wstring &path, const std::string &expected, const std::string &modelLabel, int gen, std::string &outHex) {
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
                       "Checking file integrity against the official " + modelLabel + " checksum.", pct, sub.str());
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
    const auto &spec = GetModelSpec(g.selectedModelId);
    std::wstring already = FindExistingSpecPath(spec);
    if (!already.empty()) {
        g.modelPath = already;
        SaveConfig();
        UpdateMenuChecks();
        LaunchEnginesAsync(false);
        return;
    }

    int gen = ++g.generation;
    g.cancelDownload = false;
    StopAllEngines();
    StopCurl();

    std::string modelName = spec.name;
    std::string fileNameUtf8 = WideToUtf8(spec.filename);
    std::string gibLabel = spec.gibLabel;
    std::wstring modelUrl = spec.url;
    std::wstring targetPath = DefaultPathForSpec(spec);
    int64_t expectedBytes = spec.bytes;
    std::string expectedSha = LoadExpectedSha256ForSpec(spec);

    std::thread([gen, modelName, fileNameUtf8, gibLabel, modelUrl, targetPath, expectedBytes, expectedSha]() {
        EnsureDir(g.modelDir);
        int64_t existing = GetFileSize64(targetPath);
        if (existing > expectedBytes) {
            DeleteFileW(targetPath.c_str());
            existing = 0;
        }

        if (existing != expectedBytes) {
            SetUiState("downloading", "Downloading " + modelName + "\u2026",
                       "Fetching " + fileNameUtf8 + " from Hugging Face (resumable if interrupted).",
                       existing > 0 ? 100.0 * (double)existing / (double)expectedBytes : 0.0,
                       "Connecting\u2026");

            std::wostringstream cmd;
            cmd << L"curl.exe -fsSL -C - --retry 5 --retry-delay 3 \"" << modelUrl
                << L"\" -o \"" << targetPath << L"\"";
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
                int64_t cur = GetFileSize64(targetPath);
                if (cur < 0) cur = 0;
                auto now = std::chrono::steady_clock::now();
                double dt = std::chrono::duration<double>(now - prevTime).count();
                if (dt >= 0.8) {
                    double inst = (double)(cur - prevBytes) / dt;
                    smoothBps = (smoothBps <= 0.0) ? inst : (0.7 * smoothBps + 0.3 * inst);
                    prevBytes = cur;
                    prevTime = now;
                }
                double pct = 100.0 * (double)cur / (double)expectedBytes;
                std::ostringstream sub;
                sub << std::fixed << std::setprecision(2)
                    << ((double)cur / (1024.0 * 1024.0 * 1024.0)) << " / " << gibLabel << " ("
                    << std::setprecision(1) << pct << "%)";
                if (smoothBps > 1024.0) {
                    sub << "  \xC2\xB7  " << std::setprecision(2) << (smoothBps / (1024.0 * 1024.0)) << " MB/s";
                    int64_t eta = (int64_t)((double)(expectedBytes - cur) / smoothBps);
                    if (eta > 0 && eta < 86400) {
                        int m = (int)(eta / 60);
                        int s = (int)(eta % 60);
                        sub << "  \xC2\xB7  ETA " << m << "m " << s << "s";
                    }
                }
                SetUiState("downloading", "Downloading " + modelName + "\u2026",
                           "Fetching " + fileNameUtf8 + " from Hugging Face (resumable if interrupted).", pct, sub.str());

                if (code != STILL_ACTIVE) {
                    StopCurl();
                    if (code != 0) {
                        SetUiState("error", "Download interrupted",
                                   "curl.exe exited with code " + std::to_string(code) +
                                   ". Click Retry to resume from where it stopped.");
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
        if (!VerifySha256File(targetPath, expectedSha, modelName, gen, actualHex)) {
            if (!g.shuttingDown && g.generation.load() == gen) {
                if (g.cancelDownload) {
                    ShowSetupScreen();
                } else {
                    SetUiState("error", "SHA-256 verification failed",
                               "Expected: " + expectedSha + "\nActual  : " + actualHex +
                               "\n\nDelete or re-download:\n" + WideToUtf8(targetPath));
                }
            }
            return;
        }

        g.modelPath = targetPath;
        SaveConfig();
        UpdateMenuChecks();
        LaunchEnginesAsync(false);
    }).detach();
}

void SelectLocalModelById(const std::string &modelId) {
    const auto &spec = GetModelSpec(modelId);
    g.selectedModelId = spec.id;
    std::wstring existing = FindExistingSpecPath(spec);
    if (!existing.empty()) {
        g.modelPath = existing;
        SaveConfig();
        UpdateMenuChecks();
        LaunchEnginesAsync(true);
    } else {
        g.modelPath.clear();
        SaveConfig();
        UpdateMenuChecks();
        LaunchEnginesAsync(true); // Reloads launcher HTML -> appReady -> ShowSetupScreen for spec
    }
}

void BrowseForModel() {
    wchar_t fileBuf[MAX_PATH * 4]{};
    OPENFILENAMEW ofn{};
    ofn.lStructSize = sizeof(ofn);
    ofn.hwndOwner = g.hwnd;
    ofn.lpstrFilter = L"GGUF Model (*.gguf)\0*.gguf\0All Files (*.*)\0*.*\0";
    ofn.lpstrFile = fileBuf;
    ofn.nMaxFile = (DWORD)std::size(fileBuf);
    ofn.lpstrTitle = L"Select GGUF Model (Loyal 6GB, Nanbeige4.3-3B, or custom)";
    ofn.Flags = OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR;
    if (GetOpenFileNameW(&ofn)) {
        g.modelPath = fileBuf;
        g.selectedModelId = DetectRuntimeProfile(g.modelPath).id;
        SaveConfig();
        UpdateMenuChecks();
        LaunchEnginesAsync(true);
    }
}

std::wstring BrowseForFolderNative() {
    std::wstring result;
    BROWSEINFOW bi{};
    bi.hwndOwner = g.hwnd;
    bi.lpszTitle = L"Select a folder to link with your Solusi workspace";
    bi.ulFlags = BIF_RETURNONLYFSDIRS | BIF_NEWDIALOGSTYLE;
    PIDLIST_ABSOLUTE pidl = SHBrowseForFolderW(&bi);
    if (pidl) {
        wchar_t path[MAX_PATH * 4]{};
        if (SHGetPathFromIDListW(pidl, path)) {
            result = path;
        }
        CoTaskMemFree(pidl);
    }
    return result;
}

LRESULT CALLBACK SubclassWndProc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
    if (msg == WM_COMMAND) {
        switch (LOWORD(wp)) {
            case ID_FILE_BROWSER: {
                std::wstring url = L"http://127.0.0.1:" + std::to_wstring(g.harnessPort) + L"/";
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
                LaunchEnginesAsync(true);
                return 0;
            case ID_FILE_EXIT:
                DestroyWindow(hwnd);
                return 0;
            case ID_SET_THINK:
                g.thinking = !g.thinking;
                SaveConfig();
                UpdateMenuChecks();
                if (!g.modelPath.empty() && FileExists(g.modelPath)) LaunchEnginesAsync(true);
                return 0;
            case ID_CTX_8K:
            case ID_CTX_16K:
            case ID_CTX_32K:
            case ID_CTX_64K:
                if (LOWORD(wp) == ID_CTX_64K) g.ctxSize = 65536;
                else if (LOWORD(wp) == ID_CTX_32K) g.ctxSize = 32768;
                else if (LOWORD(wp) == ID_CTX_16K) g.ctxSize = 16384;
                else g.ctxSize = 8192;
                SaveConfig();
                UpdateMenuChecks();
                if (!g.modelPath.empty() && FileExists(g.modelPath)) LaunchEnginesAsync(true);
                return 0;
            case ID_MODEL_LOYAL:
                SelectLocalModelById("loyal-6gb");
                return 0;
            case ID_MODEL_NB_Q6:
                SelectLocalModelById("nanbeige-4.3-3b-q6");
                return 0;
            case ID_MODEL_NB_Q4:
                SelectLocalModelById("nanbeige-4.3-3b-q4");
                return 0;
            case ID_MODEL_CUSTOM:
                BrowseForModel();
                return 0;
            case ID_HELP_LOG:
                ShellExecuteW(hwnd, L"open", g.logPath.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_HELP_HLOG:
                ShellExecuteW(hwnd, L"open", g.harnessLogPath.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_HELP_GH:
                ShellExecuteW(hwnd, L"open", L"https://github.com/soliluqoy/wloyal", nullptr, nullptr, SW_SHOWNORMAL);
                return 0;
            case ID_HELP_ABOUT: {
                RuntimeProfile prof = g.modelPath.empty() ? RuntimeProfile{} : DetectRuntimeProfile(g.modelPath);
                std::wstring activeLabel = Utf8ToWide(prof.label.empty() ? GetModelSpec(g.selectedModelId).name : prof.label);
                std::wstring about = std::wstring(kAppTitle) + L" v" + kAppVersion +
                    L"\n\nPrivate standalone desktop AI workspace for documents, research, data analysis, and MCP.\n"
                    L"Active Local Model: " + activeLabel + L" (Apache 2.0)\n"
                    L"Engine: patched llama.cpp + Solusi Harness\n\n"
                    L"Workspace UI: http://127.0.0.1:" + std::to_wstring(g.harnessPort) +
                    L"\nOpenAI API:   http://127.0.0.1:" + std::to_wstring(g.port) + L"/v1";
                MessageBoxW(hwnd, about.c_str(), L"About Solusi", MB_OK | MB_ICONINFORMATION);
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
    AppendMenuW(hFile, MF_STRING, ID_FILE_RESTART, L"&Restart Engine");
    AppendMenuW(hFile, MF_STRING, ID_FILE_EXIT, L"E&xit");
    AppendMenuW(hBar, MF_POPUP, (UINT_PTR)hFile, L"&File");

    HMENU hSet = CreatePopupMenu();
    HMENU hModels = CreatePopupMenu();
    AppendMenuW(hModels, MF_STRING, ID_MODEL_LOYAL, L"Loyal 6GB (27B Ternary \x2022 6.16 GB)");
    AppendMenuW(hModels, MF_STRING, ID_MODEL_NB_Q6, L"Nanbeige4.3-3B Q6_K (Compact \x2022 3.72 GB)");
    AppendMenuW(hModels, MF_STRING, ID_MODEL_NB_Q4, L"Nanbeige4.3-3B Q4_K_M (Lightweight \x2022 2.79 GB)");
    AppendMenuW(hModels, MF_SEPARATOR, 0, nullptr);
    AppendMenuW(hModels, MF_STRING, ID_MODEL_CUSTOM, L"Browse Custom .gguf...");
    AppendMenuW(hSet, MF_POPUP, (UINT_PTR)hModels, L"Local &Model");
    AppendMenuW(hSet, MF_SEPARATOR, 0, nullptr);
    AppendMenuW(hSet, MF_STRING, ID_SET_THINK, L"Default &Thinking Mode");
    HMENU hCtx = CreatePopupMenu();
    AppendMenuW(hCtx, MF_STRING, ID_CTX_8K, L"8192 (Compact - 8 GB RAM)");
    AppendMenuW(hCtx, MF_STRING, ID_CTX_16K, L"16384 (Default - Quantized KV)");
    AppendMenuW(hCtx, MF_STRING, ID_CTX_32K, L"32768 (Large - 16 GB RAM)");
    AppendMenuW(hCtx, MF_STRING, ID_CTX_64K, L"65536 (Ultra - 16+ GB RAM)");
    AppendMenuW(hSet, MF_POPUP, (UINT_PTR)hCtx, L"&Context Window");
    AppendMenuW(hBar, MF_POPUP, (UINT_PTR)hSet, L"&Settings");

    HMENU hHelp = CreatePopupMenu();
    AppendMenuW(hHelp, MF_STRING, ID_HELP_LOG, L"View &Engine Log");
    AppendMenuW(hHelp, MF_STRING, ID_HELP_HLOG, L"View &Harness Log");
    AppendMenuW(hHelp, MF_STRING, ID_HELP_GH, L"&GitHub Repository");
    AppendMenuW(hHelp, MF_SEPARATOR, 0, nullptr);
    AppendMenuW(hHelp, MF_STRING, ID_HELP_ABOUT, L"&About Solusi");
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
    HANDLE hMutex = CreateMutexW(nullptr, TRUE, L"Local\\solusi_desktop_app_v1");
    if (GetLastError() == ERROR_ALREADY_EXISTS) {
        EnumWindows(FocusExistingEnum, 0);
        if (hMutex) CloseHandle(hMutex);
        return 0;
    }

    WSADATA wsa{};
    WSAStartup(MAKEWORD(2, 2), &wsa);
    OleInitialize(nullptr);

    wchar_t exeBuf[MAX_PATH * 4]{};
    GetModuleFileNameW(nullptr, exeBuf, (DWORD)std::size(exeBuf));
    g.exeDir = exeBuf;
    auto slash = g.exeDir.find_last_of(L"\\/");
    if (slash != std::wstring::npos) g.exeDir.resize(slash);

    PWSTR localAppData = nullptr;
    if (SUCCEEDED(SHGetKnownFolderPath(FOLDERID_LocalAppData, 0, nullptr, &localAppData)) && localAppData) {
        std::wstring lad(localAppData);
        g.dataDir = lad + L"\\Solusi";
        g.legacyDataDir = lad + L"\\wloyal";
        CoTaskMemFree(localAppData);
    } else {
        g.dataDir = g.exeDir + L"\\data";
    }
    g.modelDir = g.dataDir + L"\\model";
    g.serverExe = g.exeDir + L"\\llama-server.exe";
    g.harnessExe = g.exeDir + L"\\solusi-harness.exe";
    g.configPath = g.dataDir + L"\\config.ini";
    g.logPath = g.dataDir + L"\\server.log";
    g.harnessLogPath = g.dataDir + L"\\harness.log";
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

    LoadConfig();
    ResolveInitialModel();

    try {
        webview::webview w(false, nullptr);
        g.wv = &w;
        w.set_title("Solusi");
        w.set_size(1280, 820, WEBVIEW_HINT_NONE);

        auto winRes = w.window();
        if (winRes.ok() && winRes.value()) {
            g.hwnd = (HWND)winRes.value();
            ApplyWindowChrome(g.hwnd);
        }

        w.bind("appReady", [](const std::string &) -> std::string {
            if (!g.modelPath.empty() && FileExists(g.modelPath)) {
                LaunchEnginesAsync(false);
            } else {
                ShowSetupScreen();
            }
            return "null";
        });
        w.bind("appPickSetupModel", [](const std::string &req) -> std::string {
            std::string id = ParseFirstJsonStringArg(req);
            if (!id.empty()) {
                g.selectedModelId = GetModelSpec(id).id;
                SaveConfig();
                UpdateMenuChecks();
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
            LaunchEnginesAsync(false);
            return "null";
        });
        w.bind("appOpenLog", [](const std::string &) -> std::string {
            ShellExecuteW(g.hwnd, L"open", g.logPath.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
            return "null";
        });

        // Native bindings exposed to the Solusi React UI across navigations.
        w.bind("solusiGetLocalModels", [](const std::string &) -> std::string {
            return BuildModelsJson();
        });

        w.bind("solusiSelectLocalModel", [](const std::string &req) -> std::string {
            std::string id = ParseFirstJsonStringArg(req);
            if (!id.empty() && g.wv) {
                g.wv->dispatch([id]() { SelectLocalModelById(id); });
            }
            return "true";
        });

        w.bind("solusiBrowseLocalModel", [](const std::string &) -> std::string {
            if (g.wv) g.wv->dispatch([]() { BrowseForModel(); });
            return "true";
        });
        w.bind("solusiPickFolder", [](const std::string &seq, const std::string &, void *) {
            if (!g.wv) return;
            g.wv->dispatch([seq]() {
                std::wstring chosen = BrowseForFolderNative();
                std::string json = "\"" + JsonEscape(WideToUtf8(chosen)) + "\"";
                if (g.wv && !g.shuttingDown) g.wv->resolve(seq, 0, json);
            });
        }, nullptr);

        w.bind("solusiOpenExternal", [](const std::string &req) -> std::string {
            std::string url = ParseFirstJsonStringArg(req);
            if (url.rfind("http://", 0) == 0 || url.rfind("https://", 0) == 0) {
                std::wstring wurl = Utf8ToWide(url);
                ShellExecuteW(g.hwnd, L"open", wurl.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
            }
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
    StopAllEngines();
    StopCurl();
    if (g.hJob) CloseHandle(g.hJob);
    OleUninitialize();
    WSACleanup();
    if (hMutex) CloseHandle(hMutex);
    return 0;
}
