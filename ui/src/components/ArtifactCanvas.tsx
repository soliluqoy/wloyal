import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  BookOpen,
  Check,
  ChevronLeft,
  ChevronRight,
  Code2,
  Copy,
  Download,
  Eye,
  FileSpreadsheet,
  FileText,
  GitBranch,
  Globe,
  Printer,
  Save,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { api } from '../api';
import type { Artifact, ArtifactVersion, SourcePreview } from '../types';
import { MarkdownView, MermaidBlock } from './MarkdownView';

function parseCSV(text: string): string[][] {
  const trim = text.trim();
  if (!trim) return [];
  if (trim.startsWith('|')) {
    return trim
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter((l) => l.startsWith('|') && !l.includes('---'))
      .map((l) => l.slice(1, -1).split('|').map((c) => c.trim()));
  }
  const rows: string[][] = [];
  let row: string[] = [];
  let cur = '';
  let inQ = false;
  for (let i = 0; i < trim.length; i++) {
    const ch = trim[i];
    if (inQ) {
      if (ch === '"' && trim[i + 1] === '"') {
        cur += '"';
        i++;
      } else if (ch === '"') {
        inQ = false;
      } else {
        cur += ch;
      }
    } else if (ch === '"') {
      inQ = true;
    } else if (ch === ',') {
      row.push(cur.trim());
      cur = '';
    } else if (ch === '\n') {
      row.push(cur.trim());
      rows.push(row);
      row = [];
      cur = '';
    } else if (ch !== '\r') {
      cur += ch;
    }
  }
  if (cur.length > 0 || row.length > 0) {
    row.push(cur.trim());
    rows.push(row);
  }
  return rows;
}

