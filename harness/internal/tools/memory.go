package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func RegisterMemoryTools(r *Registry) {
	r.Register(Tool{
		Name:        "memory_save",
		Plugin:      "memory",
		Description: "Save a durable user preference, project fact, glossary term, or note across sessions.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"category": map[string]any{"type": "string", "enum": []string{"preference", "fact", "glossary", "note"}},
				"content":  map[string]any{"type": "string", "description": "Concise fact or preference to remember."},
				"global":   map[string]any{"type": "boolean", "description": "If true, applies to all workspaces; otherwise scoped to current workspace."},
			},
			"required": []string{"content"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Category string `json:"category"`
				Content  string `json:"content"`
				Global   bool   `json:"global"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			ws := ec.WorkspaceID
			if in.Global {
				ws = ""
			}
			m, err := ec.Store.AddMemory(ws, in.Category, in.Content)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Saved memory [%s] (id=%s): %s", m.Category, m.ID, m.Content), nil
		},
	})

	r.Register(Tool{
		Name:        "memory_search",
		Plugin:      "memory",
		Description: "Search or list saved user preferences, project facts, glossary terms, and notes.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Optional search keyword."},
			},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct{ Query string `json:"query"` }
			_ = json.Unmarshal(args, &in)
			items, err := ec.Store.ListMemories(ec.WorkspaceID, in.Query)
			if err != nil {
				return "", err
			}
			if len(items) == 0 {
				return "No saved memories found.", nil
			}
			var sb strings.Builder
			for _, m := range items {
				scope := "workspace"
				if m.WorkspaceID == "" {
					scope = "global"
				}
				sb.WriteString(fmt.Sprintf("- [%s | %s | id=%s] %s\n", m.Category, scope, m.ID, m.Content))
			}
			return sb.String(), nil
		},
	})
}

func RegisterVaultTools(r *Registry) {
	r.Register(Tool{
		Name:        "vault_list",
		Plugin:      "vault",
		Description: "List all indexed documents in the current Workspace's Knowledge Vault.",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			docs, err := ec.Store.ListVaultDocs(ec.WorkspaceID)
			if err != nil {
				return "", err
			}
			if len(docs) == 0 {
				return "The Knowledge Vault is empty. Users can drag & drop files or link a workspace folder.", nil
			}
			var sb strings.Builder
			for _, d := range docs {
				sb.WriteString(fmt.Sprintf("- %s (%s, %d pages, %d chunks)\n", d.Name, d.Ext, d.PageCount, d.ChunkCount))
			}
			return sb.String(), nil
		},
	})

	r.Register(Tool{
		Name:        "vault_search",
		Plugin:      "vault",
		Description: "Search across all indexed documents in the current Workspace's Knowledge Vault using instant local full-text search (FTS5 BM25). Returns matching passages with exact [Filename, p. N] citations.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Search query or keywords."},
				"limit": map[string]any{"type": "integer", "description": "Max passages to return (default 6)."},
			},
			"required": []string{"query"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if in.Limit <= 0 {
				in.Limit = 6
			}
			chunks, err := ec.Store.SearchVaultFTS(ec.WorkspaceID, in.Query, in.Limit)
			if err != nil {
				return "", err
			}
			if len(chunks) == 0 {
				return fmt.Sprintf("No matching passages found in Knowledge Vault for %q.", in.Query), nil
			}
			var sb strings.Builder
			for i, c := range chunks {
				sb.WriteString(fmt.Sprintf("%d. [%s, p. %d] (%s)\n%s\n\n", i+1, c.DocName, c.Page, c.Heading, truncate(c.Content, 1400)))
			}
			return sb.String(), nil
		},
	})
}
