import React, { useState } from 'react';
import {
  Brain,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Circle,
  Copy,
  FileText,
  GitFork,
  Loader2,
  ShieldAlert,
  Wrench,
  XCircle,
} from 'lucide-react';
import type { Approval, Message, ToolCallRecord } from '../types';
import { MarkdownView } from './MarkdownView';

function formatJsonPretty(raw?: string): string {
  if (!raw) return '{}';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

const BranchPager: React.FC<{
  index: number;
  count: number;
  onSwitch: (delta: number) => void;
}> = ({ index, count, onSwitch }) => (
  <span className="inline-flex h-7 items-center gap-0.5 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-1 text-[12px] text-[var(--text-secondary)] tabular-nums">
    <button
      type="button"
      onClick={() => onSwitch(-1)}
      className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
      title="Previous branch"
      aria-label="Previous branch"
    >
      <ChevronLeft className="h-3.5 w-3.5" />
    </button>
    <span className="px-1 font-medium">
      {index + 1}/{count}
    </span>
    <button
      type="button"
      onClick={() => onSwitch(1)}
      className="flex h-6 w-6 items-center justify-center rounded-md text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
      title="Next branch"
      aria-label="Next branch"
    >
      <ChevronRight className="h-3.5 w-3.5" />
    </button>
  </span>
);

const ToolActivityGroup: React.FC<{ tools: ToolCallRecord[] }> = ({ tools }) => {
  const [groupOpen, setGroupOpen] = useState(false);
  const [openTools, setOpenTools] = useState<Record<string, boolean>>({});

  const runningTool = tools.find((t) => t.status === 'running');
  const errorCount = tools.filter((t) => t.is_error || t.status === 'error').length;
  const uniqueNames = Array.from(new Set(tools.map((t) => t.name)));

  return (
    <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
      <button
        type="button"
        onClick={() => setGroupOpen(!groupOpen)}
        className="flex min-h-[38px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-[13px] transition hover:bg-[var(--bg-elevated)]"
      >
        {runningTool ? (
          <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[var(--info-fg)]" />
        ) : errorCount > 0 ? (
          <XCircle className="h-4 w-4 shrink-0 text-[var(--danger-fg)]" />
        ) : (
          <Wrench className="h-4 w-4 shrink-0 text-[var(--success-fg)]" />
        )}

        <div className="min-w-0 flex-1 truncate">
          {runningTool ? (
            <span className="font-medium text-[var(--text-primary)]">
              Running <span className="font-mono text-[12.5px] text-[var(--accent-fg)]">{runningTool.name}</span>…
            </span>
          ) : (
            <span className="font-medium text-[var(--text-secondary)]">
              {tools.length === 1 ? (
                <>
                  Used <span className="font-mono text-[12.5px] text-[var(--text-primary)]">{tools[0].name}</span>
                </>
              ) : (
                <>
                  Used <span className="tabular-nums text-[var(--text-primary)]">{tools.length}</span> tools
                  <span className="ml-1.5 font-mono text-[12px] font-normal text-[var(--text-muted)]">
                    · {uniqueNames.slice(0, 3).join(', ')}
                    {uniqueNames.length > 3 ? ` +${uniqueNames.length - 3}` : ''}
                  </span>
                </>
              )}
            </span>
          )}
        </div>

        <span className="shrink-0 text-[12px] text-[var(--text-muted)]">{groupOpen ? 'Hide' : 'Inspect'}</span>
        {groupOpen ? (
          <ChevronDown className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
        ) : (
          <ChevronRight className="h-4 w-4 shrink-0 text-[var(--text-muted)]" />
        )}
      </button>

      {groupOpen && (
        <div className="divide-y divide-[var(--border-subtle)] border-t border-[var(--border-subtle)]">
          {tools.map((tc) => {
            const isOpen = !!openTools[tc.id] || tools.length === 1;
            return (
              <div key={tc.id} className="bg-[var(--bg-canvas)]/40">
                <button
                  type="button"
                  onClick={() => setOpenTools((p) => ({ ...p, [tc.id]: !isOpen }))}
                  className="flex min-h-[34px] w-full items-center gap-2.5 px-3.5 py-1.5 text-left text-[12.5px] transition hover:bg-[var(--bg-elevated)]"
                >
                  {tc.status === 'running' ? (
                    <Loader2 className="h-3.5 w-3.5 shrink-0 animate-spin text-[var(--info-fg)]" />
                  ) : tc.is_error || tc.status === 'error' ? (
                    <XCircle className="h-3.5 w-3.5 shrink-0 text-[var(--danger-fg)]" />
                  ) : (
                    <CheckCircle2 className="h-3.5 w-3.5 shrink-0 text-[var(--success-fg)]" />
                  )}
                  <span className="font-mono font-medium text-[var(--text-primary)]">{tc.name}</span>
                  <span className="ml-auto text-[12px] text-[var(--text-muted)]">
                    {tc.status === 'running' ? 'Running…' : isOpen ? 'Hide' : 'Details'}
                  </span>
                </button>
                {isOpen && (
                  <div className="space-y-2.5 border-t border-[var(--border-subtle)] px-3.5 py-2.5 font-mono text-[12px]">
                    <div>
                      <div className="mb-1 font-sans text-[11.5px] font-medium text-[var(--text-muted)]">Arguments</div>
                      <pre className="max-h-36 overflow-auto whitespace-pre-wrap rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-code)] p-2.5 text-[var(--text-secondary)]">
                        {formatJsonPretty(tc.arguments)}
                      </pre>
                    </div>
                    {tc.result !== undefined && (
                      <div>
                        <div className="mb-1 font-sans text-[11.5px] font-medium text-[var(--text-muted)]">Result</div>
                        <pre className="max-h-48 overflow-auto whitespace-pre-wrap rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-code)] p-2.5 text-[var(--text-secondary)]">
                          {tc.result}
                        </pre>
                      </div>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};

export const MessageItem: React.FC<{
  message: Message;
  isStreaming?: boolean;
  isLast?: boolean;
  liveFocus?: string;
  onCite: (name: string, page: number) => void;
  onSwitchBranch: (messageId: string, delta: number) => void;
  onFork: (parentId: string, initialText: string) => void;
}> = ({ message, isStreaming, isLast, liveFocus, onCite, onSwitchBranch, onFork }) => {
  const [showThink, setShowThink] = useState(false);
  const [copied, setCopied] = useState(false);

  if (message.role === 'compaction') {
    return (
      <div className="my-2 rounded-xl border border-[var(--accent-border)] bg-[var(--accent-soft)] px-4 py-3.5 text-[13.5px] text-[var(--text-secondary)]">
        <div className="mb-1.5 text-[12.5px] font-semibold uppercase tracking-wide text-[var(--accent-fg)]">
          Context Compacted Checkpoint
        </div>
        <MarkdownView content={message.content} onCite={onCite} />
      </div>
    );
  }

  const hasSiblings = (message.sibling_count ?? 1) > 1;

  if (message.role === 'user') {
    return (
      <div className="group flex flex-col items-end">
        {message.attachments && message.attachments.length > 0 && (
          <div className="mb-2 flex flex-wrap justify-end gap-1.5">
            {message.attachments.map((a, i) => (
              <span
                key={i}
                className="inline-flex h-7 items-center gap-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-2.5 text-[12.5px] font-medium text-[var(--text-secondary)]"
              >
                <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--accent-fg)]" />
                <span className="max-w-[220px] truncate">{a.name}</span>
              </span>
            ))}
          </div>
        )}
        <div className="max-w-[78%] rounded-2xl rounded-br-md border border-[var(--border-subtle)] bg-[var(--bg-user-bubble)] px-4 py-3 text-[15px] leading-[1.6] text-[var(--text-primary)]">
          <div className="whitespace-pre-wrap break-words">{message.content}</div>
        </div>
        <div className="mt-1.5 flex min-h-[28px] items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
          <button
            type="button"
            onClick={() => onFork(message.parent_id, message.content)}
            className="inline-flex h-7 items-center gap-1.5 rounded-lg px-2 font-medium opacity-0 transition hover:bg-[var(--bg-elevated)] hover:text-[var(--text-primary)] focus-visible:opacity-100 group-hover:opacity-100"
            title="Edit & branch from this message"
          >
            <GitFork className="h-3.5 w-3.5" />
            <span>Branch</span>
          </button>
          {hasSiblings && (
            <BranchPager
              index={message.sibling_index ?? 0}
              count={message.sibling_count ?? 1}
              onSwitch={(delta) => onSwitchBranch(message.id, delta)}
            />
          )}
        </div>
      </div>
    );
  }

  // Assistant message
  const hasSteps = message.steps && message.steps.length > 0;
  const doneSteps = hasSteps ? message.steps!.filter((s) => s.status === 'done').length : 0;
  const visibleTools = (message.tool_calls || []).filter(
    (t) => t.name !== 'update_steps' && t.name !== 'update_focus'
  );

  return (
    <div className="group flex flex-col gap-3">
      {/* Live focus pulse while streaming */}
      {isStreaming && liveFocus && (
        <div className="inline-flex w-fit items-center gap-2 rounded-full border border-[var(--accent-border)] bg-[var(--accent-soft)] px-3.5 py-1.5 text-[13px] font-medium text-[var(--accent-fg)]">
          <Loader2 className="h-3.5 w-3.5 animate-spin" />
          <span>{liveFocus}</span>
        </div>
      )}

      {/* Collapsible Thinking / Reasoning */}
      {message.reasoning && (
        <div className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
          <button
            type="button"
            onClick={() => setShowThink(!showThink)}
            className="flex min-h-[38px] w-full items-center gap-2.5 px-3.5 py-2 text-left text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-elevated)] hover:text-[var(--text-primary)]"
          >
            <Brain className={`h-4 w-4 shrink-0 text-[var(--violet-fg)] ${isStreaming && !message.content ? 'animate-pulse' : ''}`} />
            <span>{isStreaming && !message.content ? 'Thinking…' : 'Thought process'}</span>
            {showThink ? (
              <ChevronDown className="ml-auto h-4 w-4 text-[var(--text-muted)]" />
            ) : (
              <ChevronRight className="ml-auto h-4 w-4 text-[var(--text-muted)]" />
            )}
          </button>
          {showThink && (
            <div className="max-h-64 overflow-auto border-t border-[var(--border-subtle)] bg-[var(--bg-canvas)]/50 px-4 py-3 text-[13px] leading-[1.65] text-[var(--text-muted)] whitespace-pre-wrap">
              {message.reasoning}
            </div>
          )}
        </div>
      )}

      {/* Live Step Checklist */}
      {hasSteps && (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3.5">
          <div className="mb-2.5 flex items-center justify-between">
            <span className="text-[12px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              Task Progress
            </span>
            <span className="rounded-full bg-[var(--bg-elevated)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--text-secondary)] tabular-nums">
              {doneSteps}/{message.steps!.length}
            </span>
          </div>
          <div className="space-y-2">
            {message.steps!.map((st, idx) => (
              <div key={idx} className="flex items-center gap-2.5 text-[13.5px]">
                {st.status === 'done' ? (
                  <CheckCircle2 className="h-4 w-4 shrink-0 text-[var(--success-fg)]" />
                ) : st.status === 'in_progress' ? (
                  <Loader2 className="h-4 w-4 shrink-0 animate-spin text-[var(--accent-fg)]" />
                ) : st.status === 'failed' ? (
                  <XCircle className="h-4 w-4 shrink-0 text-[var(--danger-fg)]" />
                ) : (
                  <Circle className="h-4 w-4 shrink-0 text-[var(--text-faint)]" />
                )}
                <span
                  className={
                    st.status === 'done'
                      ? 'text-[var(--text-muted)] line-through decoration-[var(--success-border)]'
                      : 'text-[var(--text-primary)]'
                  }
                >
                  {st.title}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Grouped Tool Activity */}
      {visibleTools.length > 0 && <ToolActivityGroup tools={visibleTools} />}

      {/* Markdown content */}
      {message.content ? (
        <MarkdownView content={message.content} onCite={onCite} />
      ) : isStreaming ? (
        <div className="flex items-center gap-2 py-2 text-[13.5px] text-[var(--text-muted)]">
          <span className="h-2 w-2 animate-pulse rounded-full bg-[var(--accent)]" />
          <span>Generating response…</span>
        </div>
      ) : null}

      {/* Assistant Actions */}
      {!isStreaming && (message.content || hasSiblings) && (
        <div className="flex min-h-[28px] items-center gap-1.5 text-[12px] text-[var(--text-muted)]">
          {message.content && (
            <button
              type="button"
              onClick={() => {
                navigator.clipboard.writeText(message.content);
                setCopied(true);
                setTimeout(() => setCopied(false), 1600);
              }}
              className={`inline-flex h-7 items-center gap-1.5 rounded-lg px-2 font-medium transition hover:bg-[var(--bg-elevated)] hover:text-[var(--text-primary)] focus-visible:opacity-100 ${
                isLast || copied ? 'opacity-80 hover:opacity-100' : 'opacity-0 group-hover:opacity-100'
              }`}
              title="Copy response"
            >
              {copied ? (
                <>
                  <Check className="h-3.5 w-3.5 text-[var(--success-fg)]" />
                  <span className="text-[var(--success-fg)]">Copied</span>
                </>
              ) : (
                <>
                  <Copy className="h-3.5 w-3.5" />
                  <span>Copy</span>
                </>
              )}
            </button>
          )}
          {hasSiblings && (
            <BranchPager
              index={message.sibling_index ?? 0}
              count={message.sibling_count ?? 1}
              onSwitch={(delta) => onSwitchBranch(message.id, delta)}
            />
          )}
        </div>
      )}
    </div>
  );
};

export const ApprovalCard: React.FC<{
  approval: Approval;
  onDecide: (id: string, approved: boolean) => void;
}> = ({ approval, onDecide }) => (
  <div className="my-2 rounded-2xl border border-[var(--warning-border)] bg-[var(--warning-soft)] p-4">
    <div className="flex items-start gap-3">
      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-[var(--warning-border)] bg-[var(--bg-surface)] text-[var(--warning-fg)]">
        <ShieldAlert className="h-5 w-5" />
      </div>
      <div className="min-w-0 flex-1">
        <div className="text-[14.5px] font-semibold text-[var(--warning-fg)]">
          Approval Required · <span className="font-mono text-[13.5px]">{approval.tool_name}</span>
        </div>
        <p className="mt-1 text-[13.5px] leading-relaxed text-[var(--text-primary)]">{approval.summary}</p>
        <pre className="mt-3 max-h-44 overflow-auto whitespace-pre-wrap rounded-xl border border-[var(--border-default)] bg-[var(--bg-code)] p-3 font-mono text-[12px] leading-relaxed text-[var(--text-secondary)]">
          {approval.payload}
        </pre>
        <div className="mt-3.5 flex items-center gap-2.5">
          <button
            type="button"
            onClick={() => onDecide(approval.id, true)}
            className="inline-flex h-9 items-center rounded-xl bg-emerald-600 px-4 text-[13.5px] font-semibold text-white transition hover:bg-emerald-500"
          >
            Allow Changes
          </button>
          <button
            type="button"
            onClick={() => onDecide(approval.id, false)}
            className="inline-flex h-9 items-center rounded-xl border border-[var(--border-default)] bg-[var(--bg-surface)] px-4 text-[13.5px] font-semibold text-[var(--text-primary)] transition hover:border-[var(--danger-border)] hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)]"
          >
            Deny
          </button>
        </div>
      </div>
    </div>
  </div>
);
