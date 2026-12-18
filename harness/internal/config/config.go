package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	AppName    = "Solusi"
	AppVersion = "0.2.0"
)

// PluginFlags toggles the built-in zero-dependency non-coding plugins.
type PluginFlags struct {
	Documents bool `json:"documents"`
	Research  bool `json:"research"`
	Academic  bool `json:"academic"`
	Data      bool `json:"data"`
	Memory    bool `json:"memory"`
	Workspace bool `json:"workspace"`
	Vault     bool `json:"vault"`
}

// ProviderConfig holds active LLM provider settings.
type ProviderConfig struct {
	// Mode: "local" (default llama-server.exe) or "cloud" (OpenAI-compatible endpoint).
	Mode        string `json:"mode"`
	CloudURL    string `json:"cloud_url"`
	CloudAPIKey string `json:"cloud_api_key"`
	CloudModel  string `json:"cloud_model"`
	// Optional local/remote embeddings endpoint (e.g., http://127.0.0.1:8082/v1).
	EmbedURL   string `json:"embed_url"`
	EmbedModel string `json:"embed_model"`
}

// SearchConfig holds optional search provider API keys (DDG works without keys).
type SearchConfig struct {
	Provider   string `json:"provider"` // "duckduckgo" | "brave" | "tavily" | "searxng"
	BraveKey   string `json:"brave_key"`
	TavilyKey  string `json:"tavily_key"`
	SearxngURL string `json:"searxng_url"`
}

// Settings is persisted to %LOCALAPPDATA%\Solusi\settings.json.
type Settings struct {
	OfflineMode     bool           `json:"offline_mode"`
	DefaultThinking bool           `json:"default_thinking"`
	Theme           string         `json:"theme"` // "dark" | "light" | "system"
	CtxSize         int            `json:"ctx_size"`
	MaxToolSteps    int            `json:"max_tool_steps"`
	Temperature     float64        `json:"temperature"`
	PresencePenalty float64        `json:"presence_penalty"`
	Plugins         PluginFlags    `json:"plugins"`
	Provider        ProviderConfig `json:"provider"`
	Search          SearchConfig   `json:"search"`
	ActiveWorkspace string         `json:"active_workspace"`
}

// Manager provides thread-safe access to Solusi runtime paths and settings.
type Manager struct {
	mu           sync.RWMutex
	DataDir      string
	SkillsDir    string
	UploadsDir   string
	ExportsDir   string
	MCPConfig    string
	DBPath       string
	SettingsPath string
	LlamaURL     string
	ModelID      string
	ModelName    string
	ModelLabel   string
	ModelFamily  string
	settings     Settings
}

func DefaultSettings() Settings {
	return Settings{
		OfflineMode:     false, // Default web enabled; 1-click Offline Lock disables all outbound calls.
		DefaultThinking: false,
		Theme:           "dark",
		CtxSize:         16384,
		MaxToolSteps:    16,
		Temperature:     0.7,
		PresencePenalty: 1.5,
		Plugins: PluginFlags{
			Documents: true,
			Research:  true,
			Academic:  true,
			Data:      true,
			Memory:    true,
			Workspace: true,
			Vault:     true,
		},
		Provider: ProviderConfig{
			Mode:       "local",
			CloudURL:   "https://api.openai.com/v1",
			CloudModel: "gpt-4o-mini",
		},
		Search: SearchConfig{
			Provider: "duckduckgo",
		},
	}
}

func DefaultDataDir() string {
	if lad := os.Getenv("LOCALAPPDATA"); lad != "" {
		return filepath.Join(lad, AppName)
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		return filepath.Join(home, ".solusi")
	}
	return filepath.Join(".", "data")
}

func NewManager(dataDir, llamaURL string) (*Manager, error) {
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	if llamaURL == "" {
		llamaURL = "http://127.0.0.1:8080"
	}
	m := &Manager{
		DataDir:      dataDir,
		SkillsDir:    filepath.Join(dataDir, "skills"),
		UploadsDir:   filepath.Join(dataDir, "uploads"),
		ExportsDir:   filepath.Join(dataDir, "exports"),
		MCPConfig:    filepath.Join(dataDir, "mcp.json"),
		DBPath:       filepath.Join(dataDir, "workspace.db"),
		SettingsPath: filepath.Join(dataDir, "settings.json"),
		LlamaURL:     llamaURL,
		ModelID:      "loyal-6gb",
		ModelName:    "loyal",
		ModelLabel:   "Loyal 6GB",
		ModelFamily:  "loyal",
		settings:     DefaultSettings(),
	}
	for _, d := range []string{m.DataDir, m.SkillsDir, m.UploadsDir, m.ExportsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	m.load()
	return m, nil
}

func (m *Manager) load() {
	b, err := os.ReadFile(m.SettingsPath)
	if err != nil {
		return
	}
	s := DefaultSettings()
	if err := json.Unmarshal(b, &s); err == nil {
		if s.MaxToolSteps <= 0 {
			s.MaxToolSteps = 16
		}
		if s.CtxSize <= 0 {
			s.CtxSize = 16384
		}
		if s.Theme == "" {
			s.Theme = "dark"
		}
		if s.Provider.Mode == "" {
			s.Provider.Mode = "local"
		}
		if s.Search.Provider == "" {
			s.Search.Provider = "duckduckgo"
		}
		m.settings = s
	}
}

func (m *Manager) Get() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings
}

func (m *Manager) Update(fn func(*Settings)) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.settings)
	b, err := json.MarshalIndent(m.settings, "", "  ")
	if err != nil {
		return m.settings, err
	}
	if err := os.WriteFile(m.SettingsPath, b, 0o644); err != nil {
		return m.settings, err
	}
	return m.settings, nil
}

func (m *Manager) SetLocalModel(id, alias, label, family string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id != "" {
		m.ModelID = id
	}
	if alias != "" {
		m.ModelName = alias
	}
	if label != "" {
		m.ModelLabel = label
	}
	if family != "" {
		m.ModelFamily = family
	}
}

func (m *Manager) IsOffline() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings.OfflineMode
}
