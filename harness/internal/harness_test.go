package internal_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"solusi/harness/internal/agent"
	"solusi/harness/internal/config"
	"solusi/harness/internal/llm"
	"solusi/harness/internal/mcp"
	"solusi/harness/internal/store"
	"solusi/harness/internal/tools"
	"solusi/harness/internal/vault"
)

func setupTestEnv(t *testing.T, llamaURL string) (*config.Manager, *store.Store, *tools.Registry) {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.NewManager(dir, llamaURL)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := tools.NewRegistry()
	tools.RegisterDocTools(reg)
	tools.RegisterArtifactTools(reg)
	tools.RegisterDataTools(reg)
	tools.RegisterResearchTools(reg)
	tools.RegisterWorkspaceTools(reg)
	tools.RegisterMemoryTools(reg)
	tools.RegisterVaultTools(reg)
	mcp.RegisterSkillTool(reg, cfg.SkillsDir)
	return cfg, st, reg
}

func TestStoreBranchTreeAndVaultFTS(t *testing.T) {
	cfg, st, _ := setupTestEnv(t, "http://127.0.0.1:1")
	th, err := st.CreateThread("default", "Test Thread")
	if err != nil {
		t.Fatal(err)
	}
	u1, _ := st.AddMessage(store.Message{ThreadID: th.ID, Role: "user", Content: "Hello"})
	_, _ = st.AddMessage(store.Message{ThreadID: th.ID, ParentID: u1.ID, Role: "assistant", Content: "Branch A"})
	_, _ = st.AddMessage(store.Message{ThreadID: th.ID, ParentID: u1.ID, Role: "assistant", Content: "Branch B"})

	msgs, err := st.GetThreadMessages(th.ID)
	if err != nil || len(msgs) != 2 || msgs[1].Content != "Branch B" || msgs[1].SiblingCnt != 2 {
		t.Fatalf("unexpected active branch: %+v err=%v", msgs, err)
	}
	switched, err := st.SwitchBranch(th.ID, msgs[1].ID, -1)
	if err != nil || switched[1].Content != "Branch A" {
		t.Fatalf("expected Branch A after switch, got %+v err=%v", switched, err)
	}

	// Vault indexing + FTS5
	mdPath := filepath.Join(cfg.DataDir, "notes.md")
	_ = os.WriteFile(mdPath, []byte("# Solusi Q4 Plan\n\nRevenue target is 4.2 million USD driven by enterprise contracts."), 0o644)
	ix := vault.NewIndexer(cfg, st)
	if _, err := ix.IndexFile("default", mdPath); err != nil {
		t.Fatal(err)
	}
	hits, err := st.SearchVaultFTS("default", "enterprise revenue", 5)
	if err != nil || len(hits) == 0 || !strings.Contains(hits[0].Content, "4.2 million") {
		t.Fatalf("expected FTS hit, got %+v err=%v", hits, err)
	}
}

func TestDocxXlsxRoundTripAndSQLAnalyst(t *testing.T) {
	cfg, st, reg := setupTestEnv(t, "http://127.0.0.1:1")
	wsDir := t.TempDir()

	// DOCX round-trip
	docxBytes, err := tools.BuildDOCX("Executive Memo", "## Summary\n\nLaunch **Solusi** on Friday.\n- Ship installer\n- Test offline mode")
	if err != nil {
		t.Fatal(err)
	}
	docxPath := filepath.Join(wsDir, "memo.docx")
	_ = os.WriteFile(docxPath, docxBytes, 0o644)
	pages, err := tools.ExtractDocumentPages(docxPath)
	if err != nil || len(pages) == 0 || !strings.Contains(pages[0].Text, "Launch Solusi on Friday") {
		t.Fatalf("docx round-trip failed: %+v err=%v", pages, err)
	}

	// XLSX round-trip + SQL analyst
	xlsxBytes, err := tools.BuildXLSX("Sales", "Region,Revenue\nNorth,1200\nSouth,800\nNorth,500\n")
	if err != nil {
		t.Fatal(err)
	}
	xlsxPath := filepath.Join(wsDir, "sales.xlsx")
	_ = os.WriteFile(xlsxPath, xlsxBytes, 0o644)

	ec := &tools.ExecContext{WorkspaceID: "default", WorkspaceFolder: wsDir, Config: cfg, Store: st}
	inspectOut, err := reg.Execute(context.Background(), ec, "data_inspect", `{"path":"sales.xlsx"}`)
	if err != nil || !strings.Contains(inspectOut, "sales") {
		t.Fatalf("data_inspect failed: %s err=%v", inspectOut, err)
	}
	sqlOut, err := reg.Execute(context.Background(), ec, "data_sql_query", `{"path":"sales.xlsx","sql":"SELECT region, SUM(revenue) AS total FROM sales GROUP BY region ORDER BY total DESC"}`)
	if err != nil || !strings.Contains(sqlOut, "1700") || !strings.Contains(sqlOut, "800") {
		t.Fatalf("data_sql_query failed: %s err=%v", sqlOut, err)
	}
	if _, err := reg.Execute(context.Background(), ec, "data_sql_query", `{"path":"sales.xlsx","sql":"DROP TABLE sales"}`); err == nil {
		t.Fatal("expected DROP TABLE to be rejected")
	}
}

