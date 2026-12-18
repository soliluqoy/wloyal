export interface PluginFlags {
  documents: boolean;
  research: boolean;
  academic: boolean;
  data: boolean;
  memory: boolean;
  workspace: boolean;
  vault: boolean;
}

export interface ProviderConfig {
  mode: 'local' | 'cloud';
  cloud_url: string;
  cloud_api_key: string;
  cloud_model: string;
  embed_url: string;
  embed_model: string;
}

export interface SearchConfig {
  provider: 'duckduckgo' | 'brave' | 'tavily' | 'searxng';
  brave_key: string;
  tavily_key: string;
  searxng_url: string;
}

export interface Settings {
  offline_mode: boolean;
  default_thinking: boolean;
  theme: 'dark' | 'light' | 'system';
  ctx_size: number;
  max_tool_steps: number;
  temperature: number;
  presence_penalty: number;
  plugins: PluginFlags;
  provider: ProviderConfig;
  search: SearchConfig;
  active_workspace: string;
}

export interface Health {
  status: string;
  app: string;
  version: string;
  llama_ok: boolean;
  llama_status: string;
  llama_url: string;
  model_id?: string;
  model_label?: string;
  model_family?: string;
  offline_mode: boolean;
}

export interface LocalModelEntry {
  id: string;
  name: string;
  subtitle: string;
  size_label: string;
  filename: string;
  family: string;
  size_bytes: number;
  downloaded: boolean;
  partial_pct: number;
  active: boolean;
  path: string;
}

export interface LocalModelsState {
  active_id: string;
  active_label: string;
  active_family: string;
  active_path: string;
  selected_id: string;
  ctx_size: number;
  models: LocalModelEntry[];
}

export interface Workspace {
  id: string;
  name: string;
  folder_path: string;
  description: string;
  created_at: number;
  updated_at: number;
}

export interface Thread {
  id: string;
  workspace_id: string;
  title: string;
  pinned: boolean;
  active_leaf_id: string;
  created_at: number;
  updated_at: number;
}

export interface ToolCallRecord {
  id: string;
  name: string;
  arguments: string;
  result?: string;
  is_error?: boolean;
  status?: 'running' | 'done' | 'error';
}

export interface StepItem {
  title: string;
  status: 'pending' | 'in_progress' | 'done' | 'failed' | 'skipped';
}

export interface Attachment {
  name: string;
  path: string;
  size: number;
  type: string;
}

export interface Message {
  id: string;
  thread_id: string;
  parent_id: string;
  role: 'user' | 'assistant' | 'tool' | 'compaction';
  content: string;
  reasoning?: string;
  tool_calls?: ToolCallRecord[];
  steps?: StepItem[];
  attachments?: Attachment[];
  created_at: number;
  sibling_count?: number;
  sibling_index?: number;
}

export interface Artifact {
  id: string;
  thread_id: string;
  workspace_id: string;
  title: string;
  kind: 'markdown' | 'table' | 'html' | 'mermaid' | 'code';
  content: string;
  version: number;
  created_at: number;
  updated_at: number;
}

export interface ArtifactVersion {
  id: string;
  artifact_id: string;
  version: number;
  content: string;
  summary: string;
  created_at: number;
}

export interface MemoryItem {
  id: string;
  workspace_id: string;
  category: 'preference' | 'fact' | 'glossary' | 'note';
  content: string;
  created_at: number;
  updated_at: number;
}

export interface Approval {
  id: string;
  thread_id: string;
  tool_name: string;
  summary: string;
  payload: string;
  status: 'pending' | 'approved' | 'denied';
}

export interface VaultDoc {
  id: string;
  workspace_id: string;
  name: string;
  path: string;
  ext: string;
  size: number;
  mod_time: number;
  page_count: number;
  chunk_count: number;
  indexed_at: number;
}

export interface Skill {
  name: string;
  command: string;
  description: string;
  source: 'builtin' | 'user';
  body: string;
}

export interface MCPServerConfig {
  command?: string;
  args?: string[];
  env?: Record<string, string>;
  url?: string;
  headers?: Record<string, string>;
  enabled?: boolean;
}

export interface MCPServerStatus {
  name: string;
  config: MCPServerConfig;
  connected: boolean;
  tool_count: number;
  tools: string[];
  error?: string;
}

export interface SourcePreview {
  name: string;
  path: string;
  page: { number: number; heading: string; text: string };
  total_pages: number;
}

declare global {
  interface Window {
    solusiPickFolder?: () => Promise<string>;
    solusiOpenExternal?: (url: string) => Promise<void>;
    solusiGetLocalModels?: () => Promise<LocalModelsState | string>;
    solusiSelectLocalModel?: (id: string) => Promise<boolean>;
    solusiBrowseLocalModel?: () => Promise<boolean>;
  }
}
