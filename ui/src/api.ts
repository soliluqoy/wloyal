import type {
  Approval,
  Artifact,
  ArtifactVersion,
  Attachment,
  Health,
  MCPServerConfig,
  MCPServerStatus,
  MemoryItem,
  Message,
  Settings,
  Skill,
  SourcePreview,
  Thread,
  VaultDoc,
  Workspace,
} from './types';

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const j = await res.json();
      if (j?.error) msg = j.error;
    } catch {}
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  headers: { 'Content-Type': 'application/json' },
  body: body !== undefined ? JSON.stringify(body) : undefined,
});

export const api = {
  health: () => req<Health>('/api/health'),
  runtimes: () => req<Record<string, boolean>>('/api/runtimes'),
  getSettings: () => req<Settings>('/api/settings'),
  updateSettings: (s: Settings) => req<Settings>('/api/settings', json('PUT', s)),

  listWorkspaces: () => req<Workspace[]>('/api/workspaces'),
  createWorkspace: (name: string, folder_path: string, description = '') =>
    req<Workspace>('/api/workspaces', json('POST', { name, folder_path, description })),
  updateWorkspace: (id: string, name: string, folder_path: string, description = '') =>
    req<Workspace>(`/api/workspaces/${id}`, json('PUT', { name, folder_path, description })),
  deleteWorkspace: (id: string) => req<{ ok: boolean }>(`/api/workspaces/${id}`, { method: 'DELETE' }),

  listThreads: (workspaceId: string, q = '') =>
    req<Thread[]>(`/api/threads?workspace_id=${encodeURIComponent(workspaceId)}&q=${encodeURIComponent(q)}`),
  createThread: (workspaceId: string, title = 'New Conversation') =>
    req<Thread>('/api/threads', json('POST', { workspace_id: workspaceId, title })),
  updateThread: (id: string, patch: { title?: string; pinned?: boolean }) =>
    req<Thread>(`/api/threads/${id}`, json('PATCH', patch)),
  deleteThread: (id: string) => req<{ ok: boolean }>(`/api/threads/${id}`, { method: 'DELETE' }),
  getMessages: (threadId: string) =>
    req<{ messages: Message[]; approvals: Approval[] }>(`/api/threads/${threadId}/messages`),
  switchBranch: (threadId: string, messageId: string, delta: number) =>
    req<{ messages: Message[] }>(`/api/threads/${threadId}/branch`, json('POST', { message_id: messageId, delta })),

  stopChat: (threadId: string) => req<{ ok: boolean }>(`/api/chat/stop/${threadId}`, { method: 'POST' }),
  decideApproval: (id: string, approved: boolean) =>
    req<{ ok: boolean }>(`/api/approvals/${id}`, json('POST', { approved })),

  listArtifacts: (threadId: string) => req<Artifact[]>(`/api/artifacts?thread_id=${encodeURIComponent(threadId)}`),
  updateArtifact: (id: string, title: string, content: string, summary = 'Edited in canvas') =>
    req<Artifact>(`/api/artifacts/${id}`, json('PUT', { title, content, summary })),
  deleteArtifact: (id: string) => req<{ ok: boolean }>(`/api/artifacts/${id}`, { method: 'DELETE' }),
  listArtifactVersions: (id: string) => req<ArtifactVersion[]>(`/api/artifacts/${id}/versions`),
  exportArtifactUrl: (id: string, format: 'docx' | 'xlsx' | 'md' | 'html' | 'csv') =>
    `/api/artifacts/${id}/export?format=${format}`,

  listVault: (workspaceId: string) => req<{ docs: VaultDoc[]; indexing: boolean }>(`/api/vault/${workspaceId}`),
  syncVault: (workspaceId: string) =>
    req<{ indexed: number; docs: VaultDoc[] }>(`/api/vault/${workspaceId}/sync`, { method: 'POST' }),
  deleteVaultDoc: (id: string) => req<{ ok: boolean }>(`/api/vault/doc/${id}`, { method: 'DELETE' }),
  uploadFile: async (workspaceId: string, file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return req<{ attachment: Attachment; doc: VaultDoc | null }>(`/api/vault/${workspaceId}/upload`, {
      method: 'POST',
      body: fd,
    });
  },
  docPage: (workspaceId: string, name: string, page: number) =>
    req<SourcePreview>(
      `/api/docs/page?workspace_id=${encodeURIComponent(workspaceId)}&name=${encodeURIComponent(name)}&page=${page}`
    ),

  listMemories: (workspaceId: string) => req<MemoryItem[]>(`/api/memories?workspace_id=${encodeURIComponent(workspaceId)}`),
  createMemory: (workspace_id: string, category: string, content: string) =>
    req<MemoryItem>('/api/memories', json('POST', { workspace_id, category, content })),
  deleteMemory: (id: string) => req<{ ok: boolean }>(`/api/memories/${id}`, { method: 'DELETE' }),

  listSkills: () => req<Skill[]>('/api/skills'),
  saveSkill: (name: string, description: string, body: string) =>
    req<Skill[]>('/api/skills', json('POST', { name, description, body })),

  listMCP: () => req<MCPServerStatus[]>('/api/mcp'),
  upsertMCP: (name: string, cfg: MCPServerConfig) =>
    req<MCPServerStatus[]>(`/api/mcp/${encodeURIComponent(name)}`, json('POST', cfg)),
  deleteMCP: (name: string) => req<MCPServerStatus[]>(`/api/mcp/${encodeURIComponent(name)}`, { method: 'DELETE' }),
  reloadMCP: () => req<MCPServerStatus[]>('/api/mcp/reload', { method: 'POST' }),

  streamChat: async (
    payload: { thread_id: string; parent_id?: string; content: string; thinking?: boolean; tool_mode?: 'auto' | 'chat' | 'all'; attachments?: Attachment[] },
    onEvent: (type: string, data: unknown) => void,
    signal?: AbortSignal
  ) => {
    const res = await fetch('/api/chat/stream', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
      signal,
    });
    if (!res.ok || !res.body) {
      throw new Error(`Stream failed (${res.status})`);
    }
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    let curEvent = 'message';
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      const lines = buf.split('\n');
      buf = lines.pop() ?? '';
      for (const raw of lines) {
        const ln = raw.trimEnd();
        if (ln.startsWith('event:')) {
          curEvent = ln.slice(6).trim();
        } else if (ln.startsWith('data:')) {
          const dataStr = ln.slice(5).trim();
          try {
            onEvent(curEvent, JSON.parse(dataStr));
          } catch {
            onEvent(curEvent, dataStr);
          }
          curEvent = 'message';
        }
      }
    }
  },
};