func TestSandboxAndOfflineLockAndSkills(t *testing.T) {
	cfg, st, reg := setupTestEnv(t, "http://127.0.0.1:1")
	wsDir := t.TempDir()
	if _, err := tools.SafeWorkspacePath(wsDir, "..\\outside.txt"); err == nil {
		t.Fatal("expected path traversal to be blocked")
	}
	if _, err := tools.SafeWorkspacePath(wsDir, "sub/ok.txt"); err != nil {
		t.Fatalf("expected valid subpath to pass: %v", err)
	}

	// Default offline mode is false (web enabled)
	if cfg.IsOffline() {
		t.Fatal("expected offline_mode default false")
	}
	_, _ = cfg.Update(func(s *config.Settings) { s.OfflineMode = true })
	ec := &tools.ExecContext{WorkspaceID: "default", Config: cfg, Store: st}
	if _, err := reg.Execute(context.Background(), ec, "web_search", `{"query":"test"}`); err == nil || !strings.Contains(err.Error(), "Offline Privacy Lock") {
		t.Fatalf("expected offline lock error, got %v", err)
	}

	skills := mcp.LoadSkills(cfg.SkillsDir)
	if len(skills) < 5 {
		t.Fatalf("expected 5 default skills, got %d", len(skills))
	}
}

func TestAgentLoopMockToolCall(t *testing.T) {
	var turn atomic.Int32
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		n := turn.Add(1)
		if n == 1 {
			chunk := map[string]any{
				"choices": []any{map[string]any{
					"delta": map[string]any{
						"reasoning_content": "Creating artifact first.",
						"tool_calls": []any{map[string]any{
							"index": 0, "id": "call_1", "type": "function",
							"function": map[string]any{
								"name":      "artifact_create",
								"arguments": `{"title":"Brief","kind":"markdown","content":"# Hello Solusi"}`,
							},
						}},
					},
				}},
			}
			b, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
		} else {
			chunk := map[string]any{
				"choices": []any{map[string]any{
					"delta": map[string]any{"content": "Done! Check the Brief artifact."},
				}},
			}
			b, _ := json.Marshal(chunk)
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
		}
		fl.Flush()
	}))
	defer mockSrv.Close()

	cfg, st, reg := setupTestEnv(t, mockSrv.URL)
	client := llm.NewClient(cfg)
	runner := agent.NewRunner(cfg, st, client, reg)
	th, _ := st.CreateThread("default", "New Conversation")

	// Verify smart auto tool selection keeps plain chat at 0 tools.
	if got := agent.SelectToolPlugins("auto", "hello there!", false, nil, cfg.Get()); len(got) != 0 {
		t.Fatalf("expected 0 tools for plain greeting, got %v", got)
	}
	if got := agent.SelectToolPlugins("auto", "summarize my pdf contract", false, nil, cfg.Get()); !got["documents"] || !got["vault"] {
		t.Fatalf("expected documents+vault for pdf prompt, got %v", got)
	}

	var events []string
	err := runner.Run(context.Background(), agent.RunRequest{
		ThreadID: th.ID,
		Content:  "Write a short brief artifact",
	}, func(evType string, data any) {
		events = append(events, evType)
	})
	if err != nil {
		t.Fatalf("runner error: %v", err)
	}
	arts, _ := st.ListArtifacts(th.ID, "")
	if len(arts) != 1 || arts[0].Title != "Brief" {
		t.Fatalf("expected artifact created by agent, got %+v", arts)
	}
	msgs, _ := st.GetThreadMessages(th.ID)
	if len(msgs) != 2 || !strings.Contains(msgs[1].Content, "Done!") || msgs[1].Reasoning == "" {
		t.Fatalf("unexpected persisted messages: %+v", msgs)
	}
	if !strings.Contains(strings.Join(events, ","), "tool_end") || !strings.Contains(strings.Join(events, ","), "artifact") {
		t.Fatalf("missing expected SSE events: %v", events)
	}
}

