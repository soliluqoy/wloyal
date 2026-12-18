import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  BarChart3,
  BookOpen,
  Brain,
  Check,
  ChevronDown,
  ChevronRight,
  FileText,
  FolderOpen,
  Globe,
  Layers,
  Loader2,
  Lock,
  MessageSquare,
  PanelLeft,
  PanelRight,
  Paperclip,
  Pencil,
  PenLine,
  Pin,
  Plug,
  Plus,
  RefreshCw,
  Scale,
  Search,
  Settings as SettingsIcon,
  Sparkles,
  Square,
  SquarePen,
  Trash2,
  Wrench,
  X,
  Zap,
} from 'lucide-react';
import { api } from './api';
import { ArtifactCanvas } from './components/ArtifactCanvas';
import { ModalDrawer, type ModalTab } from './components/Drawers';
import { ApprovalCard, MessageItem } from './components/MessageItem';
import type {
  Approval,
  Artifact,
  Attachment,
  Health,
  MCPServerStatus,
  MemoryItem,
  Message,
  Settings,
  Skill,
  SourcePreview,
  StepItem,
  Thread,
  ToolCallRecord,
  VaultDoc,
  Workspace,
} from './types';

const DEFAULT_SETTINGS: Settings = {
  offline_mode: false,
  default_thinking: false,
  theme: 'dark',
  ctx_size: 16384,
  max_tool_steps: 16,
  temperature: 0.7,
  presence_penalty: 1.5,
  plugins: {
    documents: true,
    research: true,
    academic: true,
    data: true,
    memory: true,
    workspace: true,
    vault: true,
  },
  provider: {
    mode: 'local',
    cloud_url: 'https://api.openai.com/v1',
    cloud_api_key: '',
    cloud_model: 'gpt-4o-mini',
    embed_url: '',
    embed_model: '',
  },
  search: { provider: 'duckduckgo', brave_key: '', tavily_key: '', searxng_url: '' },
  active_workspace: 'default',
};

const STARTERS = [
  {
    cmd: '/research',
    label: 'Deep Research',
    desc: 'Cited report from web & local docs',
    icon: Globe,
    tint: 'var(--info-fg)',
    prompt: '/research ',
  },
  {
    cmd: '/summarize',
    label: 'Summarize Docs',
    desc: 'Executive brief & page citations',
    icon: BookOpen,
    tint: 'var(--accent-fg)',
    prompt: '/summarize ',
  },
  {
    cmd: '/compare',
    label: 'Compare Files',
    desc: 'Side-by-side matrix & trade-offs',
    icon: Scale,
    tint: 'var(--violet-fg)',
    prompt: '/compare ',
  },
  {
    cmd: '/draft',
    label: 'Draft Document',
    desc: 'Memos, proposals & Word exports',
    icon: PenLine,
    tint: 'var(--success-fg)',
    prompt: '/draft ',
  },
  {
    cmd: '/analyze',
    label: 'Analyze Data',
    desc: 'Exact SQL & charts on CSV/Excel',
    icon: BarChart3,
    tint: 'var(--warning-fg)',
    prompt: '/analyze ',
  },
];

const TOOL_MODES: { id: 'auto' | 'chat' | 'all'; label: string; short: string; desc: string }[] = [
  { id: 'auto', label: 'Auto (Recommended)', short: 'Tools: Auto', desc: 'Attaches only relevant tools — fastest on CPU' },
  { id: 'chat', label: 'Off (Chat only)', short: 'Tools: Off', desc: 'Zero tools for fast direct conversation' },
  { id: 'all', label: 'All enabled plugins', short: 'Tools: All', desc: 'Loads every built-in plugin and MCP server' },
];

const SolusiMark: React.FC<{ size?: 'sm' | 'lg' }> = ({ size = 'sm' }) => {
  const dim = size === 'lg' ? 'h-11 w-11 rounded-2xl' : 'h-7 w-7 rounded-lg';
  const svgDim = size === 'lg' ? 'h-6 w-6' : 'h-4 w-4';
  return (
    <div
      className={`flex shrink-0 items-center justify-center bg-[var(--accent)] text-white shadow-sm ${dim}`}
      aria-hidden="true"
    >
      <svg viewBox="0 0 24 24" fill="none" className={svgDim}>
        <path
          d="M12 3L19.5 7.5V16.5L12 21L4.5 16.5V7.5L12 3Z"
          stroke="currentColor"
          strokeWidth="1.9"
          strokeLinejoin="round"
        />
        <path
          d="M12 7.2L15.8 12L12 16.8L8.2 12L12 7.2Z"
          fill="currentColor"
          fillOpacity="0.92"
        />
      </svg>
    </div>
  );
};

function groupThreads(threads: Thread[]): { label: string; items: Thread[] }[] {
  const pinned: Thread[] = [];
  const today: Thread[] = [];
  const week: Thread[] = [];
  const older: Thread[] = [];

  const startOfToday = new Date();
  startOfToday.setHours(0, 0, 0, 0);
  const todayMs = startOfToday.getTime();
  const weekMs = todayMs - 6 * 24 * 60 * 60 * 1000;

  for (const t of threads) {
    if (t.pinned) {
      pinned.push(t);
      continue;
    }
    const raw = t.updated_at || t.created_at || 0;
    const ms = raw > 0 && raw < 1e12 ? raw * 1000 : raw;
    if (ms >= todayMs) today.push(t);
    else if (ms >= weekMs) week.push(t);
    else older.push(t);
  }

  const groups: { label: string; items: Thread[] }[] = [];
  if (pinned.length) groups.push({ label: 'Pinned', items: pinned });
  if (today.length) groups.push({ label: 'Today', items: today });
  if (week.length) groups.push({ label: 'Previous 7 Days', items: week });
  if (older.length) groups.push({ label: 'Earlier', items: older });
  return groups;
}

function fileExtLabel(name: string, ext?: string): string {
  const raw = (ext || name.split('.').pop() || '').replace(/^\./, '').toUpperCase();
  return raw.slice(0, 4) || 'DOC';
}

function parentFolderHint(path: string): string {
  const parts = path.replace(/\\/g, '/').split('/').filter(Boolean);
  return parts.length >= 2 ? parts[parts.length - 2] : '';
}

