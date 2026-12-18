import React, { useEffect, useState } from 'react';
import {
  Brain,
  CheckCircle2,
  FolderOpen,
  Keyboard,
  Monitor,
  Moon,
  Plug,
  Plus,
  RefreshCw,
  Settings as SettingsIcon,
  Sparkles,
  Sun,
  Trash2,
  X,
  XCircle,
} from 'lucide-react';
import type { Health, LocalModelsState, MCPServerStatus, MemoryItem, PluginFlags, Settings, Skill } from '../types';

export type ModalTab = 'plugins' | 'skills' | 'memory' | 'settings' | 'workspace' | null;

const PLUGIN_META: { key: keyof PluginFlags; name: string; desc: string; network?: boolean }[] = [
  {
    key: 'documents',
    name: 'Documents & Office Pack',
    desc: 'Read PDF, DOCX, XLSX, PPTX, CSV, EPUB, HTML, MD and export real Word/Excel files.',
  },
  {
    key: 'vault',
    name: 'Knowledge Vault (FTS5)',
    desc: 'Instant local full-text search across indexed workspace files with page citations.',
  },
  {
    key: 'data',
    name: 'Spreadsheet & SQL Analyst',
    desc: 'Query CSV/XLSX tables with read-only SQLite for exact math and aggregations.',
  },
  {
    key: 'research',
    name: 'Deep Web Research',
    desc: 'Search the web (DuckDuckGo / Brave / Tavily / SearXNG) and read clean articles.',
    network: true,
  },
  {
    key: 'academic',
    name: 'Academic & Literature',
    desc: 'Query ArXiv preprints, Crossref DOIs, and Wikipedia summaries.',
    network: true,
  },
  {
    key: 'memory',
    name: 'Personal Memory & Notes',
    desc: 'Remember preferences, glossary terms, and project facts across sessions.',
  },
  {
    key: 'workspace',
    name: 'Workspace File Organizer',
    desc: 'List, preview, and organize files inside your linked folder with approval prompts.',
  },
];

const PREF_TABS: { id: Exclude<ModalTab, null | 'workspace'>; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: 'settings', label: 'General & AI', icon: SettingsIcon },
  { id: 'plugins', label: 'Plugins & MCP', icon: Plug },
  { id: 'skills', label: 'Skills', icon: Sparkles },
  { id: 'memory', label: 'Memory', icon: Brain },
];

const SHORTCUTS: { keys: string[]; label: string }[] = [
  { keys: ['Ctrl', 'N'], label: 'New conversation' },
  { keys: ['Ctrl', 'B'], label: 'Toggle sidebar' },
  { keys: ['Ctrl', '.'], label: 'Toggle Artifacts Canvas' },
  { keys: ['Ctrl', ','], label: 'Open Settings' },
  { keys: ['Ctrl', 'Shift', 'O'], label: 'Toggle Offline Lock' },
];

const inputCls =
  'h-9 w-full rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] px-3 text-[13.5px] text-[var(--text-primary)] outline-none placeholder:text-[var(--text-muted)] focus:border-[var(--accent)]';

const selectCls =
  'h-9 w-full rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] px-3 text-[13.5px] text-[var(--text-primary)] outline-none focus:border-[var(--accent)] [&>option]:bg-[var(--bg-surface)] [&>option]:text-[var(--text-primary)]';

const textareaCls =
  'w-full rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] p-3 text-[13.5px] leading-relaxed text-[var(--text-primary)] outline-none transition placeholder:text-[var(--text-muted)] focus:border-[var(--accent)]';