const DataTableView: React.FC<{ content: string }> = ({ content }) => {
  const [filter, setFilter] = useState('');
  const [sortCol, setSortCol] = useState<number | null>(null);
  const [sortAsc, setSortAsc] = useState(true);

  const parsed = useMemo(() => parseCSV(content), [content]);
  const header = parsed[0] || [];
  const totalRows = Math.max(0, parsed.length - 1);

  const body = useMemo(() => {
    let rows = parsed.slice(1);
    if (filter.trim()) {
      const q = filter.toLowerCase();
      rows = rows.filter((r) => r.some((c) => c.toLowerCase().includes(q)));
    }
    if (sortCol !== null) {
      rows = [...rows].sort((a, b) => {
        const av = a[sortCol] ?? '';
        const bv = b[sortCol] ?? '';
        const an = Number(av.replace(/[$,]/g, ''));
        const bn = Number(bv.replace(/[$,]/g, ''));
        if (!Number.isNaN(an) && !Number.isNaN(bn) && av !== '' && bv !== '') {
          return sortAsc ? an - bn : bn - an;
        }
        return sortAsc ? av.localeCompare(bv) : bv.localeCompare(av);
      });
    }
    return rows;
  }, [parsed, filter, sortCol, sortAsc]);

  if (header.length === 0) {
    return <p className="text-[14px] text-[var(--text-muted)]">Empty table.</p>;
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="relative w-64 max-w-full">
          <Search className="pointer-events-none absolute left-3 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--text-muted)]" />
          <input
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Filter rows…"
            className="h-9 w-full rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] pl-9 pr-8 text-[13px] text-[var(--text-primary)] outline-none transition placeholder:text-[var(--text-muted)] focus:border-[var(--accent)]"
          />
          {filter && (
            <button
              type="button"
              onClick={() => setFilter('')}
              className="absolute right-2 top-1/2 flex h-6 w-6 -translate-y-1/2 items-center justify-center rounded-md text-[var(--text-muted)] hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              aria-label="Clear filter"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
        <span className="text-[12.5px] text-[var(--text-muted)] tabular-nums">
          {filter.trim() ? `${body.length} of ${totalRows} rows` : `${totalRows} rows`}
        </span>
      </div>
      <div className="max-h-[calc(100vh-240px)] overflow-auto rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)]">
        <table className="w-full border-collapse text-left text-[13px] tabular-nums">
          <thead className="sticky top-0 z-10 bg-[var(--bg-elevated)]">
            <tr>
              {header.map((h, i) => {
                const isSorted = sortCol === i;
                return (
                  <th
                    key={i}
                    onClick={() => {
                      if (sortCol === i) setSortAsc(!sortAsc);
                      else {
                        setSortCol(i);
                        setSortAsc(true);
                      }
                    }}
                    className="cursor-pointer select-none whitespace-nowrap border-b border-[var(--border-default)] px-3.5 py-2.5 font-semibold text-[var(--text-primary)] transition hover:text-[var(--accent-fg)]"
                  >
                    <span className="inline-flex items-center gap-1.5">
                      {h}
                      {isSorted ? (
                        sortAsc ? (
                          <ArrowUp className="h-3.5 w-3.5 text-[var(--accent-fg)]" />
                        ) : (
                          <ArrowDown className="h-3.5 w-3.5 text-[var(--accent-fg)]" />
                        )
                      ) : (
                        <ArrowUpDown className="h-3.5 w-3.5 opacity-40" />
                      )}
                    </span>
                  </th>
                );
              })}
            </tr>
          </thead>
          <tbody>
            {body.map((r, ri) => (
              <tr
                key={ri}
                className="border-b border-[var(--border-subtle)] last:border-0 transition hover:bg-[var(--bg-elevated)]/70"
              >
                {header.map((_, ci) => (
                  <td key={ci} className="whitespace-nowrap px-3.5 py-2 text-[var(--text-secondary)]">
                    {r[ci] ?? ''}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
};

export const ArtifactCanvas: React.FC<{
  artifacts: Artifact[];
  activeId: string | null;
  onSelect: (id: string) => void;
  onUpdated: (a: Artifact) => void;
  onDeleted: (id: string) => void;
  onClose: () => void;
  sourcePreview: SourcePreview | null;
  onCloseSource: () => void;
  onSourcePage: (name: string, page: number) => void;
  onCite: (name: string, page: number) => void;
}> = ({
  artifacts,
  activeId,
  onSelect,
  onUpdated,
  onDeleted,
  onClose,
  sourcePreview,
  onCloseSource,
  onSourcePage,
  onCite,
}) => {
  const active = artifacts.find((a) => a.id === activeId) || artifacts[0] || null;
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const [draftTitle, setDraftTitle] = useState('');
  const [saving, setSaving] = useState(false);
  const [copied, setCopied] = useState(false);
  const [copiedSource, setCopiedSource] = useState(false);
  const [versions, setVersions] = useState<ArtifactVersion[]>([]);
  const [viewVersion, setViewVersion] = useState<number | null>(null);
  const [showExport, setShowExport] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const exportRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    setEditing(false);
    setViewVersion(null);
    setShowExport(false);
    setConfirmDelete(false);
    if (active) {
      setDraft(active.content);
      setDraftTitle(active.title);
      api.listArtifactVersions(active.id).then(setVersions).catch(() => setVersions([]));
    } else {
      setVersions([]);
    }
  }, [active?.id, active?.version]);

  // Click-outside + Escape to close export menu cleanly
  useEffect(() => {
    if (!showExport) return;
    const onDown = (e: MouseEvent) => {
      if (exportRef.current && !exportRef.current.contains(e.target as Node)) {
        setShowExport(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setShowExport(false);
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [showExport]);

  // Auto-reset 2-step delete confirmation
  useEffect(() => {
    if (!confirmDelete) return;
    const t = setTimeout(() => setConfirmDelete(false), 3500);
    return () => clearTimeout(t);
  }, [confirmDelete]);

  const displayedContent = useMemo(() => {
    if (!active) return '';
    if (viewVersion !== null) {
      const v = versions.find((x) => x.version === viewVersion);
      if (v) return v.content;
    }
    return active.content;
  }, [active, viewVersion, versions]);

  const handleSave = async () => {
    if (!active) return;
    setSaving(true);
    try {
      const updated = await api.updateArtifact(active.id, draftTitle || active.title, draft, 'Edited in canvas');
      onUpdated(updated);
      setEditing(false);
    } finally {
      setSaving(false);
    }
  };

  const handleCopy = () => {
    if (!displayedContent) return;
    navigator.clipboard.writeText(displayedContent);
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  const kindIcon = (kind: string) => {
    switch (kind) {
      case 'table':
        return <FileSpreadsheet className="h-3.5 w-3.5 shrink-0 text-[var(--success-fg)]" />;
      case 'html':
        return <Globe className="h-3.5 w-3.5 shrink-0 text-[var(--info-fg)]" />;
      case 'mermaid':
        return <GitBranch className="h-3.5 w-3.5 shrink-0 text-[var(--violet-fg)]" />;
      default:
        return <FileText className="h-3.5 w-3.5 shrink-0 text-[var(--accent-fg)]" />;
    }
  };

  return (
    <aside className="flex h-full w-full flex-col border-l border-[var(--border-subtle)] bg-[var(--bg-surface)]">
      {/* Tabs header */}
      <div className="flex h-[52px] shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-3">
        <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto py-1">
          {sourcePreview && (
            <div className="inline-flex h-8 shrink-0 items-center gap-1 rounded-lg border border-[var(--warning-border)] bg-[var(--warning-soft)] pl-2.5 pr-1 text-[12.5px] font-medium text-[var(--warning-fg)]">
              <BookOpen className="h-3.5 w-3.5 shrink-0" />
              <span className="max-w-[150px] truncate">{sourcePreview.name}</span>
              <button
                type="button"
                onClick={onCloseSource}
                className="flex h-6 w-6 items-center justify-center rounded-md transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                title="Close source preview"
                aria-label="Close source preview"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          )}
          {artifacts.map((a) => {
            const isSel = !sourcePreview && active?.id === a.id;
            return (
              <button
                key={a.id}
                type="button"
                onClick={() => {
                  onCloseSource();
                  onSelect(a.id);
                }}
                className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-[13px] font-medium transition ${
                  isSel
                    ? 'border border-[var(--border-default)] bg-[var(--bg-elevated)] text-[var(--text-primary)]'
                    : 'border border-transparent text-[var(--text-muted)] hover:bg-[var(--bg-elevated)]/60 hover:text-[var(--text-primary)]'
                }`}
              >
                {kindIcon(a.kind)}
                <span className="max-w-[160px] truncate">{a.title}</span>
              </button>
            );
          })}
          {!sourcePreview && artifacts.length === 0 && (
            <span className="px-1.5 text-[13px] font-semibold text-[var(--text-secondary)]">Canvas</span>
          )}
        </div>
        <button
          type="button"
          onClick={onClose}
          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          title="Close canvas (Ctrl+.)"
          aria-label="Close canvas"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      {/* Source citation preview mode */}
      {sourcePreview ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="flex items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)]/40 px-4 py-2.5">
            <div className="min-w-0">
              <div className="truncate text-[13.5px] font-semibold text-[var(--text-primary)]">{sourcePreview.name}</div>
              <div className="mt-0.5 text-[12px] text-[var(--text-muted)] tabular-nums">
                {sourcePreview.page.heading ? `${sourcePreview.page.heading} · ` : ''}
                Page {sourcePreview.page.number} of {sourcePreview.total_pages}
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1">
              <button
                type="button"
                onClick={() => {
                  navigator.clipboard.writeText(sourcePreview.page.text);
                  setCopiedSource(true);
                  setTimeout(() => setCopiedSource(false), 1600);
                }}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-[12.5px] font-medium text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                title="Copy page text"
              >
                {copiedSource ? (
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
              <div className="mx-1 h-4 w-px bg-[var(--border-default)]" />
              <button
                type="button"
                disabled={sourcePreview.page.number <= 1}
                onClick={() => onSourcePage(sourcePreview.name, sourcePreview.page.number - 1)}
                className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)] disabled:opacity-35"
                title="Previous page"
                aria-label="Previous page"
              >
                <ChevronLeft className="h-4 w-4" />
              </button>
              <button
                type="button"
                disabled={sourcePreview.page.number >= sourcePreview.total_pages}
                onClick={() => onSourcePage(sourcePreview.name, sourcePreview.page.number + 1)}
                className="flex h-8 w-8 items-center justify-center rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)] disabled:opacity-35"
                title="Next page"
                aria-label="Next page"
              >
                <ChevronRight className="h-4 w-4" />
              </button>
            </div>
          </div>
          <div className="flex-1 overflow-auto p-6">
            <pre className="whitespace-pre-wrap font-sans text-[14.5px] leading-[1.7] text-[var(--text-primary)]">
              {sourcePreview.page.text}
            </pre>
          </div>
        </div>
      ) : active ? (
        <>
          {/* Artifact toolbar */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-elevated)]/35 px-4 py-2">
            <div className="flex min-w-0 flex-1 items-center gap-2">
              {editing ? (
                <input
                  value={draftTitle}
                  onChange={(e) => setDraftTitle(e.target.value)}
                  className="h-8 min-w-0 flex-1 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2.5 text-[13.5px] font-semibold text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
                />
              ) : (
                <span className="truncate text-[13.5px] font-semibold text-[var(--text-primary)]">{active.title}</span>
              )}
              {versions.length > 0 && (
                <select
                  value={viewVersion ?? active.version}
                  onChange={(e) => {
                    const v = Number(e.target.value);
                    setViewVersion(v === active.version ? null : v);
                  }}
                  aria-label="Artifact version"
                  className="h-7 rounded-lg border border-[var(--border-default)] bg-[var(--bg-canvas)] px-2 text-[12px] font-medium text-[var(--text-secondary)] outline-none tabular-nums focus:border-[var(--accent)]"
                >
                  {versions.map((v) => (
                    <option key={v.id} value={v.version}>
                      v{v.version}
                    </option>
                  ))}
                </select>
              )}
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              {editing && (
                <button
                  type="button"
                  onClick={handleSave}
                  disabled={saving}
                  className="inline-flex h-8 items-center gap-1.5 rounded-lg bg-[var(--accent)] px-3 text-[13px] font-semibold text-[var(--accent-on-solid)] transition hover:bg-[var(--accent-hover)] disabled:opacity-50"
                >
                  <Save className="h-3.5 w-3.5" />
                  <span>{saving ? 'Saving…' : 'Save'}</span>
                </button>
              )}
              <button
                type="button"
                onClick={() => {
                  setDraft(displayedContent);
                  setDraftTitle(active.title);
                  setEditing(!editing);
                }}
                className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2.5 text-[13px] font-medium text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
              >
                {editing ? <Eye className="h-3.5 w-3.5" /> : <Code2 className="h-3.5 w-3.5" />}
                <span>{editing ? 'Preview' : 'Edit'}</span>
              </button>
              <button
                type="button"
                onClick={handleCopy}
                className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-secondary)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
                title={copied ? 'Copied' : 'Copy content'}
                aria-label="Copy content"
              >
                {copied ? <Check className="h-4 w-4 text-[var(--success-fg)]" /> : <Copy className="h-4 w-4" />}
              </button>

              {/* Export popover (click-outside & Escape safe) */}
              <div ref={exportRef} className="relative">
                <button
                  type="button"
                  onClick={() => setShowExport(!showExport)}
                  aria-expanded={showExport}
                  className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border-default)] bg-[var(--bg-surface)] px-2.5 text-[13px] font-medium text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                >
                  <Download className="h-3.5 w-3.5" />
                  <span>Export</span>
                </button>
                {showExport && (
                  <div
                    className="absolute right-0 top-10 z-30 w-52 rounded-xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-1.5"
                    style={{ boxShadow: 'var(--shadow-popover)' }}
                  >
                    {(
                      [
                        ['docx', 'Word Document (.docx)'],
                        ['xlsx', 'Excel Workbook (.xlsx)'],
                        ['md', 'Markdown (.md)'],
                        ['html', 'HTML Page (.html)'],
                        ['csv', 'CSV Table (.csv)'],
                      ] as const
                    ).map(([fmt, label]) => (
                      <a
                        key={fmt}
                        href={api.exportArtifactUrl(active.id, fmt)}
                        download
                        onClick={() => setShowExport(false)}
                        className="flex h-9 items-center rounded-lg px-3 text-[13px] text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                      >
                        {label}
                      </a>
                    ))}
                    <div className="my-1 border-t border-[var(--border-subtle)]" />
                    <button
                      type="button"
                      onClick={() => {
                        setShowExport(false);
                        window.print();
                      }}
                      className="flex h-9 w-full items-center gap-2 rounded-lg px-3 text-left text-[13px] text-[var(--text-primary)] transition hover:bg-[var(--bg-hover)]"
                    >
                      <Printer className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                      <span>Print / Save PDF</span>
                    </button>
                  </div>
                )}
              </div>

              {/* Visually separated 2-step safe delete */}
              <div className="mx-0.5 h-4 w-px bg-[var(--border-subtle)]" />
              {confirmDelete ? (
                <button
                  type="button"
                  onClick={async () => {
                    await api.deleteArtifact(active.id);
                    setConfirmDelete(false);
                    onDeleted(active.id);
                  }}
                  className="inline-flex h-8 items-center gap-1 rounded-lg border border-[var(--danger-border)] bg-[var(--danger-soft)] px-2.5 text-[12.5px] font-semibold text-[var(--danger-fg)] transition hover:brightness-110"
                >
                  Confirm?
                </button>
              ) : (
                <button
                  type="button"
                  onClick={() => setConfirmDelete(true)}
                  className="flex h-8 w-8 items-center justify-center rounded-lg text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger-fg)]"
                  title="Delete artifact"
                  aria-label="Delete artifact"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              )}
            </div>
          </div>

          {/* Artifact body */}
          <div id="solusi-print-area" className="min-h-0 flex-1 overflow-auto p-6">
            {editing ? (
              <textarea
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                className="h-full w-full resize-none rounded-xl border border-[var(--border-default)] bg-[var(--bg-canvas)] p-4 font-mono text-[13px] leading-relaxed text-[var(--text-primary)] outline-none focus:border-[var(--accent)]"
              />
            ) : active.kind === 'html' ? (
              <iframe
                title={active.title}
                sandbox="allow-scripts"
                srcDoc={displayedContent}
                className="h-full min-h-[520px] w-full rounded-xl border border-[var(--border-default)] bg-white"
              />
            ) : active.kind === 'table' ? (
              <DataTableView content={displayedContent} />
            ) : active.kind === 'mermaid' ? (
              <MermaidBlock code={displayedContent} />
            ) : (
              <MarkdownView content={displayedContent} onCite={onCite} />
            )}
          </div>
        </>
      ) : (
        <div className="flex flex-1 flex-col items-center justify-center p-10 text-center">
          <div className="mb-3.5 flex h-12 w-12 items-center justify-center rounded-2xl border border-[var(--border-default)] bg-[var(--bg-elevated)] text-[var(--text-muted)]">
            <FileText className="h-6 w-6" />
          </div>
          <p className="text-[15px] font-semibold text-[var(--text-primary)]">Artifacts Canvas</p>
          <p className="mt-1.5 max-w-xs text-[13.5px] leading-relaxed text-[var(--text-muted)]">
            Reports, drafts, spreadsheets, interactive charts, diagrams, and clicked document citations appear here for
            editing and export.
          </p>
        </div>
      )}
    </aside>
  );
};