func TestPrefixImmutabilityAndStickyToolUnion(t *testing.T) {
	cfg, _, reg := setupTestEnv(t, "http://127.0.0.1:1")
	s := cfg.Get()

	// System prompt must stay byte-identical even when memories / vault docs / offline mode change.
	p1 := agent.BuildSystemPrompt(s, &store.Workspace{FolderPath: "C:\\a"}, nil, nil, nil, false)
	s2 := s
	s2.OfflineMode = true
	p2 := agent.BuildSystemPrompt(s2, &store.Workspace{FolderPath: "C:\\b"}, []store.MemoryItem{{Content: "likes short replies"}}, []store.VaultDoc{{Name: "report.pdf"}}, nil, true)
	if p1 != p2 {
		t.Fatalf("expected immutable system prompt across dynamic context changes:\n%q\nvs\n%q", p1, p2)
	}

	// Sticky union keeps documents+vault tools active on follow-up turn so prefix cache stays hot.
	hist := []store.Message{
		{Role: "user", Content: "summarize my pdf contract"},
		{Role: "assistant", Content: "Here is the summary."},
		{Role: "user", Content: "what does clause 4 say?"},
	}
	picked := agent.UnionThreadToolPlugins("auto", hist, nil, s)
	if !picked["documents"] || !picked["vault"] {
		t.Fatalf("expected sticky documents+vault on follow-up turn, got %v", picked)
	}

	// Tool definitions must be deterministically sorted by name.
	defs := reg.FilteredDefinitions(s, picked)
	for i := 1; i < len(defs); i++ {
		if defs[i-1].Function.Name > defs[i].Function.Name {
			t.Fatalf("expected sorted tool defs, got %s before %s", defs[i-1].Function.Name, defs[i].Function.Name)
		}
	}
}

func TestModelFamilyRequestParams(t *testing.T) {
	var captured map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&captured)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	cfg, _, _ := setupTestEnv(t, srv.URL)
	client := llm.NewClient(cfg)
	tools := []llm.ToolDefinition{{Type: "function", Function: llm.FunctionDefinition{Name: "ping", Description: "ping"}}}

	// 1. Nanbeige4.3-3B with thinking + tools
	cfg.SetLocalModel("nanbeige-4.3-3b-q6", "nanbeige-4.3-3b-q6", "Nanbeige4.3-3B (Q6_K)", "nanbeige")
	captured = nil
	if _, err := client.StreamChat(context.Background(), []llm.ChatMessage{{Role: "user", Content: "hi"}}, tools, true, nil); err != nil {
		t.Fatalf("nanbeige stream error: %v", err)
	}
	if captured["presence_penalty"] != float64(0) {
		t.Fatalf("expected nanbeige presence_penalty=0, got %v", captured["presence_penalty"])
	}
	ctk, _ := captured["chat_template_kwargs"].(map[string]any)
	if ctk["enable_thinking"] != true || ctk["preserve_thinking"] != true || ctk["tool_call_format"] != "xml" {
		t.Fatalf("unexpected nanbeige chat_template_kwargs: %#v", ctk)
	}
	if _, hasEffort := ctk["reasoning_effort"]; hasEffort {
		t.Fatalf("nanbeige must not send reasoning_effort, got %#v", ctk)
	}

	// 2. Loyal 6GB with thinking + tools
	cfg.SetLocalModel("loyal-6gb", "loyal", "Loyal 6GB", "loyal")
	captured = nil
	if _, err := client.StreamChat(context.Background(), []llm.ChatMessage{{Role: "user", Content: "hi"}}, tools, true, nil); err != nil {
		t.Fatalf("loyal stream error: %v", err)
	}
	if captured["presence_penalty"] != float64(1.5) {
		t.Fatalf("expected loyal presence_penalty=1.5, got %v", captured["presence_penalty"])
	}
	ctk, _ = captured["chat_template_kwargs"].(map[string]any)
	if ctk["enable_thinking"] != true || ctk["reasoning_effort"] != "low" {
		t.Fatalf("unexpected loyal chat_template_kwargs: %#v", ctk)
	}
}