export const ModalDrawer: React.FC<{
  tab: ModalTab;
  onSelectTab: (t: ModalTab) => void;
  onClose: () => void;
  settings: Settings;
  health: Health | null;
  onSaveSettings: (s: Settings) => Promise<void>;
  mcpServers: MCPServerStatus[];
  runtimes: Record<string, boolean>;
  onUpsertMCP: (name: string, cfg: { command?: string; args?: string[]; url?: string; enabled?: boolean }) => Promise<void>;
  onDeleteMCP: (name: string) => Promise<void>;
  onReloadMCP: () => Promise<void>;
  skills: Skill[];
  onSaveSkill: (name: string, desc: string, body: string) => Promise<void>;
  onUseSkill: (cmd: string) => void;
  memories: MemoryItem[];
  onAddMemory: (category: string, content: string, global: boolean) => Promise<void>;
  onDeleteMemory: (id: string) => Promise<void>;
  onCreateWorkspace: (name: string, folder: string) => Promise<void>;
}> = ({
  tab,
  onSelectTab,
  onClose,
  settings,
  health,
  onSaveSettings,
  mcpServers,
  runtimes,
  onUpsertMCP,
  onDeleteMCP,
  onReloadMCP,
  skills,
  onSaveSkill,
  onUseSkill,
  memories,
  onAddMemory,
  onDeleteMemory,
  onCreateWorkspace,
}) => {
  const [mcpName, setMcpName] = useState('');
  const [mcpMode, setMcpMode] = useState<'stdio' | 'url'>('url');
  const [mcpCmd, setMcpCmd] = useState('');
  const [mcpArgs, setMcpArgs] = useState('');
  const [mcpUrl, setMcpUrl] = useState('');
  const [reloadingMCP, setReloadingMCP] = useState(false);

  const [skName, setSkName] = useState('');
  const [skDesc, setSkDesc] = useState('');
  const [skBody, setSkBody] = useState('');

  const [memCat, setMemCat] = useState('preference');
  const [memText, setMemText] = useState('');
  const [memGlobal, setMemGlobal] = useState(false);

  const [wsName, setWsName] = useState('');
  const [wsFolder, setWsFolder] = useState('');

  const [localSettings, setLocalSettings] = useState<Settings>(settings);
  const [savingSettings, setSavingSettings] = useState(false);
  const [savedToast, setSavedToast] = useState(false);
  const [localModels, setLocalModels] = useState<LocalModelsState | null>(null);
  const [switchingModelId, setSwitchingModelId] = useState<string | null>(null);

  useEffect(() => {
    setLocalSettings(settings);
    setSavedToast(false);
  }, [settings, tab]);

  useEffect(() => {
    if (tab !== 'settings') return;
    if (typeof window.solusiGetLocalModels === 'function') {
      window
        .solusiGetLocalModels()
        .then((res) => {
          const parsed = typeof res === 'string' ? (JSON.parse(res) as LocalModelsState) : res;
          if (parsed && Array.isArray(parsed.models)) setLocalModels(parsed);
        })
        .catch(() => {});
    }
  }, [tab]);

  // Escape closes the modal cleanly
  useEffect(() => {
    if (!tab) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [tab, onClose]);

  if (!tab) return null;

  const togglePlugin = async (key: keyof PluginFlags) => {
    const next = { ...settings, plugins: { ...settings.plugins, [key]: !settings.plugins[key] } };
    await onSaveSettings(next);
  };

  const applyThemeImmediately = async (theme: Settings['theme']) => {
    const next = { ...localSettings, theme };
    setLocalSettings(next);
    await onSaveSettings({ ...settings, theme });
  };

  // Focused, compact dialog for creating a new workspace
  if (tab === 'workspace') {
    return (
      <div
        className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
        onClick={onClose}
        role="dialog"
        aria-modal="true"
        aria-label="New Workspace"
      >
        <div
          className="flex w-full max-w-lg flex-col overflow-hidden rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)]"
          style={{ boxShadow: 'var(--shadow-modal)' }}
          onClick={(e) => e.stopPropagation()}
        >
          <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-5 py-4">
            <div className="flex items-center gap-2.5 text-[15px] font-semibold text-[var(--text-primary)]">
              <FolderOpen className="h-4.5 w-4.5 text-[var(--warning-fg)]" />
              <span>New Workspace</span>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              aria-label="Close dialog"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
          <div className="space-y-4 p-5">
            <div>
              <label className="mb-1.5 block text-[13px] font-medium text-[var(--text-secondary)]">
                Workspace Name
              </label>
              <input
                autoFocus
                value={wsName}
                onChange={(e) => setWsName(e.target.value)}
                onKeyDown={async (e) => {
                  if (e.key === 'Enter' && wsName.trim()) {
                    await onCreateWorkspace(wsName.trim(), wsFolder.trim());
                    setWsName('');
                    setWsFolder('');
                    onClose();
                  }
                }}
                placeholder="e.g. Q4 Market Research"
                className={inputCls}
              />
            </div>
            <div>
              <label className="mb-1.5 block text-[13px] font-medium text-[var(--text-secondary)]">
                Linked Local Folder <span className="font-normal text-[var(--text-muted)]">(optional)</span>
              </label>
              <div className="flex gap-2">
                <input
                  value={wsFolder}
                  onChange={(e) => setWsFolder(e.target.value)}
                  placeholder="C:\Users\you\Documents\Research"
                  className={`${inputCls} flex-1`}
                />
                {window.solusiPickFolder && (
                  <button
                    type="button"
                    onClick={async () => {
                      const p = await window.solusiPickFolder?.();
                      if (p) setWsFolder(p);
                    }}
                    className="h-9 shrink-0 rounded-xl border border-[var(--border-default)] bg-[var(--bg-elevated)] px-3.5 text-[13px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                  >
                    Browse…
                  </button>
                )}
              </div>
              <p className="mt-1.5 text-[12px] text-[var(--text-muted)]">
                Documents in this folder are automatically indexed locally into your Knowledge Vault.
              </p>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={onClose}
                className="h-9 rounded-xl border border-[var(--border-default)] px-4 text-[13.5px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={!wsName.trim()}
                onClick={async () => {
                  await onCreateWorkspace(wsName.trim(), wsFolder.trim());
                  setWsName('');
                  setWsFolder('');
                  onClose();
                }}
                className="h-9 rounded-xl bg-[var(--accent)] px-4 text-[13.5px] font-semibold text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-40"
              >
                Create Workspace
              </button>
            </div>
          </div>
        </div>
      </div>
    );
  }

  const activeMeta = PREF_TABS.find((t) => t.id === tab) || PREF_TABS[0];

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] p-4 backdrop-blur-xs"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label="Solusi Preferences"
    >
      <div
        className="flex h-[min(86vh,700px)] w-full max-w-4xl flex-col overflow-hidden rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] sm:flex-row"
        style={{ boxShadow: 'var(--shadow-modal)' }}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Left Navigation Rail (1-click switching between all preferences tabs) */}
        <nav className="flex shrink-0 flex-row items-center justify-between gap-1 border-b border-[var(--border-subtle)] bg-[var(--bg-sidebar)] p-2.5 sm:w-52 sm:flex-col sm:items-stretch sm:justify-start sm:border-b-0 sm:border-r sm:p-3">
          <div className="hidden px-2.5 pb-2 pt-1 text-[12px] font-semibold uppercase tracking-wider text-[var(--text-muted)] sm:block">
            Workspace Hub
          </div>
          <div className="flex flex-1 gap-1 overflow-x-auto sm:flex-col">
            {PREF_TABS.map((item) => {
              const Icon = item.icon;
              const selected = tab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => onSelectTab(item.id)}
                  className={`flex h-9 shrink-0 items-center gap-2.5 rounded-xl px-3 text-[13.5px] font-medium ${
                    selected
                      ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs ring-1 ring-[var(--border-default)]'
                      : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                  }`}
                >
                  <Icon className={`h-4 w-4 shrink-0 ${selected ? 'text-[var(--accent-fg)]' : 'text-[var(--text-muted)]'}`} />
                  <span>{item.label}</span>
                  {item.id === 'plugins' && mcpServers.length > 0 && (
                    <span className="ml-auto hidden rounded-full bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[11px] text-[var(--text-muted)] tabular-nums sm:inline">
                      {mcpServers.length}
                    </span>
                  )}
                  {item.id === 'memory' && memories.length > 0 && (
                    <span className="ml-auto hidden rounded-full bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[11px] text-[var(--text-muted)] tabular-nums sm:inline">
                      {memories.length}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
          <button
            type="button"
            onClick={onClose}
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] sm:hidden"
            aria-label="Close"
          >
            <X className="h-4 w-4" />
          </button>
        </nav>

        {/* Main Content Pane */}
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="flex h-14 shrink-0 items-center justify-between border-b border-[var(--border-subtle)] px-6">
            <h2 className="text-[16px] font-semibold tracking-tight text-[var(--text-primary)]">{activeMeta.label}</h2>
            <button
              type="button"
              onClick={onClose}
              className="hidden h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] sm:flex"
              title="Close (Esc)"
              aria-label="Close dialog"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <div className="min-h-0 flex-1 overflow-auto p-6">
            {/* ============================================================
                TAB: GENERAL & AI SETTINGS
               ============================================================ */}
            {tab === 'settings' && (
              <div className="space-y-6">
                {/* Appearance (Instant Apply) */}
                <div>
                  <div className="mb-2 text-[13px] font-semibold text-[var(--text-primary)]">Appearance</div>
                  <div className="grid grid-cols-3 gap-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)] p-1">
                    {(
                      [
                        { id: 'light', label: 'Light', icon: Sun },
                        { id: 'dark', label: 'Dark', icon: Moon },
                        { id: 'system', label: 'System', icon: Monitor },
                      ] as const
                    ).map((opt) => {
                      const Icon = opt.icon;
                      const active = localSettings.theme === opt.id;
                      return (
                        <button
                          key={opt.id}
                          type="button"
                          onClick={() => applyThemeImmediately(opt.id)}
                          className={`flex h-9 items-center justify-center gap-2 rounded-lg text-[13.5px] font-medium ${
                            active
                              ? 'bg-[var(--bg-surface)] text-[var(--text-primary)] shadow-xs ring-1 ring-[var(--border-default)]'
                              : 'text-[var(--text-muted)] hover:text-[var(--text-primary)]'
                          }`}
                        >
                          <Icon className="h-4 w-4" />
                          <span>{opt.label}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>

                {/* AI Provider */}
                <div className="space-y-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-4">
                  <div>
                    <label className="mb-1.5 block text-[13px] font-semibold text-[var(--text-primary)]">
                      AI Inference Provider
                    </label>
                    <select
                      value={localSettings.provider.mode}
                      onChange={(e) =>
                        setLocalSettings({
                          ...localSettings,
                          provider: { ...localSettings.provider, mode: e.target.value as 'local' | 'cloud' },
                        })
                      }
                      className={selectCls}
                    >
                      <option value="local">Local Engine (GGUF — Default, Private)</option>
                      <option value="cloud">Cloud OpenAI-Compatible API</option>
                    </select>
                  </div>

                  {localSettings.provider.mode === 'local' && (
                    <div className="space-y-2 pt-1">
                      <div className="flex items-center justify-between">
                        <span className="text-[12px] font-medium text-[var(--text-secondary)]">
                          Local Model {health?.model_label ? `· Active: ${health.model_label}` : ''}
                        </span>
                        {typeof window.solusiBrowseLocalModel === 'function' && (
                          <button
                            type="button"
                            onClick={() => window.solusiBrowseLocalModel?.()}
                            className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                          >
                            <FolderOpen className="h-3.5 w-3.5" />
                            <span>Browse .gguf…</span>
                          </button>
                        )}
                      </div>

                      {localModels ? (
                        <div className="space-y-1.5">
                          {localModels.models.map((m) => (
                            <div
                              key={m.id}
                              className={`flex items-center justify-between gap-3 rounded-xl border px-3 py-2.5 transition ${
                                m.active
                                  ? 'border-[var(--accent)] bg-[var(--accent-soft)]'
                                  : 'border-[var(--border-subtle)] bg-[var(--bg-canvas)]/70'
                              }`}
                            >
                              <div className="min-w-0">
                                <div className="flex items-center gap-2 text-[13px] font-semibold text-[var(--text-primary)]">
                                  <span className="truncate">{m.name}</span>
                                  <span className="rounded-md bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-muted)]">
                                    {m.size_label}
                                  </span>
                                </div>
                                <div className="mt-0.5 text-[11.5px] text-[var(--text-muted)]">{m.subtitle}</div>
                              </div>
                              {m.active ? (
                                <span className="shrink-0 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11.5px] font-semibold text-white">
                                  Active
                                </span>
                              ) : (
                                <button
                                  type="button"
                                  disabled={switchingModelId !== null}
                                  onClick={() => {
                                    setSwitchingModelId(m.id);
                                    window.solusiSelectLocalModel?.(m.id);
                                  }}
                                  className="shrink-0 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11.5px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)] disabled:opacity-50"
                                >
                                  {switchingModelId === m.id
                                    ? 'Switching…'
                                    : m.downloaded
                                      ? 'Switch'
                                      : m.partial_pct > 0
                                        ? `Resume (${m.partial_pct}%)`
                                        : 'Download'}
                                </button>
                              )}
                            </div>
                          ))}
                        </div>
                      ) : (
                        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-canvas)]/60 px-3 py-2 text-[12px] text-[var(--text-muted)]">
                          Active local model: <strong className="text-[var(--text-primary)]">{health?.model_label || 'Loyal 6GB'}</strong>.
                          Switch between Loyal 6GB and Nanbeige4.3-3B from the desktop app&apos;s <strong>Settings → Local Model</strong> menu or CLI <code className="font-mono">-Model</code> flag.
                        </div>
                      )}
                    </div>
                  )}

                  {localSettings.provider.mode === 'cloud' && (
                    <div className="space-y-2.5 pt-1">
                      <input
                        value={localSettings.provider.cloud_url}
                        onChange={(e) =>
                          setLocalSettings({
                            ...localSettings,
                            provider: { ...localSettings.provider, cloud_url: e.target.value },
                          })
                        }
                        placeholder="https://api.openai.com/v1"
                        className={inputCls}
                      />
                      <div className="grid gap-2.5 sm:grid-cols-2">
                        <input
                          type="password"
                          value={localSettings.provider.cloud_api_key}
                          onChange={(e) =>
                            setLocalSettings({
                              ...localSettings,
                              provider: { ...localSettings.provider, cloud_api_key: e.target.value },
                            })
                          }
                          placeholder="API Key"
                          className={inputCls}
                        />
                        <input
                          value={localSettings.provider.cloud_model}
                          onChange={(e) =>
                            setLocalSettings({
                              ...localSettings,
                              provider: { ...localSettings.provider, cloud_model: e.target.value },
                            })
                          }
                          placeholder="Model name (e.g. gpt-4o-mini)"
                          className={inputCls}
                        />
                      </div>
                    </div>
                  )}
                </div>

                {/* Web Search Engine */}
                <div className="space-y-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-4">
                  <div className="text-[13px] font-semibold text-[var(--text-primary)]">
                    Web Search Engine <span className="font-normal text-[var(--text-muted)]">(when Online)</span>
                  </div>
                  <select
                    value={localSettings.search.provider}
                    onChange={(e) =>
                      setLocalSettings({
                        ...localSettings,
                        search: {
                          ...localSettings.search,
                          provider: e.target.value as Settings['search']['provider'],
                        },
                      })
                    }
                    className={selectCls}
                  >
                    <option value="duckduckgo">DuckDuckGo (Default — Zero API key)</option>
                    <option value="brave">Brave Search API</option>
                    <option value="tavily">Tavily Search API</option>
                    <option value="searxng">Self-hosted SearXNG</option>
                  </select>
                  {localSettings.search.provider === 'brave' && (
                    <input
                      type="password"
                      value={localSettings.search.brave_key}
                      onChange={(e) =>
                        setLocalSettings({
                          ...localSettings,
                          search: { ...localSettings.search, brave_key: e.target.value },
                        })
                      }
                      placeholder="Brave Search API Key"
                      className={inputCls}
                    />
                  )}
                  {localSettings.search.provider === 'tavily' && (
                    <input
                      type="password"
                      value={localSettings.search.tavily_key}
                      onChange={(e) =>
                        setLocalSettings({
                          ...localSettings,
                          search: { ...localSettings.search, tavily_key: e.target.value },
                        })
                      }
                      placeholder="Tavily API Key"
                      className={inputCls}
                    />
                  )}
                  {localSettings.search.provider === 'searxng' && (
                    <input
                      value={localSettings.search.searxng_url}
                      onChange={(e) =>
                        setLocalSettings({
                          ...localSettings,
                          search: { ...localSettings.search, searxng_url: e.target.value },
                        })
                      }
                      placeholder="http://127.0.0.1:8888"
                      className={inputCls}
                    />
                  )}
                </div>

                {/* Generation Controls */}
                <div className="grid gap-4 sm:grid-cols-2">
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-3.5">
                    <div className="mb-2 flex items-center justify-between text-[13px]">
                      <label className="font-medium text-[var(--text-primary)]">Max Tool Steps</label>
                      <span className="font-mono font-semibold text-[var(--accent-fg)] tabular-nums">
                        {localSettings.max_tool_steps}
                      </span>
                    </div>
                    <input
                      type="range"
                      min={4}
                      max={30}
                      value={localSettings.max_tool_steps}
                      onChange={(e) =>
                        setLocalSettings({ ...localSettings, max_tool_steps: Number(e.target.value) })
                      }
                      className="w-full accent-[var(--accent)]"
                    />
                  </div>
                  <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-3.5">
                    <div className="mb-2 flex items-center justify-between text-[13px]">
                      <label className="font-medium text-[var(--text-primary)]">Temperature</label>
                      <span className="font-mono font-semibold text-[var(--accent-fg)] tabular-nums">
                        {localSettings.temperature.toFixed(1)}
                      </span>
                    </div>
                    <input
                      type="range"
                      min={0}
                      max={1.5}
                      step={0.1}
                      value={localSettings.temperature}
                      onChange={(e) =>
                        setLocalSettings({ ...localSettings, temperature: Number(e.target.value) })
                      }
                      className="w-full accent-[var(--accent)]"
                    />
                  </div>
                </div>

                {/* Keyboard Shortcuts Reference */}
                <div className="rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-4">
                  <div className="mb-2.5 flex items-center gap-2 text-[13px] font-semibold text-[var(--text-primary)]">
                    <Keyboard className="h-4 w-4 text-[var(--text-muted)]" />
                    <span>Keyboard Shortcuts</span>
                  </div>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {SHORTCUTS.map((sc) => (
                      <div key={sc.label} className="flex items-center justify-between gap-2 text-[12.5px]">
                        <span className="text-[var(--text-secondary)]">{sc.label}</span>
                        <span className="flex items-center gap-1">
                          {sc.keys.map((k) => (
                            <kbd key={k} className="kbd-hint">
                              {k}
                            </kbd>
                          ))}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>

                <p className="text-[12.5px] leading-relaxed text-[var(--text-muted)]">
                  Tip: Context window size (<code className="font-mono">8K</code> / <code className="font-mono">16K</code> /{' '}
                  <code className="font-mono">32K</code> / <code className="font-mono">64K</code>) and switching local{' '}
                  <code className="font-mono">.gguf</code> models are available in the native top{' '}
                  <strong>File / Settings</strong> menu (restarts the local engine cleanly).
                </p>
              </div>
            )}

            {/* ============================================================
                TAB: PLUGINS & MCP
               ============================================================ */}
            {tab === 'plugins' && (
              <div className="space-y-6">
                <div>
                  <h3 className="mb-3 text-[12px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Built-In Plugins (Zero External Dependencies)
                  </h3>
                  <div className="grid gap-3 sm:grid-cols-2">
                    {PLUGIN_META.map((p) => {
                      const enabled = settings.plugins[p.key];
                      const blocked = p.network && settings.offline_mode;
                      return (
                        <div
                          key={p.key}
                          className="flex items-start justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-3.5 transition hover:border-[var(--border-default)]"
                        >
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1.5 text-[13.5px] font-semibold text-[var(--text-primary)]">
                              <span>{p.name}</span>
                              {blocked && (
                                <span className="rounded-md border border-[var(--warning-border)] bg-[var(--warning-soft)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--warning-fg)]">
                                  Offline Lock
                                </span>
                              )}
                            </div>
                            <p className="mt-1 text-[12.5px] leading-snug text-[var(--text-muted)]">{p.desc}</p>
                          </div>
                          <button
                            type="button"
                            role="switch"
                            aria-checked={enabled}
                            aria-label={`Toggle ${p.name}`}
                            onClick={() => togglePlugin(p.key)}
                            className={`mt-0.5 flex h-6 w-11 shrink-0 items-center rounded-full p-0.5 transition ${
                              enabled ? 'bg-[var(--accent)]' : 'bg-[var(--border-strong)]'
                            }`}
                          >
                            <div
                              className={`h-5 w-5 rounded-full bg-white shadow-xs transition-transform ${
                                enabled ? 'translate-x-5' : 'translate-x-0'
                              }`}
                            />
                          </button>
                        </div>
                      );
                    })}
                  </div>
                </div>

                <div>
                  <div className="mb-3 flex items-center justify-between gap-2">
                    <h3 className="text-[12px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                      External MCP Servers (stdio &amp; HTTP/SSE)
                    </h3>
                    <button
                      type="button"
                      onClick={async () => {
                        setReloadingMCP(true);
                        try {
                          await onReloadMCP();
                        } finally {
                          setReloadingMCP(false);
                        }
                      }}
                      className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-3 text-[12.5px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                    >
                      <RefreshCw className={`h-3.5 w-3.5 ${reloadingMCP ? 'animate-spin' : ''}`} />
                      <span>Reload</span>
                    </button>
                  </div>

                  <div className="mb-3.5 flex flex-wrap items-center gap-1.5 text-[12px]">
                    <span className="text-[var(--text-muted)]">Detected runtimes:</span>
                    {Object.entries(runtimes).map(([k, ok]) => (
                      <span
                        key={k}
                        className={`rounded-md px-2 py-0.5 font-mono font-medium ${
                          ok
                            ? 'bg-[var(--success-soft)] text-[var(--success-fg)]'
                            : 'bg-[var(--bg-elevated)] text-[var(--text-muted)]'
                        }`}
                      >
                        {k} {ok ? '✓' : '—'}
                      </span>
                    ))}
                  </div>

                  {mcpServers.length === 0 ? (
                    <p className="mb-4 rounded-xl border border-dashed border-[var(--border-default)] p-4 text-center text-[13px] text-[var(--text-muted)]">
                      No external MCP servers configured yet. Add one below (saved to <code className="font-mono">mcp.json</code>).
                    </p>
                  ) : (
                    <div className="mb-4 space-y-2.5">
                      {mcpServers.map((s) => (
                        <div
                          key={s.name}
                          className="flex items-start justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-3.5 text-[13px]"
                        >
                          <div className="min-w-0">
                            <div className="flex items-center gap-2 font-semibold text-[var(--text-primary)]">
                              {s.connected ? (
                                <CheckCircle2 className="h-4 w-4 shrink-0 text-[var(--success-fg)]" />
                              ) : (
                                <XCircle className="h-4 w-4 shrink-0 text-[var(--danger-fg)]" />
                              )}
                              <span>{s.name}</span>
                              <span className="font-normal text-[var(--text-muted)] tabular-nums">
                                ({s.tool_count} tools)
                              </span>
                            </div>
                            {s.error && <div className="mt-1 text-[12.5px] text-[var(--danger-fg)]">{s.error}</div>}
                            {s.tools.length > 0 && (
                              <div className="mt-1.5 font-mono text-[12px] text-[var(--text-muted)]">
                                {s.tools.join(', ')}
                              </div>
                            )}
                          </div>
                          <button
                            type="button"
                            onClick={() => onDeleteMCP(s.name)}
                            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)]"
                            title={`Remove ${s.name}`}
                            aria-label={`Remove ${s.name}`}
                          >
                            <Trash2 className="h-4 w-4" />
                          </button>
                        </div>
                      ))}
                    </div>
                  )}

                  <div className="space-y-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-4">
                    <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">Add MCP Server</div>
                    <div className="grid gap-2.5 sm:grid-cols-2">
                      <input
                        value={mcpName}
                        onChange={(e) => setMcpName(e.target.value)}
                        placeholder="Server name (e.g. notion)"
                        className={inputCls}
                      />
                      <select
                        value={mcpMode}
                        onChange={(e) => setMcpMode(e.target.value as 'stdio' | 'url')}
                        className={selectCls}
                      >
                        <option value="url">HTTP / SSE URL (Zero runtime)</option>
                        <option value="stdio">Local stdio command (npx / uvx)</option>
                      </select>
                    </div>
                    {mcpMode === 'url' ? (
                      <input
                        value={mcpUrl}
                        onChange={(e) => setMcpUrl(e.target.value)}
                        placeholder="https://example.com/mcp or http://127.0.0.1:3001/mcp"
                        className={inputCls}
                      />
                    ) : (
                      <div className="grid gap-2.5 sm:grid-cols-2">
                        <input
                          value={mcpCmd}
                          onChange={(e) => setMcpCmd(e.target.value)}
                          placeholder="Command (e.g. npx)"
                          className={inputCls}
                        />
                        <input
                          value={mcpArgs}
                          onChange={(e) => setMcpArgs(e.target.value)}
                          placeholder="Args (e.g. -y @modelcontextprotocol/server-fetch)"
                          className={inputCls}
                        />
                      </div>
                    )}
                    <button
                      type="button"
                      disabled={!mcpName.trim()}
                      onClick={async () => {
                        await onUpsertMCP(
                          mcpName.trim(),
                          mcpMode === 'url'
                            ? { url: mcpUrl.trim(), enabled: true }
                            : {
                                command: mcpCmd.trim(),
                                args: mcpArgs.trim().split(/\s+/).filter(Boolean),
                                enabled: true,
                              }
                        );
                        setMcpName('');
                        setMcpCmd('');
                        setMcpArgs('');
                        setMcpUrl('');
                      }}
                      className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 text-[13.5px] font-semibold text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-40"
                    >
                      <Plus className="h-4 w-4" />
                      <span>Save &amp; Connect</span>
                    </button>
                  </div>
                </div>
              </div>
            )}

            {/* ============================================================
                TAB: SKILLS
               ============================================================ */}
            {tab === 'skills' && (
              <div className="space-y-6">
                <div className="space-y-2.5">
                  {skills.map((sk) => (
                    <div
                      key={sk.name}
                      className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-3.5"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2 text-[13.5px] font-semibold">
                          <span className="font-mono text-[var(--accent-fg)]">{sk.command}</span>
                          <span className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-muted)]">
                            {sk.source}
                          </span>
                        </div>
                        <p className="mt-1 text-[13px] text-[var(--text-secondary)]">{sk.description}</p>
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          onUseSkill(sk.command + ' ');
                          onClose();
                        }}
                        className="h-8 shrink-0 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-3.5 text-[13px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                      >
                        Use
                      </button>
                    </div>
                  ))}
                </div>

                <div className="space-y-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-4">
                  <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">Create Custom SKILL.md</div>
                  <div className="grid gap-2.5 sm:grid-cols-2">
                    <input
                      value={skName}
                      onChange={(e) => setSkName(e.target.value)}
                      placeholder="Skill command (e.g. meeting-notes)"
                      className={inputCls}
                    />
                    <input
                      value={skDesc}
                      onChange={(e) => setSkDesc(e.target.value)}
                      placeholder="Short description"
                      className={inputCls}
                    />
                  </div>
                  <textarea
                    rows={4}
                    value={skBody}
                    onChange={(e) => setSkBody(e.target.value)}
                    placeholder="Step-by-step instructions Solusi should follow when this /skill is invoked…"
                    className={textareaCls}
                  />
                  <button
                    type="button"
                    disabled={!skName.trim() || !skBody.trim()}
                    onClick={async () => {
                      await onSaveSkill(skName, skDesc, skBody);
                      setSkName('');
                      setSkDesc('');
                      setSkBody('');
                    }}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 text-[13.5px] font-semibold text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-40"
                  >
                    <Plus className="h-4 w-4" />
                    <span>Save Skill</span>
                  </button>
                </div>
              </div>
            )}

            {/* ============================================================
                TAB: MEMORY
               ============================================================ */}
            {tab === 'memory' && (
              <div className="space-y-5">
                <div className="space-y-3 rounded-2xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 p-4">
                  <div className="flex flex-wrap items-center gap-3">
                    <select
                      value={memCat}
                      onChange={(e) => setMemCat(e.target.value)}
                      className="h-9 rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] px-3 text-[13px] font-medium text-[var(--text-primary)] outline-none focus:border-[var(--accent)] [&>option]:bg-[var(--bg-surface)] [&>option]:text-[var(--text-primary)]"
                    >
                      <option value="preference">Preference</option>
                      <option value="fact">Fact</option>
                      <option value="glossary">Glossary</option>
                      <option value="note">Note</option>
                    </select>
                    <label className="flex cursor-pointer items-center gap-2 text-[13px] text-[var(--text-secondary)]">
                      <input
                        type="checkbox"
                        checked={memGlobal}
                        onChange={(e) => setMemGlobal(e.target.checked)}
                        className="h-4 w-4 rounded accent-[var(--accent)]"
                      />
                      <span>Apply across all workspaces</span>
                    </label>
                  </div>
                  <textarea
                    rows={2}
                    value={memText}
                    onChange={(e) => setMemText(e.target.value)}
                    placeholder="e.g. Always write executive summaries in concise bullet points using British English."
                    className={textareaCls}
                  />
                  <button
                    type="button"
                    disabled={!memText.trim()}
                    onClick={async () => {
                      await onAddMemory(memCat, memText.trim(), memGlobal);
                      setMemText('');
                    }}
                    className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-[var(--accent)] px-4 text-[13.5px] font-semibold text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-40"
                  >
                    <Plus className="h-4 w-4" />
                    <span>Add Memory</span>
                  </button>
                </div>

                <div className="space-y-2.5">
                  {memories.length === 0 ? (
                    <p className="rounded-xl border border-dashed border-[var(--border-default)] py-8 text-center text-[13.5px] text-[var(--text-muted)]">
                      No saved memories yet.
                    </p>
                  ) : (
                    memories.map((m) => (
                      <div
                        key={m.id}
                        className="flex items-start justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-elevated)]/45 p-3.5 text-[13.5px]"
                      >
                        <div className="leading-relaxed">
                          <span className="mr-2 inline-block rounded-md bg-[var(--success-soft)] px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-[var(--success-fg)]">
                            {m.category}
                          </span>
                          {m.workspace_id === '' && (
                            <span className="mr-2 inline-block rounded-md bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent-fg)]">
                              Global
                            </span>
                          )}
                          <span className="text-[var(--text-primary)]">{m.content}</span>
                        </div>
                        <button
                          type="button"
                          onClick={() => onDeleteMemory(m.id)}
                          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)]"
                          title="Delete memory"
                          aria-label="Delete memory"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}
          </div>

          {/* Sticky Footer for Settings Save/Close (always visible without scrolling) */}
          {tab === 'settings' && (
            <div className="flex shrink-0 items-center justify-end gap-2.5 border-t border-[var(--border-subtle)] bg-[var(--bg-surface)] px-6 py-3.5">
              {savedToast && (
                <span className="mr-auto text-[13px] font-medium text-[var(--success-fg)]">Settings saved</span>
              )}
              <button
                type="button"
                onClick={onClose}
                className="h-9 rounded-xl border border-[var(--border-default)] px-4 text-[13.5px] font-medium text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                Close
              </button>
              <button
                type="button"
                disabled={savingSettings}
                onClick={async () => {
                  setSavingSettings(true);
                  try {
                    await onSaveSettings(localSettings);
                    setSavedToast(true);
                  } finally {
                    setSavingSettings(false);
                  }
                }}
                className="h-9 rounded-xl bg-[var(--accent)] px-5 text-[13.5px] font-semibold text-[var(--accent-on-solid)] hover:bg-[var(--accent-hover)] disabled:opacity-50"
              >
                {savingSettings ? 'Saving…' : 'Save Changes'}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  );
};
