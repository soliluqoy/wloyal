import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import remarkMath from 'remark-math';
import rehypeKatex from 'rehype-katex';
import mermaid from 'mermaid';
import { Check, Copy, FileText } from 'lucide-react';

function configureMermaid(dark: boolean) {
  mermaid.initialize({
    startOnLoad: false,
    theme: dark ? 'dark' : 'default',
    securityLevel: 'strict',
    fontFamily: '"Segoe UI Variable Text", "Segoe UI", "Inter", system-ui, sans-serif',
  });
}

function useIsDarkTheme(): boolean {
  const [dark, setDark] = useState(() => document.documentElement.classList.contains('dark'));
  useEffect(() => {
    const obs = new MutationObserver(() => {
      setDark(document.documentElement.classList.contains('dark'));
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] });
    return () => obs.disconnect();
  }, []);
  return dark;
}

export const MermaidBlock: React.FC<{ code: string }> = ({ code }) => {
  const id = useId().replace(/:/g, '');
  const isDark = useIsDarkTheme();
  const [svg, setSvg] = useState<string>('');
  const [err, setErr] = useState<string>('');
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    configureMermaid(isDark);
    const renderId = `mmd_${id}_${isDark ? 'd' : 'l'}`;
    mermaid
      .render(renderId, code)
      .then((res) => {
        if (mounted.current) {
          setSvg(res.svg);
          setErr('');
        }
      })
      .catch((e) => {
        if (mounted.current) setErr(String(e?.message || e));
      });
    return () => {
      mounted.current = false;
    };
  }, [code, id, isDark]);

  if (err) {
    return (
      <pre className="text-xs text-[var(--danger-fg)]">
        <code>{code}</code>
      </pre>
    );
  }
  return (
    <div
      className="my-3.5 flex justify-center overflow-x-auto rounded-xl border border-[var(--border-default)] bg-[var(--bg-surface)] p-4"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
};

const CodeBlock: React.FC<{ language?: string; code: string }> = ({ language, code }) => {
  const [copied, setCopied] = useState(false);

  const handleCopy = () => {
    navigator.clipboard.writeText(code);
    setCopied(true);
    setTimeout(() => setCopied(false), 1600);
  };

  return (
    <div className="solusi-codeblock my-3.5 overflow-hidden rounded-xl border border-[var(--border-default)] bg-[var(--bg-code)]">
      <div className="flex items-center justify-between border-b border-[var(--border-subtle)] bg-[var(--bg-code-header)] px-3.5 py-1.5">
        <span className="font-mono text-[12px] font-medium lowercase text-[var(--text-muted)]">
          {language || 'code'}
        </span>
        <button
          type="button"
          onClick={handleCopy}
          className="inline-flex h-7 items-center gap-1.5 rounded-md px-2 text-[12px] font-medium text-[var(--text-muted)] transition hover:bg-[var(--bg-hover)] hover:text-[var(--text-primary)]"
          title="Copy code"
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
      </div>
      <pre className="overflow-x-auto px-4 py-3.5 text-[13px] leading-relaxed">
        <code>{code}</code>
      </pre>
    </div>
  );
};

// Converts [Filename.pdf, p. 4] citations into custom solusi-cite:// links for ReactMarkdown.
const CITE_RE = /\[([^\]\n,]+\.[a-zA-Z0-9]{2,5}),\s*p\.\s*(\d+)\](?!\()/g;

export const MarkdownView: React.FC<{
  content: string;
  onCite?: (name: string, page: number) => void;
  className?: string;
}> = ({ content, onCite, className = '' }) => {
  const processed = useMemo(
    () =>
      content.replace(CITE_RE, (_m, name: string, page: string) => {
        const label = `${name.trim()}, p. ${page}`;
        return `[${label}](solusi-cite://${encodeURIComponent(name.trim())}?page=${page})`;
      }),
    [content]
  );

  return (
    <div className={`solusi-prose break-words ${className}`}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm, remarkMath]}
        rehypePlugins={[rehypeKatex]}
        components={{
          a({ href, children, ...props }) {
            if (href && href.startsWith('solusi-cite://')) {
              const raw = href.slice('solusi-cite://'.length);
              const [encName, qs] = raw.split('?');
              const name = decodeURIComponent(encName || '');
              const page = Number(new URLSearchParams(qs || '').get('page') || '1') || 1;
              return (
                <button
                  type="button"
                  onClick={() => onCite?.(name, page)}
                  className="mx-0.5 inline-flex items-center gap-1 rounded-md border border-[var(--accent-border)] bg-[var(--accent-soft)] px-2 py-0.5 align-baseline text-[12.5px] font-medium leading-tight text-[var(--accent-fg)] transition hover:brightness-110"
                  title={`Open ${name}, page ${page}`}
                >
                  <FileText className="h-3 w-3 shrink-0" />
                  <span>{children}</span>
                </button>
              );
            }
            return (
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                onClick={(e) => {
                  if (href && window.solusiOpenExternal) {
                    e.preventDefault();
                    window.solusiOpenExternal(href);
                  }
                }}
                {...props}
              >
                {children}
              </a>
            );
          },
          table({ children, ...props }) {
            return (
              <div className="my-3.5 overflow-x-auto">
                <table {...props}>{children}</table>
              </div>
            );
          },
          pre({ children }) {
            const child = React.Children.only(children) as React.ReactElement<{
              className?: string;
              children?: React.ReactNode;
            }>;
            if (child && React.isValidElement(child)) {
              const cls = child.props?.className || '';
              const match = /language-([^\s]+)/.exec(cls);
              const lang = match?.[1];
              const text = String(child.props?.children ?? '').replace(/\n$/, '');
              if (lang === 'mermaid') {
                return <MermaidBlock code={text} />;
              }
              return <CodeBlock language={lang} code={text} />;
            }
            return <pre>{children}</pre>;
          },
          code({ className: cls, children, ...props }) {
            return (
              <code className={cls} {...props}>
                {children}
              </code>
            );
          },
        }}
      >
        {processed}
      </ReactMarkdown>
    </div>
  );
};
