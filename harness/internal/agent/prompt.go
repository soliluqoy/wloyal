package agent

import (
	"fmt"
	"strings"
	"time"

	"solusi/harness/internal/config"
	"solusi/harness/internal/mcp"
	"solusi/harness/internal/store"
)

// BuildFastChatPrompt returns an ultra-compact (~15 token), 100% immutable system prompt
// for plain conversation turns so local CPU prefix + DeltaNet caches stay warm across turns.
func BuildFastChatPrompt(_ []store.MemoryItem) string {
	return "You are Solusi, a helpful, concise, private desktop AI assistant."
}

// BuildSystemPrompt returns a 100% immutable, cache-friendly system prompt for tool-assisted turns.
// Dynamic state (date, vault file list, memories, active skill) is injected via BuildTurnContext
// on the latest user message so token 0..N prefix caching never invalidates mid-thread.
func BuildSystemPrompt(
	_ config.Settings,
	_ *store.Workspace,
	_ []store.MemoryItem,
	_ []store.VaultDoc,
	_ *mcp.Skill,
	_ bool,
) string {
	return "You are Solusi, a private desktop AI workspace for documents, research, data analysis, and writing.\n" +
		"Rules: Be concise and accurate. Cite local files as [Filename, p. N] and web as [Title](URL). " +
		"For long outputs/tables/charts, use artifact_create. For CSV/XLSX math, use data_sql_query. Never fabricate citations or numbers."
}

// BuildTurnContext formats dynamic per-turn context (date, workspace, vault files, memories, skill)
// to prepend to the active user turn without invalidating the cached system + tool prefix.
func BuildTurnContext(
	s config.Settings,
	ws *store.Workspace,
	memories []store.MemoryItem,
	vaultDocs []store.VaultDoc,
	activeSkill *mcp.Skill,
	includeVaultList bool,
	hasTools bool,
) string {
	var sb strings.Builder
	if hasTools {
		sb.WriteString(fmt.Sprintf("Date: %s", time.Now().Format("2006-01-02")))
		if s.OfflineMode {
			sb.WriteString(" | Offline Lock ON (local tools only)")
		}
		if ws != nil && ws.FolderPath != "" {
			sb.WriteString(fmt.Sprintf(" | Workspace: %s", ws.FolderPath))
		}
		sb.WriteString("\n")
	}

	if includeVaultList && len(vaultDocs) > 0 {
		sb.WriteString("Vault files: ")
		max := len(vaultDocs)
		if max > 12 {
			max = 12
		}
		names := make([]string, max)
		for i := 0; i < max; i++ {
			names[i] = vaultDocs[i].Name
		}
		sb.WriteString(strings.Join(names, ", "))
		if len(vaultDocs) > max {
			sb.WriteString(fmt.Sprintf(" (+%d more via vault_list)", len(vaultDocs)-max))
		}
		sb.WriteString("\n")
	}

	if len(memories) > 0 {
		sb.WriteString("Memories: ")
		max := len(memories)
		if max > 6 {
			max = 6
		}
		parts := make([]string, max)
		for i := 0; i < max; i++ {
			parts[i] = memories[i].Content
		}
		sb.WriteString(strings.Join(parts, "; ") + "\n")
	}

	if activeSkill != nil {
		sb.WriteString(fmt.Sprintf("Skill %s:\n%s\n", activeSkill.Command, activeSkill.Body))
	}

	return strings.TrimSpace(sb.String())
}

// UnionThreadToolPlugins keeps the selected tool set monotonic across a conversation branch
// (since the last compaction) so llama-server's KV + DeltaNet prefix cache stays hot across turns.
func UnionThreadToolPlugins(mode string, history []store.Message, activeSkill *mcp.Skill, s config.Settings) map[string]bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "all", "tools":
		return nil
	case "off", "chat":
		return map[string]bool{}
	}
	startIdx := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "compaction" {
			startIdx = i + 1
			break
		}
	}
	merged := map[string]bool{}
	for i := startIdx; i < len(history); i++ {
		if history[i].Role != "user" {
			continue
		}
		var sk *mcp.Skill
		if i == len(history)-1 {
			sk = activeSkill
		}
		p := SelectToolPlugins(mode, strings.TrimSpace(history[i].Content), len(history[i].Attachments) > 0, sk, s)
		if p == nil {
			return nil
		}
		for k, v := range p {
			if v {
				merged[k] = true
			}
		}
	}
	return merged
}

// SelectToolPlugins picks only the relevant tool plugins for "auto" mode so CPU prefill stays fast.
// Returns nil when all enabled plugins should be attached, or an empty map for plain fast chat.
func SelectToolPlugins(mode string, text string, hasAttachments bool, activeSkill *mcp.Skill, s config.Settings) map[string]bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "all", "tools":
		return nil
	case "off", "chat":
		return map[string]bool{}
	}

	picked := map[string]bool{}
	low := strings.ToLower(text)

	if activeSkill != nil {
		picked["tool:update_steps"] = true
		switch activeSkill.Name {
		case "research":
			picked["vault"] = true
			picked["research"] = true
			picked["academic"] = true
			picked["tool:artifact_create"] = true
		case "summarize", "compare":
			picked["documents"] = true
			picked["vault"] = true
			picked["tool:artifact_create"] = true
		case "draft":
			picked["memory"] = true
			picked["vault"] = true
			picked["tool:artifact_create"] = true
			picked["tool:artifact_patch"] = true
		case "analyze":
			picked["data"] = true
			picked["documents"] = true
			picked["tool:artifact_create"] = true
		default:
			return nil
		}
		return picked
	}

	hasAny := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}

	if hasAttachments || strings.Contains(text, "@") ||
		hasAny(".pdf", ".doc", ".xls", ".ppt", ".csv", ".txt", ".md", ".epub",
			"document", "file", "pdf", "word", "excel", "spreadsheet", "slide", "vault", "readme", "summarize", "compare", "contract", "report") {
		picked["documents"] = true
		picked["vault"] = true
	}
	if hasAttachments || hasAny(".csv", ".xlsx", "csv", "excel", "spreadsheet", "sql", "sum ", "average", "total", "calculate", "revenue", "dataset", "column", "row") {
		picked["data"] = true
	}
	if !s.OfflineMode && hasAny("search", "web", "google", "online", "internet", "latest", "news", "current", "today", "http://", "https://", "url", "website", "lookup", "look up", "find out", "weather", "price of", "2025", "2026") {
		picked["research"] = true
	}
	if !s.OfflineMode && hasAny("arxiv", "paper", "study", "journal", "doi", "crossref", "wikipedia", "academic", "citation", "literature") {
		picked["academic"] = true
	}
	if hasAny("folder", "directory", "organize", "rename", "move file", "delete file", "workspace", "list files") {
		picked["workspace"] = true
	}
	if hasAny("remember", "memory", "my preference", "don't forget", "save note") {
		picked["memory"] = true
	}
	if hasAny("artifact", "canvas", "export", "docx", "xlsx", "draft a", "write a report", "write a memo", "proposal", "diagram", "mermaid", "chart", "flowchart") {
		picked["tool:artifact_create"] = true
		picked["tool:artifact_patch"] = true
		picked["tool:export_office"] = true
	}
	if hasAny("mcp", "plugin", "skill") {
		picked["mcp"] = true
		picked["tool:load_skill"] = true
	}

	return picked
}
