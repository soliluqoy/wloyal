package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"solusi/harness/internal/agent"
	"solusi/harness/internal/config"
	"solusi/harness/internal/llm"
	"solusi/harness/internal/mcp"
	"solusi/harness/internal/store"
	"solusi/harness/internal/tools"
	"solusi/harness/internal/vault"
	"solusi/harness/webui"
)

type Server struct {
	cfg     *config.Manager
	store   *store.Store
	llm     *llm.Client
	mcp     *mcp.Host
	vault   *vault.Indexer
	runner  *agent.Runner
	handler http.Handler
}

func New(cfg *config.Manager, st *store.Store, client *llm.Client, mcpHost *mcp.Host, ix *vault.Indexer, runner *agent.Runner) *Server {
	s := &Server{
		cfg:    cfg,
		store:  st,
		llm:    client,
		mcp:    mcpHost,
		vault:  ix,
		runner: runner,
	}
	mux := http.NewServeMux()
	// Health & status
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/runtimes", s.handleRuntimes)

	// Settings
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)

	// Workspaces
	mux.HandleFunc("GET /api/workspaces", s.handleListWorkspaces)
	mux.HandleFunc("POST /api/workspaces", s.handleCreateWorkspace)
	mux.HandleFunc("PUT /api/workspaces/{id}", s.handleUpdateWorkspace)
	mux.HandleFunc("DELETE /api/workspaces/{id}", s.handleDeleteWorkspace)

	// Threads & Messages
	mux.HandleFunc("GET /api/threads", s.handleListThreads)
	mux.HandleFunc("POST /api/threads", s.handleCreateThread)
	mux.HandleFunc("PATCH /api/threads/{id}", s.handleUpdateThread)
	mux.HandleFunc("DELETE /api/threads/{id}", s.handleDeleteThread)
	mux.HandleFunc("GET /api/threads/{id}/messages", s.handleGetMessages)
	mux.HandleFunc("POST /api/threads/{id}/branch", s.handleSwitchBranch)

	// Chat streaming & approvals
	mux.HandleFunc("POST /api/chat/stream", s.handleChatStream)
	mux.HandleFunc("POST /api/chat/stop/{threadId}", s.handleChatStop)
	mux.HandleFunc("POST /api/approvals/{id}", s.handleDecideApproval)

	// Artifacts & exports
	mux.HandleFunc("GET /api/artifacts", s.handleListArtifacts)
	mux.HandleFunc("POST /api/artifacts", s.handleCreateArtifact)
	mux.HandleFunc("PUT /api/artifacts/{id}", s.handleUpdateArtifact)
	mux.HandleFunc("DELETE /api/artifacts/{id}", s.handleDeleteArtifact)
	mux.HandleFunc("GET /api/artifacts/{id}/versions", s.handleListArtifactVersions)
	mux.HandleFunc("GET /api/artifacts/{id}/export", s.handleExportArtifact)

	// Vault & Uploads & Document Source Preview
	mux.HandleFunc("GET /api/vault/{workspaceId}", s.handleListVault)
	mux.HandleFunc("POST /api/vault/{workspaceId}/sync", s.handleSyncVault)
	mux.HandleFunc("POST /api/vault/{workspaceId}/upload", s.handleUploadFile)
	mux.HandleFunc("DELETE /api/vault/doc/{id}", s.handleDeleteVaultDoc)
	mux.HandleFunc("GET /api/docs/page", s.handleDocPagePreview)

	// Memories
	mux.HandleFunc("GET /api/memories", s.handleListMemories)
	mux.HandleFunc("POST /api/memories", s.handleCreateMemory)
	mux.HandleFunc("DELETE /api/memories/{id}", s.handleDeleteMemory)

	// Skills & MCP
	mux.HandleFunc("GET /api/skills", s.handleListSkills)
	mux.HandleFunc("POST /api/skills", s.handleSaveSkill)
	mux.HandleFunc("GET /api/mcp", s.handleListMCP)
	mux.HandleFunc("POST /api/mcp/{name}", s.handleUpsertMCP)
	mux.HandleFunc("DELETE /api/mcp/{name}", s.handleDeleteMCP)
	mux.HandleFunc("POST /api/mcp/reload", s.handleReloadMCP)

	// Embedded Web UI (SPA fallback)
	if dist, err := webui.FS(); err == nil {
		fileServer := http.FileServer(http.FS(dist))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(r.URL.Path)), "/")
			if clean == "" || clean == "." {
				clean = "index.html"
			}
			if _, err := fs.Stat(dist, clean); err != nil {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	s.handler = withLocalCORS(mux)
	return s
}

func (s *Server) Handler() http.Handler { return s.handler }

func withLocalCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if strings.HasPrefix(origin, "http://127.0.0.1") || strings.HasPrefix(origin, "http://localhost") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	llamaOK, llamaMsg := s.llm.CheckLocalHealth(r.Context())
	writeJSON(w, 200, map[string]any{
		"status":       "ok",
		"app":          config.AppName,
		"version":      config.AppVersion,
		"llama_ok":     llamaOK,
		"llama_status": llamaMsg,
		"llama_url":    s.cfg.LlamaURL,
		"model_id":     s.cfg.ModelID,
		"model_label":  s.cfg.ModelLabel,
		"model_family": s.cfg.ModelFamily,
		"offline_mode": s.cfg.IsOffline(),
	})
}

func (s *Server) handleRuntimes(w http.ResponseWriter, r *http.Request) {
	out := map[string]bool{}
	for _, bin := range []string{"node", "npx", "python", "uvx", "bun"} {
		_, err := exec.LookPath(bin)
		out[bin] = err == nil
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.cfg.Get())
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var incoming config.Settings
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		writeErr(w, 400, err)
		return
	}
	updated, err := s.cfg.Update(func(cur *config.Settings) {
		*cur = incoming
	})
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, updated)
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListWorkspaces()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		FolderPath  string `json:"folder_path"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	ws, err := s.store.CreateWorkspace(in.Name, in.FolderPath, in.Description)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if ws.FolderPath != "" {
		go func() { _, _ = s.vault.SyncWorkspace(ws.ID) }()
	}
	writeJSON(w, 201, ws)
}

func (s *Server) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name        string `json:"name"`
		FolderPath  string `json:"folder_path"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	ws, err := s.store.UpdateWorkspace(id, in.Name, in.FolderPath, in.Description)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if ws.FolderPath != "" {
		go func() { _, _ = s.vault.SyncWorkspace(ws.ID) }()
	}
	writeJSON(w, 200, ws)
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteWorkspace(r.PathValue("id")); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleListThreads(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	if wsID == "" {
		wsID = "default"
	}
	list, err := s.store.ListThreads(wsID, r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleCreateThread(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkspaceID string `json:"workspace_id"`
		Title       string `json:"title"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.WorkspaceID == "" {
		in.WorkspaceID = "default"
	}
	t, err := s.store.CreateThread(in.WorkspaceID, in.Title)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, t)
}

func (s *Server) handleUpdateThread(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title  *string `json:"title"`
		Pinned *bool   `json:"pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	t, err := s.store.UpdateThread(r.PathValue("id"), in.Title, in.Pinned, nil)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleDeleteThread(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.runner.Cancel(id)
	if err := s.store.DeleteThread(id); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleGetMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msgs, err := s.store.GetThreadMessages(id)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	approvals, _ := s.store.ListPendingApprovals(id)
	writeJSON(w, 200, map[string]any{"messages": msgs, "approvals": approvals})
}

func (s *Server) handleSwitchBranch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MessageID string `json:"message_id"`
		Delta     int    `json:"delta"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	msgs, err := s.store.SwitchBranch(r.PathValue("id"), in.MessageID, in.Delta)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"messages": msgs})
}

func (s *Server) handleChatStream(w http.ResponseWriter, r *http.Request) {
	var req agent.RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, fmt.Errorf("streaming unsupported"))
		return
	}
	emit := func(evType string, data any) {
		b, _ := json.Marshal(data)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", evType, string(b))
		flusher.Flush()
	}
	if err := s.runner.Run(r.Context(), req, emit); err != nil {
		emit("error", map[string]string{"message": err.Error()})
	}
}

func (s *Server) handleChatStop(w http.ResponseWriter, r *http.Request) {
	s.runner.Cancel(r.PathValue("threadId"))
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDecideApproval(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Approved bool `json:"approved"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := s.runner.ResolveApproval(r.PathValue("id"), in.Approved); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleListArtifacts(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListArtifacts(r.URL.Query().Get("thread_id"), r.URL.Query().Get("workspace_id"))
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleCreateArtifact(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ThreadID    string `json:"thread_id"`
		WorkspaceID string `json:"workspace_id"`
		Title       string `json:"title"`
		Kind        string `json:"kind"`
		Content     string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	a, err := s.store.CreateArtifact(in.ThreadID, in.WorkspaceID, in.Title, in.Kind, in.Content, "Created by user")
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, a)
}

func (s *Server) handleUpdateArtifact(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Summary string `json:"summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	if in.Summary == "" {
		in.Summary = "Edited in canvas"
	}
	a, err := s.store.UpdateArtifact(r.PathValue("id"), in.Title, in.Content, in.Summary)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) handleDeleteArtifact(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteArtifact(r.PathValue("id")); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleListArtifactVersions(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListArtifactVersions(r.PathValue("id"))
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleExportArtifact(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.GetArtifact(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	format := strings.ToLower(r.URL.Query().Get("format"))
	if format == "" {
		format = "md"
	}
	safeName := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "\"", "", "?", "").Replace(a.Title)
	if strings.TrimSpace(safeName) == "" {
		safeName = "solusi-artifact"
	}
	var data []byte
	var contentType string
	switch format {
	case "docx":
		data, err = tools.BuildDOCX(a.Title, a.Content)
		contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case "xlsx":
		data, err = tools.BuildXLSX(a.Title, a.Content)
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "html":
		data = []byte(a.Content)
		contentType = "text/html; charset=utf-8"
	case "csv":
		data = []byte(a.Content)
		contentType = "text/csv; charset=utf-8"
	default:
		format = "md"
		data = []byte(a.Content)
		contentType = "text/markdown; charset=utf-8"
	}
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, safeName, format))
	_, _ = w.Write(data)
}

func (s *Server) handleListVault(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	docs, err := s.store.ListVaultDocs(wsID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"docs": docs, "indexing": s.vault.IsIndexing(wsID)})
}

func (s *Server) handleSyncVault(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	count, err := s.vault.SyncWorkspace(wsID)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	docs, _ := s.store.ListVaultDocs(wsID)
	writeJSON(w, 200, map[string]any{"indexed": count, "docs": docs})
}

func (s *Server) handleUploadFile(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, 400, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	defer file.Close()

	dir := filepath.Join(s.cfg.UploadsDir, wsID)
	_ = os.MkdirAll(dir, 0o755)
	cleanName := filepath.Base(header.Filename)
	dest := filepath.Join(dir, cleanName)
	out, err := os.Create(dest)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	written, err := io.Copy(out, file)
	_ = out.Close()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	doc, _ := s.vault.IndexFile(wsID, dest)
	writeJSON(w, 201, map[string]any{
		"attachment": store.Attachment{Name: cleanName, Path: dest, Size: written, Type: strings.ToLower(filepath.Ext(cleanName))},
		"doc":        doc,
	})
}

func (s *Server) handleDeleteVaultDoc(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteVaultDoc(r.PathValue("id")); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDocPagePreview(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	name := r.URL.Query().Get("name")
	pageNum, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pageNum < 1 {
		pageNum = 1
	}
	ws, _ := s.store.GetWorkspace(wsID)
	folder := ""
	if ws != nil {
		folder = ws.FolderPath
	}
	ec := &tools.ExecContext{WorkspaceID: wsID, WorkspaceFolder: folder, Config: s.cfg, Store: s.store}
	full, err := tools.ResolveReadablePath(ec, name)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	pages, err := tools.ExtractDocumentPages(full)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	if pageNum > len(pages) {
		pageNum = len(pages)
	}
	writeJSON(w, 200, map[string]any{
		"name":        filepath.Base(full),
		"path":        full,
		"page":        pages[pageNum-1],
		"total_pages": len(pages),
	})
}

func (s *Server) handleListMemories(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("workspace_id")
	items, err := s.store.ListMemories(wsID, r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, items)
}

func (s *Server) handleCreateMemory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WorkspaceID string `json:"workspace_id"`
		Category    string `json:"category"`
		Content     string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	m, err := s.store.AddMemory(in.WorkspaceID, in.Category, in.Content)
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 201, m)
}

func (s *Server) handleDeleteMemory(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteMemory(r.PathValue("id")); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, mcp.LoadSkills(s.cfg.SkillsDir))
}

func (s *Server) handleSaveSkill(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Body        string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(w, 400, err)
		return
	}
	name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(in.Name)), "/")
	name = strings.NewReplacer("/", "-", "\\", "-", " ", "-").Replace(name)
	if name == "" {
		writeErr(w, 400, fmt.Errorf("skill name required"))
		return
	}
	dir := filepath.Join(s.cfg.SkillsDir, name)
	_ = os.MkdirAll(dir, 0o755)
	content := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n%s\n", name, strings.TrimSpace(in.Description), strings.TrimSpace(in.Body))
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, mcp.LoadSkills(s.cfg.SkillsDir))
}

func (s *Server) handleListMCP(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.mcp.Statuses())
}

func (s *Server) handleUpsertMCP(w http.ResponseWriter, r *http.Request) {
	var cfg mcp.ServerConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, 400, err)
		return
	}
	if err := s.mcp.UpsertServer(r.PathValue("name"), cfg); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, s.mcp.Statuses())
}

func (s *Server) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	if err := s.mcp.DeleteServer(r.PathValue("name")); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, s.mcp.Statuses())
}

func (s *Server) handleReloadMCP(w http.ResponseWriter, r *http.Request) {
	s.mcp.Reload()
	writeJSON(w, 200, s.mcp.Statuses())
}