export default function App() {
  const [health, setHealth] = useState<Health | null>(null);
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [activeWsId, setActiveWsId] = useState('default');
  const [threads, setThreads] = useState<Thread[]>([]);
  const [activeThreadId, setActiveThreadId] = useState<string | null>(null);
  const [threadSearch, setThreadSearch] = useState('');
  const [messages, setMessages] = useState<Message[]>([]);
  const [approvals, setApprovals] = useState<Approval[]>([]);
  const [artifacts, setArtifacts] = useState<Artifact[]>([]);
  const [activeArtifactId, setActiveArtifactId] = useState<string | null>(null);
  const [sourcePreview, setSourcePreview] = useState<SourcePreview | null>(null);
  const [vaultDocs, setVaultDocs] = useState<VaultDoc[]>([]);
  const [syncingVault, setSyncingVault] = useState(false);
  const [skills, setSkills] = useState<Skill[]>([]);
  const [mcpServers, setMcpServers] = useState<MCPServerStatus[]>([]);
  const [runtimes, setRuntimes] = useState<Record<string, boolean>>({});
  const [memories, setMemories] = useState<MemoryItem[]>([]);

  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [vaultOpen, setVaultOpen] = useState(true);
  const [canvasOpen, setCanvasOpen] = useState(false);
  const [canvasWidth, setCanvasWidth] = useState<number>(() => {
    try {
      const saved = Number(localStorage.getItem('solusi_canvas_width'));
      if (saved >= 360 && saved <= 900) return saved;
    } catch {}
    return 480;
  });
  const [resizingCanvas, setResizingCanvas] = useState(false);
  const [modal, setModal] = useState<ModalTab>(null);

  // Popover & inline-edit states
  const [wsMenuOpen, setWsMenuOpen] = useState(false);
  const [toolMenuOpen, setToolMenuOpen] = useState(false);
  const [confirmDeleteThreadId, setConfirmDeleteThreadId] = useState<string | null>(null);
  const [editingTitle, setEditingTitle] = useState(false);
  const [titleDraft, setTitleDraft] = useState('');

  // Composer state
  const [input, setInput] = useState('');
  const [thinking, setThinking] = useState(false);
  const [toolMode, setToolMode] = useState<'auto' | 'chat' | 'all'>('auto');
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  const [uploading, setUploading] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [streamingMsgId, setStreamingMsgId] = useState<string | null>(null);
  const [liveFocus, setLiveFocus] = useState('');
  const [forkParentId, setForkParentId] = useState<string | null>(null);
  const [errorBanner, setErrorBanner] = useState<string | null>(null);

  // Autocomplete active index & scroll state
  const [suggestIdx, setSuggestIdx] = useState(0);
  const [showScrollLatest, setShowScrollLatest] = useState(false);

  const abortRef = useRef<AbortController | null>(null);
  const scrollAreaRef = useRef<HTMLDivElement | null>(null);
  const nearBottomRef = useRef(true);
  const bottomRef = useRef<HTMLDivElement | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const wsMenuRef = useRef<HTMLDivElement | null>(null);
  const toolMenuRef = useRef<HTMLDivElement | null>(null);

  const activeWs = useMemo(
    () => workspaces.find((w) => w.id === activeWsId) || workspaces[0],
    [workspaces, activeWsId]
  );
  const activeThread = useMemo(
    () => threads.find((t) => t.id === activeThreadId) || null,
    [threads, activeThreadId]
  );
  const groupedThreads = useMemo(() => groupThreads(threads), [threads]);
  const duplicateVaultNames = useMemo(() => {
    const counts = new Map<string, number>();
    for (const d of vaultDocs) {
      counts.set(d.name, (counts.get(d.name) || 0) + 1);
    }
    return new Set(Array.from(counts.entries()).filter(([, c]) => c > 1).map(([n]) => n));
  }, [vaultDocs]);

  const openCanvasSafely = useCallback(() => {
    setCanvasOpen(true);
    if (window.innerWidth < 1160) {
      setSidebarOpen(false);
    }
  }, []);

  const toggleCanvasSafely = useCallback(() => {
    setCanvasOpen((prev) => {
      const next = !prev;
      if (next && window.innerWidth < 1160) {
        setSidebarOpen(false);
      }
      return next;
    });
  }, []);

  // Apply light / dark / system theme to <html>
  useEffect(() => {
    const root = document.documentElement;
    const mq = window.matchMedia('(prefers-color-scheme: dark)');
    const apply = () => {
      const dark = settings.theme === 'dark' || (settings.theme === 'system' && mq.matches);
      root.classList.toggle('dark', dark);
    };
    apply();
    mq.addEventListener('change', apply);
    return () => mq.removeEventListener('change', apply);
  }, [settings.theme]);

  // Initial bootstrap
  useEffect(() => {
    Promise.all([
      api.health(),
      api.getSettings(),
      api.listWorkspaces(),
      api.listSkills(),
      api.listMCP(),
      api.runtimes(),
    ])
      .then(([h, s, wsList, sk, mcp, rt]) => {
        setHealth(h);
        setSettings(s);
        setThinking(s.default_thinking);
        setWorkspaces(wsList);
        setActiveWsId(
          s.active_workspace && wsList.some((w) => w.id === s.active_workspace)
            ? s.active_workspace
            : wsList[0]?.id || 'default'
        );
        setSkills(sk);
        setMcpServers(mcp);
        setRuntimes(rt);
      })
      .catch((e) => setErrorBanner(String(e?.message || e)));

    const timer = setInterval(() => {
      api.health().then(setHealth).catch(() => {});
    }, 8000);
    return () => clearInterval(timer);
  }, []);

  // Load workspace threads, vault, memories
  useEffect(() => {
    if (!activeWsId) return;
    api.listThreads(activeWsId, threadSearch).then((list) => {
      setThreads(list);
      setActiveThreadId((prev) => (prev && list.some((t) => t.id === prev) ? prev : list[0]?.id || null));
    });
    api.listVault(activeWsId).then((r) => setVaultDocs(r.docs));
    api.listMemories(activeWsId).then(setMemories);
  }, [activeWsId, threadSearch]);

  // Load active thread messages & artifacts
  useEffect(() => {
    setEditingTitle(false);
    if (!activeThreadId) {
      setMessages([]);
      setApprovals([]);
      setArtifacts([]);
      setActiveArtifactId(null);
      return;
    }
    api.getMessages(activeThreadId).then((r) => {
      setMessages(r.messages);
      setApprovals(r.approvals || []);
      nearBottomRef.current = true;
    });
    api.listArtifacts(activeThreadId).then((list) => {
      setArtifacts(list);
      setActiveArtifactId(list.length > 0 ? list[0].id : null);
    });
  }, [activeThreadId]);

  // Smart auto-scroll: only scroll to bottom if user hasn't scrolled up to read earlier context
  useEffect(() => {
    if (nearBottomRef.current) {
      bottomRef.current?.scrollIntoView({ behavior: streamingMsgId ? 'auto' : 'smooth' });
    }
  }, [messages, streamingMsgId, approvals.length]);

  const handleStreamScroll = () => {
    const el = scrollAreaRef.current;
    if (!el) return;
    const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
    const near = dist < 96;
    nearBottomRef.current = near;
    setShowScrollLatest(!near && messages.length > 0);
  };

  // Auto-grow composer textarea smoothly up to 210px (also recalculates on pane resize)
  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = 'auto';
    const next = Math.min(210, Math.max(46, el.scrollHeight));
    el.style.height = `${next}px`;
  }, [input, messages.length, sidebarOpen, canvasOpen, canvasWidth]);

  // Keep canvas width within safe bounds when window resizes so <main> never clips
  useEffect(() => {
    const onResize = () => {
      if (!canvasOpen) return;
      const reserved = (sidebarOpen ? 272 : 0) + 420;
      const maxAllowed = Math.max(340, window.innerWidth - reserved);
      if (canvasWidth > maxAllowed) {
        setCanvasWidth(maxAllowed);
      }
    };
    onResize();
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, [canvasOpen, sidebarOpen, canvasWidth]);

  // Close popovers on click outside / Escape
  useEffect(() => {
    if (!wsMenuOpen && !toolMenuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (wsMenuOpen && wsMenuRef.current && !wsMenuRef.current.contains(e.target as Node)) {
        setWsMenuOpen(false);
      }
      if (toolMenuOpen && toolMenuRef.current && !toolMenuRef.current.contains(e.target as Node)) {
        setToolMenuOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setWsMenuOpen(false);
        setToolMenuOpen(false);
      }
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [wsMenuOpen, toolMenuOpen]);

  // Auto-clear thread delete confirmation
  useEffect(() => {
    if (!confirmDeleteThreadId) return;
    const t = setTimeout(() => setConfirmDeleteThreadId(null), 3500);
    return () => clearTimeout(t);
  }, [confirmDeleteThreadId]);

  // Drag-resize handler for Artifacts Canvas
  useEffect(() => {
    if (!resizingCanvas) return;
    const onMove = (e: MouseEvent) => {
      const maxW = Math.max(420, Math.floor(window.innerWidth * 0.62));
      const next = Math.min(maxW, Math.max(360, window.innerWidth - e.clientX));
      setCanvasWidth(next);
    };
    const onUp = () => {
      setResizingCanvas(false);
      try {
        localStorage.setItem('solusi_canvas_width', String(canvasWidth));
      } catch {}
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, [resizingCanvas, canvasWidth]);

  const saveSettings = useCallback(async (next: Settings) => {
    const saved = await api.updateSettings(next);
    setSettings(saved);
  }, []);

  const toggleOffline = useCallback(async () => {
    await saveSettings({ ...settings, offline_mode: !settings.offline_mode });
  }, [saveSettings, settings]);

  const handleNewThread = useCallback(async () => {
    const t = await api.createThread(activeWsId, 'New Conversation');
    setThreads((prev) => [t, ...prev]);
    setActiveThreadId(t.id);
    setMessages([]);
    setArtifacts([]);
    setSourcePreview(null);
    setCanvasOpen(false);
    setForkParentId(null);
    setTimeout(() => textareaRef.current?.focus(), 0);
  }, [activeWsId]);

  // Global keyboard shortcuts (Ctrl+N, Ctrl+B, Ctrl+., Ctrl+,, Ctrl+Shift+O)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (!mod) return;
      const key = e.key.toLowerCase();
      if (key === 'n' && !e.shiftKey) {
        e.preventDefault();
        handleNewThread();
      } else if (key === 'b' && !e.shiftKey) {
        e.preventDefault();
        setSidebarOpen((v) => !v);
      } else if (e.key === '.') {
        e.preventDefault();
        toggleCanvasSafely();
      } else if (e.key === ',') {
        e.preventDefault();
        setModal((m) => (m === 'settings' ? null : 'settings'));
      } else if (key === 'o' && e.shiftKey) {
        e.preventDefault();
        toggleOffline();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [handleNewThread, toggleOffline, toggleCanvasSafely]);

  const handleRenameThread = async () => {
    if (!activeThread) {
      setEditingTitle(false);
      return;
    }
    const clean = titleDraft.trim();
    setEditingTitle(false);
    if (!clean || clean === activeThread.title) return;
    try {
      const ut = await api.updateThread(activeThread.id, { title: clean });
      setThreads((prev) => prev.map((t) => (t.id === ut.id ? ut : t)));
    } catch (e: unknown) {
      setErrorBanner(e instanceof Error ? e.message : 'Rename failed');
    }
  };

  const handleUploadFiles = async (files: FileList | File[]) => {
    setUploading(true);
    try {
      for (const f of Array.from(files)) {
        const res = await api.uploadFile(activeWsId, f);
        setAttachments((prev) => [...prev, res.attachment]);
        if (res.doc) {
          setVaultDocs((prev) => [res.doc!, ...prev.filter((d) => d.id !== res.doc!.id)]);
        }
      }
    } catch (e: unknown) {
      setErrorBanner(e instanceof Error ? e.message : 'Upload failed');
    } finally {
      setUploading(false);
    }
  };

  const handleLinkFolder = async () => {
    if (!activeWs) return;
    let folder = '';
    if (window.solusiPickFolder) {
      folder = (await window.solusiPickFolder()) || '';
    } else {
      folder = window.prompt('Enter full path to folder to link with this workspace:', activeWs.folder_path || '') || '';
    }
    if (!folder.trim()) return;
    const updated = await api.updateWorkspace(activeWs.id, activeWs.name, folder.trim(), activeWs.description);
    setWorkspaces((prev) => prev.map((w) => (w.id === updated.id ? updated : w)));
    setSyncingVault(true);
    try {
      const res = await api.syncVault(activeWs.id);
      setVaultDocs(res.docs);
    } finally {
      setSyncingVault(false);
    }
  };

  const handleSyncVault = async () => {
    setSyncingVault(true);
    try {
      const res = await api.syncVault(activeWsId);
      setVaultDocs(res.docs);
    } finally {
      setSyncingVault(false);
    }
  };

  const handleCite = useCallback(
    async (name: string, page: number) => {
      try {
        const preview = await api.docPage(activeWsId, name, page);
        setSourcePreview(preview);
        openCanvasSafely();
      } catch (e: unknown) {
        setErrorBanner(e instanceof Error ? e.message : `Could not open ${name}`);
      }
    },
    [activeWsId, openCanvasSafely]
  );

  const handleSend = async (overrideText?: string) => {
    const text = (overrideText ?? input).trim();
    if ((!text && attachments.length === 0) || streamingMsgId) return;
    setErrorBanner(null);

    let tid = activeThreadId;
    if (!tid) {
      const t = await api.createThread(activeWsId, 'New Conversation');
      setThreads((prev) => [t, ...prev]);
      setActiveThreadId(t.id);
      tid = t.id;
    }

    const outgoingAttachments = [...attachments];
    const parentId = forkParentId ?? undefined;
    setInput('');
    setAttachments([]);
    setForkParentId(null);
    setLiveFocus('');
    nearBottomRef.current = true;

    const ac = new AbortController();
    abortRef.current = ac;

    try {
      await api.streamChat(
        {
          thread_id: tid,
          parent_id: parentId,
          content: text || 'Please inspect the attached files.',
          thinking,
          tool_mode: toolMode,
          attachments: outgoingAttachments,
        },
        (evType, data) => {
          if (evType === 'user_message') {
            const um = data as Message;
            setMessages((prev) => {
              if (parentId !== undefined) {
                const idx = prev.findIndex((m) => m.id === parentId);
                return [...(idx >= 0 ? prev.slice(0, idx + 1) : []), um];
              }
              return [...prev, um];
            });
          } else if (evType === 'thread_updated') {
            const ut = data as Thread;
            setThreads((prev) => prev.map((t) => (t.id === ut.id ? ut : t)));
          } else if (evType === 'assistant_start') {
            const am = data as Message;
            setStreamingMsgId(am.id);
            setMessages((prev) => [...prev, am]);
          } else if (evType === 'content_delta') {
            const { id, delta } = data as { id: string; delta: string };
            setMessages((prev) => prev.map((m) => (m.id === id ? { ...m, content: m.content + delta } : m)));
          } else if (evType === 'reasoning_delta') {
            const { id, delta } = data as { id: string; delta: string };
            setMessages((prev) =>
              prev.map((m) => (m.id === id ? { ...m, reasoning: (m.reasoning || '') + delta } : m))
            );
          } else if (evType === 'steps') {
            const steps = data as StepItem[];
            setMessages((prev) => {
              const last = prev[prev.length - 1];
              if (!last || last.role !== 'assistant') return prev;
              return [...prev.slice(0, -1), { ...last, steps }];
            });
          } else if (evType === 'focus') {
            setLiveFocus((data as { focus: string }).focus || '');
          } else if (evType === 'tool_start') {
            const { message_id, tool } = data as { message_id: string; tool: ToolCallRecord };
            setLiveFocus(`Running ${tool.name}…`);
            setMessages((prev) =>
              prev.map((m) => (m.id === message_id ? { ...m, tool_calls: [...(m.tool_calls || []), tool] } : m))
            );
          } else if (evType === 'tool_end') {
            const { message_id, tool } = data as { message_id: string; tool: ToolCallRecord };
            setLiveFocus('');
            setMessages((prev) =>
              prev.map((m) =>
                m.id === message_id
                  ? { ...m, tool_calls: (m.tool_calls || []).map((t) => (t.id === tool.id ? tool : t)) }
                  : m
              )
            );
          } else if (evType === 'artifact') {
            const art = data as Artifact;
            setArtifacts((prev) => [art, ...prev.filter((a) => a.id !== art.id)]);
            setActiveArtifactId(art.id);
            setSourcePreview(null);
            openCanvasSafely();
          } else if (evType === 'approval_request') {
            const ap = data as Approval;
            setApprovals((prev) => [...prev, ap]);
          } else if (evType === 'approval_resolved') {
            const { id } = data as { id: string };
            setApprovals((prev) => prev.filter((a) => a.id !== id));
          } else if (evType === 'error') {
            setErrorBanner((data as { message: string }).message);
          } else if (evType === 'done') {
            if (tid) {
              api.getMessages(tid).then((r) => {
                setMessages(r.messages);
                setApprovals(r.approvals || []);
              });
            }
          }
        },
        ac.signal
      );
    } catch (e: unknown) {
      if ((e as { name?: string })?.name !== 'AbortError') {
        setErrorBanner(e instanceof Error ? e.message : 'Request failed');
      }
    } finally {
      setStreamingMsgId(null);
      setLiveFocus('');
      abortRef.current = null;
    }
  };

  const handleStop = () => {
    abortRef.current?.abort();
    if (activeThreadId) api.stopChat(activeThreadId).catch(() => {});
  };

  // Slash command & @file autocomplete (with keyboard navigation)
  const slashSuggestions = useMemo(() => {
    const trimmed = input.trimStart();
    if (!trimmed.startsWith('/') || trimmed.includes(' ')) return [];
    const q = trimmed.toLowerCase();
    const all = [
      ...skills.map((s) => ({ cmd: s.command, desc: s.description })),
      { cmd: '/compact', desc: 'Summarize & compact conversation context to save memory' },
    ];
    return all.filter((x) => x.cmd.toLowerCase().startsWith(q));
  }, [input, skills]);

  const mentionSuggestions = useMemo(() => {
    const m = /(?:^|\s)@([^\s@]*)$/.exec(input);
    if (!m) return [];
    const q = m[1].toLowerCase();
    return vaultDocs.filter((d) => d.name.toLowerCase().includes(q)).slice(0, 6);
  }, [input, vaultDocs]);

  const activeSuggestCount = slashSuggestions.length || mentionSuggestions.length;
  useEffect(() => {
    setSuggestIdx(0);
  }, [activeSuggestCount, input]);

  const applySuggestion = (idx: number) => {
    if (slashSuggestions.length > 0) {
      const picked = slashSuggestions[idx];
      if (picked) {
        setInput(picked.cmd + ' ');
        textareaRef.current?.focus();
      }
    } else if (mentionSuggestions.length > 0) {
      const picked = mentionSuggestions[idx];
      if (picked) {
        setInput((prev) => prev.replace(/@[^\s@]*$/, `@${picked.name} `));
        textareaRef.current?.focus();
      }
    }
  };

  const activeToolMeta = TOOL_MODES.find((m) => m.id === toolMode) || TOOL_MODES[0];
  const isEmptyState = messages.length === 0;
  const canSend = Boolean(input.trim() || attachments.length > 0);

  // Reusable composer card rendered in Hero stage when empty, or docked at bottom when active
  const composerNode = (
    <div className="relative mx-auto w-full max-w-[740px]">
      {/* Floating Jump-to-Latest pill when scrolled up */}
      {!isEmptyState && showScrollLatest && (
        <div className="pointer-events-none absolute -top-12 left-1/2 z-10 -translate-x-1/2">
          <button
            type="button"
            onClick={() => {
              nearBottomRef.current = true;
              setShowScrollLatest(false);
              bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
            }}
            className="pointer-events-auto inline-flex h-8 items-center gap-1.5 rounded-full border border-[var(--border-default)] bg-[var(--bg-surface)] px-3.5 text-[12.5px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
            style={{ boxShadow: 'var(--shadow-popover)' }}
          >
            <ArrowDown className="h-3.5 w-3.5" />
            <span>Latest messages</span>
          </button>
        </div>
      )}

      {/* Keyboard-navigable /slash suggestions */}
      {slashSuggestions.length > 0 && (
        <div
          className="absolute bottom-full left-0 z-20 mb-2 w-full max-w-md overflow-hidden rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-1.5"
          style={{ boxShadow: 'var(--shadow-popover)' }}
          role="listbox"
        >
          {slashSuggestions.map((s, idx) => (
            <button
              key={s.cmd}
              type="button"
              onMouseEnter={() => setSuggestIdx(idx)}
              onClick={() => applySuggestion(idx)}
              className={`flex h-9 w-full items-center justify-between gap-3 rounded-xl px-3 text-left text-[13px] transition ${
                idx === suggestIdx ? 'bg-[var(--bg-hover)]' : 'hover:bg-[var(--bg-elevated)]'
              }`}
            >
              <span className="font-mono font-semibold text-[var(--accent-fg)]">{s.cmd}</span>
              <span className="truncate text-[12px] text-[var(--text-muted)]">{s.desc}</span>
            </button>
          ))}
        </div>
      )}

      {/* Keyboard-navigable @file mention suggestions */}
      {mentionSuggestions.length > 0 && (
        <div
          className="absolute bottom-full left-0 z-20 mb-2 w-full max-w-md overflow-hidden rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-1.5"
          style={{ boxShadow: 'var(--shadow-popover)' }}
          role="listbox"
        >
          {mentionSuggestions.map((d, idx) => (
            <button
              key={d.id}
              type="button"
              onMouseEnter={() => setSuggestIdx(idx)}
              onClick={() => applySuggestion(idx)}
              className={`flex h-9 w-full items-center gap-2.5 rounded-xl px-3 text-left text-[13px] transition ${
                idx === suggestIdx ? 'bg-[var(--bg-hover)]' : 'hover:bg-[var(--bg-elevated)]'
              }`}
            >
              <FileText className="h-4 w-4 shrink-0 text-[var(--accent-fg)]" />
              <span className="min-w-0 flex-1 truncate font-medium text-[var(--text-primary)]">{d.name}</span>
              <span className="text-[11.5px] text-[var(--text-muted)] tabular-nums">{d.page_count}p</span>
            </button>
          ))}
        </div>
      )}

      {/* Composer Surface */}
      <div
        className="rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-3 transition focus-within:border-[var(--accent-border)]"
        style={{ boxShadow: 'var(--shadow-composer)' }}
      >
        {forkParentId !== null && (
          <div className="mb-2.5 flex items-center justify-between gap-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3 py-1.5 text-[12.5px] font-medium text-[var(--accent-fg)]">
            <span>Branching conversation from selected turn</span>
            <button
              type="button"
              onClick={() => setForkParentId(null)}
              className="flex h-6 w-6 items-center justify-center rounded-md transition hover:bg-[var(--bg-hover)]"
              aria-label="Cancel branch"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        )}

        {attachments.length > 0 && (
          <div className="mb-2.5 flex flex-wrap gap-1.5">
            {attachments.map((a, i) => (
              <span
                key={i}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-elevated)] pl-2.5 pr-1 text-[12.5px] font-medium text-[var(--text-primary)]"
              >
                <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--accent-fg)]" />
                <span className="max-w-[200px] truncate">{a.name}</span>
                <button
                  type="button"
                  onClick={() => setAttachments((prev) => prev.filter((_, idx) => idx !== i))}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  aria-label={`Remove ${a.name}`}
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              </span>
            ))}
          </div>
        )}

        <textarea
          ref={textareaRef}
          rows={1}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => {
            if (activeSuggestCount > 0) {
              if (e.key === 'ArrowDown') {
                e.preventDefault();
                setSuggestIdx((i) => (i + 1) % activeSuggestCount);
                return;
              }
              if (e.key === 'ArrowUp') {
                e.preventDefault();
                setSuggestIdx((i) => (i - 1 + activeSuggestCount) % activeSuggestCount);
                return;
              }
              if (e.key === 'Tab' || (e.key === 'Enter' && !e.shiftKey)) {
                e.preventDefault();
                applySuggestion(suggestIdx);
                return;
              }
              if (e.key === 'Escape') {
                e.preventDefault();
                setInput((prev) => prev + ' ');
                return;
              }
            }
            if (e.key === 'Enter' && !e.shiftKey) {
              e.preventDefault();
              handleSend();
            }
          }}
          placeholder="Ask Solusi anything, type / for skills, @ to cite a file, or drop documents…"
          className="w-full resize-none bg-transparent px-1.5 py-1 text-[15px] leading-[1.55] text-[var(--text-primary)] outline-none placeholder:text-[var(--text-muted)]"
        />

        <div className="mt-2 flex items-center justify-between gap-2 border-t border-[var(--border-subtle)] pt-2">
          <div className="flex flex-wrap items-center gap-1">
            <button
              type="button"
              onClick={() => fileInputRef.current?.click()}
              disabled={uploading}
              className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] disabled:opacity-50"
              title="Attach & index documents (PDF, DOCX, XLSX, CSV…)"
            >
              {uploading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Paperclip className="h-4 w-4" />}
              <span>Attach</span>
            </button>

            <button
              type="button"
              onClick={() => setThinking(!thinking)}
              className={`inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[13px] font-medium transition ${
                thinking
                  ? 'border-[var(--violet-border)] bg-[var(--violet-soft)] text-[var(--violet-fg)]'
                  : 'border-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`}
              title="Toggle per-message Deep Thinking mode (slower, deeper reasoning)"
            >
              {thinking ? <Brain className="h-4 w-4" /> : <Zap className="h-4 w-4" />}
              <span>{thinking ? 'Deep Think' : 'Fast'}</span>
            </button>

            {/* Custom Tools Popover (replaces native OS <select>) */}
            <div ref={toolMenuRef} className="relative">
              <button
                type="button"
                onClick={() => setToolMenuOpen((v) => !v)}
                aria-expanded={toolMenuOpen}
                className={`inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[13px] font-medium transition ${
                  toolMode !== 'auto'
                    ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent-fg)]'
                    : 'border-transparent text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                }`}
                title="Choose how Solusi attaches tools"
              >
                <Wrench className="h-3.5 w-3.5" />
                <span>{activeToolMeta.short}</span>
                <ChevronDown className="h-3.5 w-3.5 opacity-60" />
              </button>

              {toolMenuOpen && (
                <div
                  className="absolute bottom-10 left-0 z-30 w-72 rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-1.5"
                  style={{ boxShadow: 'var(--shadow-popover)' }}
                >
                  {TOOL_MODES.map((m) => {
                    const selected = toolMode === m.id;
                    return (
                      <button
                        key={m.id}
                        type="button"
                        onClick={() => {
                          setToolMode(m.id);
                          setToolMenuOpen(false);
                        }}
                        className={`flex w-full items-start gap-2.5 rounded-xl px-3 py-2 text-left transition ${
                          selected ? 'bg-[var(--bg-elevated)]' : 'hover:bg-[var(--bg-hover)]'
                        }`}
                      >
                        <div className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center text-[var(--accent-fg)]">
                          {selected && <Check className="h-4 w-4" />}
                        </div>
                        <div className="min-w-0">
                          <div className="text-[13px] font-semibold text-[var(--text-primary)]">{m.label}</div>
                          <div className="mt-0.5 text-[12px] leading-snug text-[var(--text-muted)]">{m.desc}</div>
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2">
            {!streamingMsgId && canSend && (
              <span className="hidden text-[12px] text-[var(--text-faint)] sm:inline">Enter ↵</span>
            )}
            {streamingMsgId ? (
              <button
                type="button"
                onClick={handleStop}
                className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--danger-solid)] text-white transition hover:bg-[var(--danger-solid-hover)]"
                title="Stop generating"
                aria-label="Stop generating"
              >
                <Square className="h-3.5 w-3.5 fill-current" />
              </button>
            ) : (
              <button
                type="button"
                onClick={() => handleSend()}
                disabled={!canSend}
                className="flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--accent)] text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-35"
                title="Send message (Enter)"
                aria-label="Send message"
              >
                <ArrowUp className="h-4.5 w-4.5" />
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );

  return (
    <div
      className={`flex h-full w-full overflow-hidden bg-[var(--bg-canvas)] text-[var(--text-primary)] ${
        resizingCanvas ? 'select-none cursor-col-resize' : ''
      }`}
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragging(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        if (e.dataTransfer.files?.length) handleUploadFiles(e.dataTransfer.files);
      }}
    >
      {/* Hidden shared file picker */}
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files?.length) handleUploadFiles(e.target.files);
          e.target.value = '';
        }}
      />

      {/* Drag & drop overlay */}
      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-[var(--bg-overlay)] backdrop-blur-xs">
          <div
            className="rounded-2xl border-2 border-dashed border-[var(--accent)] bg-[var(--bg-surface)] px-12 py-9 text-center"
            style={{ boxShadow: 'var(--shadow-modal)' }}
          >
            <Paperclip className="mx-auto mb-3 h-9 w-9 text-[var(--accent-fg)]" />
            <div className="text-[16px] font-semibold text-[var(--text-primary)]">Drop files into Solusi</div>
            <div className="mt-1.5 text-[13px] text-[var(--text-muted)]">
              PDF, DOCX, XLSX, PPTX, CSV, EPUB, HTML, Markdown — indexed locally into your Vault
            </div>
          </div>
        </div>
      )}

      {/* ====================================================================
          LEFT SIDEBAR (272px, zero-distance top-left toggle, docked Vault)
         ==================================================================== */}
      {sidebarOpen && (
        <aside className="flex h-full w-[272px] shrink-0 flex-col border-r border-[var(--border-subtle)] bg-[var(--bg-sidebar)]">
          {/* Top Bar: fixed-coordinate Sidebar Toggle + Workspace Switcher Popover */}
          <div className="flex h-[52px] shrink-0 items-center gap-1.5 px-3">
            <button
              type="button"
              onClick={() => setSidebarOpen(false)}
              className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              title="Collapse sidebar (Ctrl+B)"
              aria-label="Collapse sidebar"
            >
              <PanelLeft className="h-4.5 w-4.5" />
            </button>

            <div ref={wsMenuRef} className="relative min-w-0 flex-1">
              <button
                type="button"
                onClick={() => setWsMenuOpen((v) => !v)}
                aria-expanded={wsMenuOpen}
                className="flex h-9 w-full items-center gap-2 rounded-xl px-2 text-left transition hover:bg-[var(--bg-hover)]"
                title="Switch or manage workspaces"
              >
                <SolusiMark size="sm" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-[13.5px] font-semibold leading-tight text-[var(--text-primary)]">
                    {activeWs?.name || 'Solusi'}
                  </div>
                </div>
                <ChevronDown className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
              </button>

              {wsMenuOpen && (
                <div
                  className="absolute left-0 top-11 z-40 w-64 rounded-2xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-1.5"
                  style={{ boxShadow: 'var(--shadow-popover)' }}
                >
                  <div className="px-2.5 py-1.5 text-[11.5px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Workspaces
                  </div>
                  <div className="max-h-52 space-y-0.5 overflow-auto">
                    {workspaces.map((w) => {
                      const selected = w.id === activeWsId;
                      return (
                        <button
                          key={w.id}
                          type="button"
                          onClick={() => {
                            setActiveWsId(w.id);
                            saveSettings({ ...settings, active_workspace: w.id });
                            setWsMenuOpen(false);
                          }}
                          className={`flex w-full items-center gap-2 rounded-xl px-2.5 py-2 text-left transition ${
                            selected ? 'bg-[var(--bg-elevated)]' : 'hover:bg-[var(--bg-hover)]'
                          }`}
                        >
                          <div className="min-w-0 flex-1">
                            <div className="truncate text-[13.5px] font-medium text-[var(--text-primary)]">{w.name}</div>
                            {w.folder_path && (
                              <div className="truncate text-[11.5px] text-[var(--text-muted)]">{w.folder_path}</div>
                            )}
                          </div>
                          {selected && <Check className="h-4 w-4 shrink-0 text-[var(--accent-fg)]" />}
                        </button>
                      );
                    })}
                  </div>
                  <div className="my-1.5 border-t border-[var(--border-subtle)]" />
                  <button
                    type="button"
                    onClick={() => {
                      setWsMenuOpen(false);
                      handleLinkFolder();
                    }}
                    className="flex h-9 w-full items-center gap-2.5 rounded-xl px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  >
                    <FolderOpen className="h-4 w-4 text-[var(--warning-fg)]" />
                    <span className="truncate">
                      {activeWs?.folder_path ? 'Change linked folder…' : 'Link local folder…'}
                    </span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setWsMenuOpen(false);
                      setModal('workspace');
                    }}
                    className="flex h-9 w-full items-center gap-2.5 rounded-xl px-2.5 text-[13px] font-medium text-[var(--accent-fg)] transition hover:bg-[var(--accent-soft)]"
                  >
                    <Plus className="h-4 w-4" />
                    <span>New workspace</span>
                  </button>
                </div>
              )}
            </div>
          </div>

          {/* Primary Action: Full-width New Conversation + Search */}
          <div className="space-y-2 px-3 pb-2.5 pt-1">
            <button
              type="button"
              onClick={handleNewThread}
              className="flex h-9 w-full items-center justify-between rounded-xl bg-[var(--accent)] px-3 text-[13.5px] font-semibold text-[var(--accent-on-solid)] shadow-xs transition hover:bg-[var(--accent-hover)]"
            >
              <span className="inline-flex items-center gap-2">
                <SquarePen className="h-4 w-4" />
                <span>New conversation</span>
              </span>
              <span className="rounded bg-white/15 px-1.5 py-0.5 text-[11px] font-medium text-white/90">Ctrl N</span>
            </button>

            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
              <input
                value={threadSearch}
                onChange={(e) => setThreadSearch(e.target.value)}
                placeholder="Search conversations…"
                className="h-9 w-full rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] pl-8 pr-8 text-[13px] text-[var(--text-primary)] outline-none transition placeholder:text-[var(--text-muted)] focus:border-[var(--accent)]"
              />
              {threadSearch && (
                <button
                  type="button"
                  onClick={() => setThreadSearch('')}
                  className="absolute right-1.5 top-1/2 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded-md text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  aria-label="Clear search"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          </div>

          {/* Dedicated Scrollable Thread List (Grouped by Pinned & Recency) */}
          <div className="min-h-0 flex-1 overflow-auto px-2.5 pb-2">
            {threads.length === 0 ? (
              <div className="px-3 py-8 text-center text-[13px] text-[var(--text-muted)]">
                {threadSearch ? 'No matching conversations' : 'No conversations yet'}
              </div>
            ) : (
              <div className="space-y-4">
                {groupedThreads.map((grp) => (
                  <div key={grp.label}>
                    <div className="mb-1 px-2.5 text-[11.5px] font-semibold uppercase tracking-wider text-[var(--text-faint)]">
                      {grp.label}
                    </div>
                    <div className="space-y-0.5">
                      {grp.items.map((t) => {
                        const isSel = t.id === activeThreadId;
                        const confirming = confirmDeleteThreadId === t.id;
                        return (
                          <div
                            key={t.id}
                            onClick={() => setActiveThreadId(t.id)}
                            className={`group relative flex min-h-[36px] cursor-pointer items-center gap-2 rounded-xl px-2.5 py-1.5 text-[13.5px] transition ${
                              isSel
                                ? 'bg-[var(--bg-active)] font-medium text-[var(--text-primary)]'
                                : 'text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
                            }`}
                          >
                            {t.pinned ? (
                              <Pin className="h-3.5 w-3.5 shrink-0 text-[var(--warning-fg)]" />
                            ) : (
                              <MessageSquare className="h-3.5 w-3.5 shrink-0 opacity-55" />
                            )}
                            <span className="min-w-0 flex-1 truncate">{t.title}</span>

                            {confirming ? (
                              <button
                                type="button"
                                onClick={async (e) => {
                                  e.stopPropagation();
                                  await api.deleteThread(t.id);
                                  setConfirmDeleteThreadId(null);
                                  setThreads((prev) => prev.filter((x) => x.id !== t.id));
                                  if (activeThreadId === t.id) setActiveThreadId(null);
                                }}
                                className="shrink-0 rounded-md border border-[var(--danger-border)] bg-[var(--danger-soft)] px-2 py-0.5 text-[11.5px] font-semibold text-[var(--danger-fg)]"
                              >
                                Delete?
                              </button>
                            ) : (
                              <div className="hidden shrink-0 items-center gap-0.5 group-hover:flex group-focus-within:flex">
                                <button
                                  type="button"
                                  onClick={async (e) => {
                                    e.stopPropagation();
                                    const ut = await api.updateThread(t.id, { pinned: !t.pinned });
                                    setThreads((prev) => prev.map((x) => (x.id === ut.id ? ut : x)));
                                  }}
                                  className={`flex h-7 w-7 items-center justify-center rounded-lg transition hover:bg-[var(--bg-surface)] ${
                                    t.pinned ? 'text-[var(--warning-fg)]' : 'text-[var(--text-muted)]'
                                  }`}
                                  title={t.pinned ? 'Unpin' : 'Pin conversation'}
                                  aria-label={t.pinned ? 'Unpin' : 'Pin conversation'}
                                >
                                  <Pin className="h-3.5 w-3.5" />
                                </button>
                                <button
                                  type="button"
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    setConfirmDeleteThreadId(t.id);
                                  }}
                                  className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)]"
                                  title="Delete conversation"
                                  aria-label="Delete conversation"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                </button>
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Docked Collapsible Knowledge Vault (Always visible, never buried!) */}
          <div className="shrink-0 border-t border-[var(--border-subtle)] bg-[var(--bg-sidebar)] px-2.5 py-2">
            <div className="flex items-center justify-between gap-1 px-1">
              <button
                type="button"
                onClick={() => setVaultOpen((v) => !v)}
                className="flex h-7 min-w-0 flex-1 items-center gap-1.5 rounded-lg px-1 text-left text-[12px] font-semibold uppercase tracking-wider text-[var(--text-muted)] transition hover:text-[var(--text-primary)]"
              >
                {vaultOpen ? (
                  <ChevronDown className="h-3.5 w-3.5 shrink-0" />
                ) : (
                  <ChevronRight className="h-3.5 w-3.5 shrink-0" />
                )}
                <span className="truncate">Knowledge Vault</span>
                <span className="rounded-full bg-[var(--bg-elevated)] px-1.5 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] tabular-nums">
                  {vaultDocs.length}
                </span>
              </button>
              <div className="flex shrink-0 items-center gap-0.5">
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  title="Upload files to Vault"
                  aria-label="Upload files to Vault"
                  className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                >
                  <Plus className="h-4 w-4" />
                </button>
                <button
                  type="button"
                  onClick={handleSyncVault}
                  title="Re-index linked workspace folder"
                  aria-label="Re-index linked workspace folder"
                  className="flex h-7 w-7 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${syncingVault ? 'animate-spin text-[var(--accent-fg)]' : ''}`} />
                </button>
              </div>
            </div>

            {vaultOpen && (
              <div className="mt-1.5 space-y-1">
                <button
                  type="button"
                  onClick={handleLinkFolder}
                  className="flex h-7 w-full items-center gap-1.5 rounded-lg px-2 text-left text-[12px] text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  title={activeWs?.folder_path || 'Link a local Windows folder to index & organize'}
                >
                  <FolderOpen className="h-3.5 w-3.5 shrink-0 text-[var(--warning-fg)]" />
                  <span className="truncate">
                    {activeWs?.folder_path ? activeWs.folder_path : 'Link local folder…'}
                  </span>
                </button>

                <div className="max-h-36 space-y-0.5 overflow-auto">
                  {vaultDocs.length === 0 ? (
                    <p className="px-2 py-1.5 text-[12px] text-[var(--text-faint)]">
                      Drop PDF, Word, Excel, or CSV files anywhere to index.
                    </p>
                  ) : (
                    vaultDocs.map((d) => {
                      const folderHint = duplicateVaultNames.has(d.name) ? parentFolderHint(d.path) : '';
                      return (
                        <div
                          key={d.id}
                          onClick={() => handleCite(d.name, 1)}
                          className="group flex min-h-[30px] cursor-pointer items-center gap-2 rounded-lg px-2 py-1 text-[12.5px] text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                          title={`${d.path || d.name} (${d.page_count} pages)`}
                        >
                          <span className="shrink-0 rounded bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-semibold text-[var(--accent-fg)]">
                            {fileExtLabel(d.name, d.ext)}
                          </span>
                          <span className="min-w-0 flex-1 truncate">
                            {d.name}
                            {folderHint && (
                              <span className="ml-1.5 text-[11px] text-[var(--text-faint)]">{folderHint}/</span>
                            )}
                          </span>
                          <button
                            type="button"
                            onClick={async (e) => {
                              e.stopPropagation();
                              await api.deleteVaultDoc(d.id);
                              setVaultDocs((prev) => prev.filter((x) => x.id !== d.id));
                            }}
                            className="hidden h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)] group-hover:flex"
                            title="Remove from Vault"
                            aria-label={`Remove ${d.name}`}
                          >
                            <X className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      );
                    })
                  )}
                </div>
              </div>
            )}
          </div>

          {/* Bottom Utility Hub */}
          <div className="grid shrink-0 grid-cols-2 gap-1 border-t border-[var(--border-subtle)] p-2">
            <button
              type="button"
              onClick={() => setModal('plugins')}
              className="flex h-9 items-center gap-2 rounded-xl px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <Plug className="h-4 w-4 shrink-0 text-[var(--accent-fg)]" />
              <span className="truncate">Plugins</span>
            </button>
            <button
              type="button"
              onClick={() => setModal('skills')}
              className="flex h-9 items-center gap-2 rounded-xl px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <Sparkles className="h-4 w-4 shrink-0 text-[var(--violet-fg)]" />
              <span className="truncate">Skills</span>
            </button>
            <button
              type="button"
              onClick={() => setModal('memory')}
              className="flex h-9 items-center gap-2 rounded-xl px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
            >
              <Brain className="h-4 w-4 shrink-0 text-[var(--success-fg)]" />
              <span className="truncate">Memory</span>
            </button>
            <button
              type="button"
              onClick={() => setModal('settings')}
              className="flex h-9 items-center gap-2 rounded-xl px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              title="Settings (Ctrl+,)"
            >
              <SettingsIcon className="h-4 w-4 shrink-0 text-[var(--info-fg)]" />
              <span className="truncate">Settings</span>
            </button>
          </div>
        </aside>
      )}

      {/* ====================================================================
          CENTER WORKSPACE PANE (@container prevents header clipping in split view)
         ==================================================================== */}
      <main className="@container flex min-w-0 flex-1 flex-col overflow-hidden">
        {/* Clean 52px Top Bar */}
        <header className="flex h-[52px] shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-3">
          <div className="flex min-w-0 items-center gap-1.5">
            {!sidebarOpen && (
              <>
                <button
                  type="button"
                  onClick={() => setSidebarOpen(true)}
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  title="Expand sidebar (Ctrl+B)"
                  aria-label="Expand sidebar"
                >
                  <PanelLeft className="h-4.5 w-4.5" />
                </button>
                <button
                  type="button"
                  onClick={handleNewThread}
                  className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                  title="New conversation (Ctrl+N)"
                  aria-label="New conversation"
                >
                  <SquarePen className="h-4 w-4" />
                </button>
                <div className="mx-1 h-4 w-px bg-[var(--border-subtle)]" />
              </>
            )}

            {/* Inline Editable Thread Title */}
            {editingTitle && activeThread ? (
              <input
                autoFocus
                value={titleDraft}
                onChange={(e) => setTitleDraft(e.target.value)}
                onBlur={handleRenameThread}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') handleRenameThread();
                  else if (e.key === 'Escape') setEditingTitle(false);
                }}
                className="h-8 w-64 max-w-full rounded-lg border border-[var(--accent)] bg-[var(--bg-surface)] px-2.5 text-[14px] font-semibold text-[var(--text-primary)] outline-none"
              />
            ) : activeThread ? (
              <button
                type="button"
                onClick={() => {
                  setTitleDraft(activeThread.title);
                  setEditingTitle(true);
                }}
                className="group flex h-8 min-w-0 items-center gap-1.5 rounded-lg px-2 text-left transition hover:bg-[var(--bg-hover)]"
                title="Click to rename conversation"
              >
                <span className="truncate text-[14.5px] font-semibold tracking-tight text-[var(--text-primary)]">
                  {activeThread.title}
                </span>
                <Pencil className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] opacity-0 transition group-hover:opacity-100" />
              </button>
            ) : (
              <span className="truncate px-2 text-[14.5px] font-semibold tracking-tight text-[var(--text-primary)]">
                {activeWs?.name || 'Solusi'}
              </span>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-1.5">
            {/* Clickable Engine / Model status pill -> opens Settings */}
            <button
              type="button"
              onClick={() => setModal('settings')}
              className="hidden h-8 items-center gap-2 rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3 text-[12.5px] font-medium text-[var(--text-secondary)] transition hover:border-[var(--border-default)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)] @[540px]:inline-flex"
              title="Configure AI provider & model settings"
            >
              <span
                className={`h-2 w-2 shrink-0 rounded-full ${
                  settings.provider.mode === 'cloud'
                    ? 'bg-[var(--info-dot)]'
                    : health?.llama_ok
                      ? 'bg-[var(--success-dot)]'
                      : 'animate-pulse bg-[var(--warning-dot)]'
                }`}
              />
              <span className="max-w-[200px] truncate">
                {settings.provider.mode === 'cloud'
                  ? settings.provider.cloud_model || 'Cloud API'
                  : health?.llama_ok
                    ? `${health.model_label || 'Loyal 6GB'} · Local`
                    : 'Local engine starting…'}
              </span>
            </button>

            {/* 1-click Offline Privacy Lock */}
            <button
              type="button"
              onClick={toggleOffline}
              className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-2.5 text-[12.5px] font-medium transition @[420px]:px-3 ${
                settings.offline_mode
                  ? 'border-[var(--warning-border)] bg-[var(--warning-soft)] text-[var(--warning-fg)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:border-[var(--border-default)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`}
              title={
                settings.offline_mode
                  ? 'Strict Offline Lock ON — click to enable Web Research (Ctrl+Shift+O)'
                  : 'Web Research enabled — click to lock strictly offline (Ctrl+Shift+O)'
              }
            >
              {settings.offline_mode ? (
                <Lock className="h-3.5 w-3.5 shrink-0" />
              ) : (
                <Globe className="h-3.5 w-3.5 shrink-0 text-[var(--success-fg)]" />
              )}
              <span className="hidden @[380px]:inline">
                {settings.offline_mode ? 'Offline Lock' : 'Web On'}
              </span>
            </button>

            {/* Artifacts Canvas toggle */}
            <button
              type="button"
              onClick={toggleCanvasSafely}
              className={`inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-[13px] font-medium transition ${
                canvasOpen
                  ? 'border-[var(--accent-border)] bg-[var(--accent-soft)] text-[var(--accent-fg)]'
                  : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]'
              }`}
              title="Toggle Artifacts Canvas (Ctrl+.)"
            >
              <PanelRight className="h-4 w-4 shrink-0" />
              <span className="hidden @[440px]:inline">Canvas</span>
              {artifacts.length > 0 && (
                <span className="rounded-full bg-[var(--accent)] px-1.5 py-0.5 text-[11px] font-semibold leading-none text-white tabular-nums">
                  {artifacts.length}
                </span>
              )}
            </button>
          </div>
        </header>

        {/* Semantic Error Banner */}
        {errorBanner && (
          <div className="flex items-center justify-between gap-3 border-b border-[var(--danger-border)] bg-[var(--danger-soft)] px-4 py-2.5 text-[13px] font-medium text-[var(--danger-fg)]">
            <span className="truncate">{errorBanner}</span>
            <button
              type="button"
              onClick={() => setErrorBanner(null)}
              className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg transition hover:bg-[var(--bg-hover)]"
              aria-label="Dismiss error"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        )}

        {/* ==================================================================
            EMPTY HERO STAGE (Composer + Starters centered together = 0 travel!)
           ================================================================== */}
        {isEmptyState ? (
          <div className="flex min-h-0 flex-1 flex-col items-center justify-center overflow-auto px-5 py-8">
            <div className="flex w-full max-w-[740px] flex-col items-center">
              <div className="mb-4">
                <SolusiMark size="lg" />
              </div>
              <h1 className="text-center text-[26px] font-semibold tracking-[-0.025em] text-[var(--text-primary)] sm:text-[28px]">
                What would you like to work on?
              </h1>
              <p className="mt-2 max-w-lg text-center text-[14px] leading-relaxed text-[var(--text-muted)]">
                Private desktop workspace powered by{' '}
                {settings.provider.mode === 'cloud'
                  ? settings.provider.cloud_model || 'Cloud API'
                  : health?.model_label || 'Loyal 6GB'}{' '}
                — read documents with citations, run exact SQL on spreadsheets, draft deliverables, and connect MCP
                tools.
              </p>

              {/* Unified Hero Composer right under greeting */}
              <div className="mt-7 w-full">{composerNode}</div>

              {/* Quick Starter Workflows right beneath the composer */}
              <div className="mt-5 grid w-full gap-2.5 sm:grid-cols-3">
                {STARTERS.map((st) => {
                  const Icon = st.icon;
                  return (
                    <button
                      key={st.cmd}
                      type="button"
                      onClick={() => {
                        setInput(st.prompt);
                        textareaRef.current?.focus();
                      }}
                      className="group flex flex-col items-start rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5 text-left transition hover:border-[var(--border-strong)] hover:bg-[var(--bg-elevated)]"
                    >
                      <div className="mb-2 flex w-full items-center justify-between">
                        <span style={{ color: st.tint }}>
                          <Icon className="h-4.5 w-4.5" />
                        </span>
                        <span className="font-mono text-[11px] text-[var(--text-faint)] opacity-0 transition group-hover:opacity-100">
                          {st.cmd}
                        </span>
                      </div>
                      <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">{st.label}</div>
                      <div className="mt-0.5 text-[12.5px] leading-snug text-[var(--text-muted)]">{st.desc}</div>
                    </button>
                  );
                })}
                <button
                  type="button"
                  onClick={() => fileInputRef.current?.click()}
                  className="group flex flex-col items-start rounded-xl border border-dashed border-[var(--border-default)] bg-[var(--bg-surface)]/60 p-3.5 text-left transition hover:border-[var(--accent-border)] hover:bg-[var(--bg-elevated)]"
                >
                  <div className="mb-2 text-[var(--danger-fg)]">
                    <Layers className="h-4.5 w-4.5" />
                  </div>
                  <div className="text-[13.5px] font-semibold text-[var(--text-primary)]">Add Documents</div>
                  <div className="mt-0.5 text-[12.5px] leading-snug text-[var(--text-muted)]">
                    PDF, DOCX, XLSX, PPTX, CSV
                  </div>
                </button>
              </div>
            </div>
          </div>
        ) : (
          /* ==================================================================
             ACTIVE CONVERSATION STREAM + DOCKED COMPOSER
             ================================================================== */
          <>
            <div
              ref={scrollAreaRef}
              onScroll={handleStreamScroll}
              className="min-h-0 flex-1 overflow-auto px-5 py-7"
            >
              <div className="mx-auto flex w-full max-w-[740px] flex-col gap-6">
                {messages.map((m, idx) => (
                  <MessageItem
                    key={m.id}
                    message={m}
                    isStreaming={m.id === streamingMsgId}
                    isLast={idx === messages.length - 1}
                    liveFocus={m.id === streamingMsgId ? liveFocus : ''}
                    onCite={handleCite}
                    onSwitchBranch={async (mid, delta) => {
                      if (!activeThreadId) return;
                      const r = await api.switchBranch(activeThreadId, mid, delta);
                      setMessages(r.messages);
                    }}
                    onFork={(parentId, initialText) => {
                      setForkParentId(parentId);
                      setInput(initialText);
                      textareaRef.current?.focus();
                    }}
                  />
                ))}

                {approvals.map((ap) => (
                  <ApprovalCard
                    key={ap.id}
                    approval={ap}
                    onDecide={async (id, approved) => {
                      await api.decideApproval(id, approved);
                      setApprovals((prev) => prev.filter((a) => a.id !== id));
                    }}
                  />
                ))}
                <div ref={bottomRef} className="h-2" />
              </div>
            </div>

            <div className="shrink-0 bg-gradient-to-t from-[var(--bg-canvas)] via-[var(--bg-canvas)] to-transparent px-5 pb-4 pt-2">
              {composerNode}
            </div>
          </>
        )}
      </main>

      {/* ====================================================================
          RESIZABLE RIGHT ARTIFACTS CANVAS
         ==================================================================== */}
      {canvasOpen && (
        <div
          className="relative flex h-full shrink-0"
          style={{ width: `${canvasWidth}px`, maxWidth: '58vw', minWidth: '340px' }}
        >
          {/* Left drag-resize handle */}
          <div
            onMouseDown={(e) => {
              e.preventDefault();
              setResizingCanvas(true);
            }}
            className="group absolute -left-1 top-0 z-20 flex h-full w-2.5 cursor-col-resize items-center justify-center"
            title="Drag to resize canvas"
          >
            <div className="h-full w-0.5 bg-transparent transition group-hover:bg-[var(--accent)]" />
          </div>
          <div className={`h-full w-full ${resizingCanvas ? 'pointer-events-none' : ''}`}>
            <ArtifactCanvas
              artifacts={artifacts}
              activeId={activeArtifactId}
              onSelect={setActiveArtifactId}
              onUpdated={(a) => setArtifacts((prev) => prev.map((x) => (x.id === a.id ? a : x)))}
              onDeleted={(id) => {
                setArtifacts((prev) => {
                  const next = prev.filter((x) => x.id !== id);
                  if (activeArtifactId === id) setActiveArtifactId(next[0]?.id || null);
                  return next;
                });
              }}
              onClose={() => setCanvasOpen(false)}
              sourcePreview={sourcePreview}
              onCloseSource={() => setSourcePreview(null)}
              onSourcePage={handleCite}
              onCite={handleCite}
            />
          </div>
        </div>
      )}

      {/* ====================================================================
          UNIFIED PREFERENCES HUB & WORKSPACE DIALOG
         ==================================================================== */}
      <ModalDrawer
        tab={modal}
        onSelectTab={setModal}
        onClose={() => setModal(null)}
        settings={settings}
        health={health}
        onSaveSettings={saveSettings}
        mcpServers={mcpServers}
        runtimes={runtimes}
        onUpsertMCP={async (name, cfg) => setMcpServers(await api.upsertMCP(name, cfg))}
        onDeleteMCP={async (name) => setMcpServers(await api.deleteMCP(name))}
        onReloadMCP={async () => setMcpServers(await api.reloadMCP())}
        skills={skills}
        onSaveSkill={async (name, desc, body) => setSkills(await api.saveSkill(name, desc, body))}
        onUseSkill={(cmd) => {
          setInput(cmd);
          textareaRef.current?.focus();
        }}
        memories={memories}
        onAddMemory={async (cat, content, global) => {
          await api.createMemory(global ? '' : activeWsId, cat, content);
          setMemories(await api.listMemories(activeWsId));
        }}
        onDeleteMemory={async (id) => {
          await api.deleteMemory(id);
          setMemories((prev) => prev.filter((m) => m.id !== id));
        }}
        onCreateWorkspace={async (name, folder) => {
          const ws = await api.createWorkspace(name, folder);
          setWorkspaces((prev) => [...prev, ws]);
          setActiveWsId(ws.id);
          await saveSettings({ ...settings, active_workspace: ws.id });
        }}
      />
    </div>
  );
}
