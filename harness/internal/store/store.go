package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

type Workspace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	FolderPath  string `json:"folder_path"`
	Description string `json:"description"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type Thread struct {
	ID           string `json:"id"`
	WorkspaceID  string `json:"workspace_id"`
	Title        string `json:"title"`
	Pinned       bool   `json:"pinned"`
	ActiveLeafID string `json:"active_leaf_id"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

type ToolCallRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result,omitempty"`
	IsError   bool   `json:"is_error,omitempty"`
	Status    string `json:"status,omitempty"` // running | done | error
}

type StepItem struct {
	Title  string `json:"title"`
	Status string `json:"status"` // pending | in_progress | done | failed | skipped
}

type Attachment struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Type string `json:"type"`
}

type Message struct {
	ID          string           `json:"id"`
	ThreadID    string           `json:"thread_id"`
	ParentID    string           `json:"parent_id"`
	Role        string           `json:"role"` // user | assistant | tool | compaction
	Content     string           `json:"content"`
	Reasoning   string           `json:"reasoning,omitempty"`
	ToolCalls   []ToolCallRecord `json:"tool_calls,omitempty"`
	ToolCallID  string           `json:"tool_call_id,omitempty"`
	ToolName    string           `json:"tool_name,omitempty"`
	Steps       []StepItem       `json:"steps,omitempty"`
	Attachments []Attachment     `json:"attachments,omitempty"`
	CreatedAt   int64            `json:"created_at"`
	SiblingCnt  int              `json:"sibling_count,omitempty"`
	SiblingIdx  int              `json:"sibling_index,omitempty"`
}

type Artifact struct {
	ID          string `json:"id"`
	ThreadID    string `json:"thread_id"`
	WorkspaceID string `json:"workspace_id"`
	Title       string `json:"title"`
	Kind        string `json:"kind"` // markdown | table | html | mermaid | code
	Content     string `json:"content"`
	Version     int    `json:"version"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type ArtifactVersion struct {
	ID         string `json:"id"`
	ArtifactID string `json:"artifact_id"`
	Version    int    `json:"version"`
	Content    string `json:"content"`
	Summary    string `json:"summary"`
	CreatedAt  int64  `json:"created_at"`
}

type MemoryItem struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"` // empty = global
	Category    string `json:"category"`     // preference | fact | glossary | note
	Content     string `json:"content"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type Approval struct {
	ID        string `json:"id"`
	ThreadID  string `json:"thread_id"`
	ToolName  string `json:"tool_name"`
	Summary   string `json:"summary"`
	Payload   string `json:"payload"`
	Status    string `json:"status"` // pending | approved | denied
	CreatedAt int64  `json:"created_at"`
	DecidedAt int64  `json:"decided_at"`
}

type VaultDoc struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Ext         string `json:"ext"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"mod_time"`
	PageCount   int    `json:"page_count"`
	ChunkCount  int    `json:"chunk_count"`
	IndexedAt   int64  `json:"indexed_at"`
}

type VaultChunk struct {
	ID         int64     `json:"id"`
	DocID      string    `json:"doc_id"`
	DocName    string    `json:"doc_name"`
	DocPath    string    `json:"doc_path"`
	Page       int       `json:"page"`
	Heading    string    `json:"heading"`
	Content    string    `json:"content"`
	Embedding  []float32 `json:"-"`
	Score      float64   `json:"score"`
}

type Store struct {
	db *sql.DB
	mu sync.Mutex
}

func Open(dbPath string) (*Store, error) {
	dsn := dbPath
	if dbPath != ":memory:" {
		dsn = dbPath + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite single-writer safety
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS workspaces (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			folder_path TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS threads (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			title TEXT NOT NULL,
			pinned INTEGER NOT NULL DEFAULT 0,
			active_leaf_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			parent_id TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			reasoning TEXT NOT NULL DEFAULT '',
			tool_calls_json TEXT NOT NULL DEFAULT '[]',
			tool_call_id TEXT NOT NULL DEFAULT '',
			tool_name TEXT NOT NULL DEFAULT '',
			steps_json TEXT NOT NULL DEFAULT '[]',
			attachments_json TEXT NOT NULL DEFAULT '[]',
			created_at INTEGER NOT NULL,
			FOREIGN KEY(thread_id) REFERENCES threads(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_messages_thread ON messages(thread_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_messages_parent ON messages(thread_id, parent_id);`,
		`CREATE TABLE IF NOT EXISTS artifacts (
			id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			title TEXT NOT NULL,
			kind TEXT NOT NULL,
			content TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS artifact_versions (
			id TEXT PRIMARY KEY,
			artifact_id TEXT NOT NULL,
			version INTEGER NOT NULL,
			content TEXT NOT NULL,
			summary TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			FOREIGN KEY(artifact_id) REFERENCES artifacts(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS memories (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL DEFAULT 'note',
			content TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS approvals (
			id TEXT PRIMARY KEY,
			thread_id TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			summary TEXT NOT NULL,
			payload TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			created_at INTEGER NOT NULL,
			decided_at INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS vault_docs (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			path TEXT NOT NULL,
			ext TEXT NOT NULL,
			size INTEGER NOT NULL,
			mod_time INTEGER NOT NULL,
			page_count INTEGER NOT NULL DEFAULT 1,
			chunk_count INTEGER NOT NULL DEFAULT 0,
			indexed_at INTEGER NOT NULL,
			UNIQUE(workspace_id, path)
		);`,
		`CREATE TABLE IF NOT EXISTS vault_chunks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			doc_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			page INTEGER NOT NULL DEFAULT 1,
			heading TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL,
			embedding_json TEXT NOT NULL DEFAULT '',
			FOREIGN KEY(doc_id) REFERENCES vault_docs(id) ON DELETE CASCADE
		);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS vault_chunks_fts USING fts5(
			content,
			heading,
			content='vault_chunks',
			content_rowid='id',
			tokenize='porter unicode61'
		);`,
		`CREATE TRIGGER IF NOT EXISTS vault_chunks_ai AFTER INSERT ON vault_chunks BEGIN
			INSERT INTO vault_chunks_fts(rowid, content, heading) VALUES (new.id, new.content, new.heading);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS vault_chunks_ad AFTER DELETE ON vault_chunks BEGIN
			INSERT INTO vault_chunks_fts(vault_chunks_fts, rowid, content, heading) VALUES('delete', old.id, old.content, old.heading);
		END;`,
		`CREATE TRIGGER IF NOT EXISTS vault_chunks_au AFTER UPDATE ON vault_chunks BEGIN
			INSERT INTO vault_chunks_fts(vault_chunks_fts, rowid, content, heading) VALUES('delete', old.id, old.content, old.heading);
			INSERT INTO vault_chunks_fts(rowid, content, heading) VALUES (new.id, new.content, new.heading);
		END;`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("migrate %q: %w", q[:min(48, len(q))], err)
		}
	}
	return s.ensureDefaultWorkspace()
}

func (s *Store) ensureDefaultWorkspace() error {
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM workspaces`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		now := time.Now().UnixMilli()
		_, err := s.db.Exec(
			`INSERT INTO workspaces(id, name, folder_path, description, created_at, updated_at) VALUES(?,?,?,?,?,?)`,
			"default", "Personal Workspace", "", "Default Solusi workspace for documents and research.", now, now,
		)
		return err
	}
	return nil
}

// --- Workspaces ---

func (s *Store) ListWorkspaces() ([]Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, name, folder_path, description, created_at, updated_at FROM workspaces ORDER BY CASE WHEN id='default' THEN 0 ELSE 1 END, updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Workspace{}
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.FolderPath, &w.Description, &w.CreatedAt, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Store) GetWorkspace(id string) (*Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var w Workspace
	err := s.db.QueryRow(`SELECT id, name, folder_path, description, created_at, updated_at FROM workspaces WHERE id=?`, id).
		Scan(&w.ID, &w.Name, &w.FolderPath, &w.Description, &w.CreatedAt, &w.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (s *Store) CreateWorkspace(name, folderPath, description string) (*Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	w := &Workspace{
		ID:          uuid.NewString(),
		Name:        strings.TrimSpace(name),
		FolderPath:  strings.TrimSpace(folderPath),
		Description: strings.TrimSpace(description),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if w.Name == "" {
		w.Name = "Untitled Workspace"
	}
	_, err := s.db.Exec(`INSERT INTO workspaces(id, name, folder_path, description, created_at, updated_at) VALUES(?,?,?,?,?,?)`,
		w.ID, w.Name, w.FolderPath, w.Description, w.CreatedAt, w.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (s *Store) UpdateWorkspace(id, name, folderPath, description string) (*Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	_, err := s.db.Exec(`UPDATE workspaces SET name=?, folder_path=?, description=?, updated_at=? WHERE id=?`,
		strings.TrimSpace(name), strings.TrimSpace(folderPath), strings.TrimSpace(description), now, id)
	if err != nil {
		return nil, err
	}
	var w Workspace
	err = s.db.QueryRow(`SELECT id, name, folder_path, description, created_at, updated_at FROM workspaces WHERE id=?`, id).
		Scan(&w.ID, &w.Name, &w.FolderPath, &w.Description, &w.CreatedAt, &w.UpdatedAt)
	return &w, err
}

func (s *Store) DeleteWorkspace(id string) error {
	if id == "default" {
		return errors.New("cannot delete default workspace")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM workspaces WHERE id=?`, id)
	return err
}

// --- Threads ---

func (s *Store) ListThreads(workspaceID, query string) ([]Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	q := strings.TrimSpace(query)
	if q != "" {
		like := "%" + q + "%"
		rows, err = s.db.Query(`SELECT id, workspace_id, title, pinned, active_leaf_id, created_at, updated_at FROM threads WHERE workspace_id=? AND title LIKE ? ORDER BY pinned DESC, updated_at DESC`, workspaceID, like)
	} else {
		rows, err = s.db.Query(`SELECT id, workspace_id, title, pinned, active_leaf_id, created_at, updated_at FROM threads WHERE workspace_id=? ORDER BY pinned DESC, updated_at DESC`, workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Thread{}
	for rows.Next() {
		var t Thread
		var pin int
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.Title, &pin, &t.ActiveLeafID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Pinned = pin != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetThread(id string) (*Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var t Thread
	var pin int
	err := s.db.QueryRow(`SELECT id, workspace_id, title, pinned, active_leaf_id, created_at, updated_at FROM threads WHERE id=?`, id).
		Scan(&t.ID, &t.WorkspaceID, &t.Title, &pin, &t.ActiveLeafID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.Pinned = pin != 0
	return &t, nil
}

func (s *Store) CreateThread(workspaceID, title string) (*Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if strings.TrimSpace(title) == "" {
		title = "New Conversation"
	}
	t := &Thread{
		ID:          uuid.NewString(),
		WorkspaceID: workspaceID,
		Title:       strings.TrimSpace(title),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_, err := s.db.Exec(`INSERT INTO threads(id, workspace_id, title, pinned, active_leaf_id, created_at, updated_at) VALUES(?,?,?,0,'',?,?)`,
		t.ID, t.WorkspaceID, t.Title, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

func (s *Store) UpdateThread(id string, title *string, pinned *bool, activeLeaf *string) (*Thread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if title != nil {
		if _, err := s.db.Exec(`UPDATE threads SET title=?, updated_at=? WHERE id=?`, strings.TrimSpace(*title), now, id); err != nil {
			return nil, err
		}
	}
	if pinned != nil {
		p := 0
		if *pinned {
			p = 1
		}
		if _, err := s.db.Exec(`UPDATE threads SET pinned=?, updated_at=? WHERE id=?`, p, now, id); err != nil {
			return nil, err
		}
	}
	if activeLeaf != nil {
		if _, err := s.db.Exec(`UPDATE threads SET active_leaf_id=?, updated_at=? WHERE id=?`, *activeLeaf, now, id); err != nil {
			return nil, err
		}
	}
	var t Thread
	var pin int
	err := s.db.QueryRow(`SELECT id, workspace_id, title, pinned, active_leaf_id, created_at, updated_at FROM threads WHERE id=?`, id).
		Scan(&t.ID, &t.WorkspaceID, &t.Title, &pin, &t.ActiveLeafID, &t.CreatedAt, &t.UpdatedAt)
	t.Pinned = pin != 0
	return &t, err
}

func (s *Store) DeleteThread(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM threads WHERE id=?`, id)
	return err
}

// --- Messages (pi-style Branchable Tree) ---

func (s *Store) AddMessage(m Message) (*Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	if m.CreatedAt == 0 {
		m.CreatedAt = time.Now().UnixMilli()
	}
	tcJSON, _ := json.Marshal(nonNilSlice(m.ToolCalls))
	stJSON, _ := json.Marshal(nonNilSlice(m.Steps))
	atJSON, _ := json.Marshal(nonNilSlice(m.Attachments))
	_, err := s.db.Exec(
		`INSERT INTO messages(id, thread_id, parent_id, role, content, reasoning, tool_calls_json, tool_call_id, tool_name, steps_json, attachments_json, created_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.ID, m.ThreadID, m.ParentID, m.Role, m.Content, m.Reasoning, string(tcJSON), m.ToolCallID, m.ToolName, string(stJSON), string(atJSON), m.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`UPDATE threads SET active_leaf_id=?, updated_at=? WHERE id=?`, m.ID, m.CreatedAt, m.ThreadID)
	return &m, nil
}

func (s *Store) UpdateMessage(m Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tcJSON, _ := json.Marshal(nonNilSlice(m.ToolCalls))
	stJSON, _ := json.Marshal(nonNilSlice(m.Steps))
	_, err := s.db.Exec(
		`UPDATE messages SET content=?, reasoning=?, tool_calls_json=?, steps_json=? WHERE id=?`,
		m.Content, m.Reasoning, string(tcJSON), string(stJSON), m.ID,
	)
	return err
}

func scanMessage(rows *sql.Rows) (Message, error) {
	var m Message
	var tcJSON, stJSON, atJSON string
	err := rows.Scan(&m.ID, &m.ThreadID, &m.ParentID, &m.Role, &m.Content, &m.Reasoning, &tcJSON, &m.ToolCallID, &m.ToolName, &stJSON, &atJSON, &m.CreatedAt)
	if err != nil {
		return m, err
	}
	_ = json.Unmarshal([]byte(tcJSON), &m.ToolCalls)
	_ = json.Unmarshal([]byte(stJSON), &m.Steps)
	_ = json.Unmarshal([]byte(atJSON), &m.Attachments)
	return m, nil
}

// GetThreadMessages returns the active linear branch from root to active_leaf_id (plus sibling counts for tree branching).
func (s *Store) GetThreadMessages(threadID string) ([]Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var leafID string
	_ = s.db.QueryRow(`SELECT active_leaf_id FROM threads WHERE id=?`, threadID).Scan(&leafID)

	rows, err := s.db.Query(`SELECT id, thread_id, parent_id, role, content, reasoning, tool_calls_json, tool_call_id, tool_name, steps_json, attachments_json, created_at FROM messages WHERE thread_id=? ORDER BY created_at ASC`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[string]Message{}
	children := map[string][]string{}
	var all []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		byID[m.ID] = m
		children[m.ParentID] = append(children[m.ParentID], m.ID)
		all = append(all, m)
	}
	if len(all) == 0 {
		return []Message{}, nil
	}
	if _, ok := byID[leafID]; !ok {
		leafID = all[len(all)-1].ID
	}

	// Walk back from leaf to root.
	var path []Message
	cur := leafID
	seen := map[string]bool{}
	for cur != "" && !seen[cur] {
		seen[cur] = true
		m, ok := byID[cur]
		if !ok {
			break
		}
		sibs := children[m.ParentID]
		m.SiblingCnt = len(sibs)
		for i, sid := range sibs {
			if sid == m.ID {
				m.SiblingIdx = i
				break
			}
		}
		path = append(path, m)
		cur = m.ParentID
	}
	// Reverse path.
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path, nil
}

// SwitchBranch moves active_leaf_id to the deepest descendant of the sibling at messageID's parent + delta (-1 or +1).
func (s *Store) SwitchBranch(threadID, messageID string, delta int) ([]Message, error) {
	s.mu.Lock()
	var parentID string
	err := s.db.QueryRow(`SELECT parent_id FROM messages WHERE id=? AND thread_id=?`, messageID, threadID).Scan(&parentID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id FROM messages WHERE thread_id=? AND parent_id=? ORDER BY created_at ASC`, threadID, parentID)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	var sibs []string
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		sibs = append(sibs, id)
	}
	rows.Close()
	idx := 0
	for i, id := range sibs {
		if id == messageID {
			idx = i
			break
		}
	}
	targetIdx := (idx + delta + len(sibs)) % len(sibs)
	cur := sibs[targetIdx]
	// Walk down to newest leaf under cur.
	for {
		var next string
		err := s.db.QueryRow(`SELECT id FROM messages WHERE thread_id=? AND parent_id=? ORDER BY created_at DESC LIMIT 1`, threadID, cur).Scan(&next)
		if err != nil || next == "" {
			break
		}
		cur = next
	}
	_, _ = s.db.Exec(`UPDATE threads SET active_leaf_id=?, updated_at=? WHERE id=?`, cur, time.Now().UnixMilli(), threadID)
	s.mu.Unlock()
	return s.GetThreadMessages(threadID)
}

// --- Artifacts ---

func (s *Store) ListArtifacts(threadID, workspaceID string) ([]Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	if threadID != "" {
		rows, err = s.db.Query(`SELECT id, thread_id, workspace_id, title, kind, content, version, created_at, updated_at FROM artifacts WHERE thread_id=? ORDER BY updated_at DESC`, threadID)
	} else {
		rows, err = s.db.Query(`SELECT id, thread_id, workspace_id, title, kind, content, version, created_at, updated_at FROM artifacts WHERE workspace_id=? ORDER BY updated_at DESC`, workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artifact{}
	for rows.Next() {
		var a Artifact
		if err := rows.Scan(&a.ID, &a.ThreadID, &a.WorkspaceID, &a.Title, &a.Kind, &a.Content, &a.Version, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetArtifact(id string) (*Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var a Artifact
	err := s.db.QueryRow(`SELECT id, thread_id, workspace_id, title, kind, content, version, created_at, updated_at FROM artifacts WHERE id=?`, id).
		Scan(&a.ID, &a.ThreadID, &a.WorkspaceID, &a.Title, &a.Kind, &a.Content, &a.Version, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) CreateArtifact(threadID, workspaceID, title, kind, content, summary string) (*Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if kind == "" {
		kind = "markdown"
	}
	a := &Artifact{
		ID:          uuid.NewString(),
		ThreadID:    threadID,
		WorkspaceID: workspaceID,
		Title:       title,
		Kind:        kind,
		Content:     content,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_, err := s.db.Exec(`INSERT INTO artifacts(id, thread_id, workspace_id, title, kind, content, version, created_at, updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		a.ID, a.ThreadID, a.WorkspaceID, a.Title, a.Kind, a.Content, a.Version, a.CreatedAt, a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`INSERT INTO artifact_versions(id, artifact_id, version, content, summary, created_at) VALUES(?,?,?,?,?,?)`,
		uuid.NewString(), a.ID, 1, a.Content, summary, now)
	return a, nil
}

func (s *Store) UpdateArtifact(id, title, content, summary string) (*Artifact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var a Artifact
	err := s.db.QueryRow(`SELECT id, thread_id, workspace_id, title, kind, content, version, created_at, updated_at FROM artifacts WHERE id=?`, id).
		Scan(&a.ID, &a.ThreadID, &a.WorkspaceID, &a.Title, &a.Kind, &a.Content, &a.Version, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(title) != "" {
		a.Title = title
	}
	a.Content = content
	a.Version++
	a.UpdatedAt = time.Now().UnixMilli()
	_, err = s.db.Exec(`UPDATE artifacts SET title=?, content=?, version=?, updated_at=? WHERE id=?`,
		a.Title, a.Content, a.Version, a.UpdatedAt, a.ID)
	if err != nil {
		return nil, err
	}
	_, _ = s.db.Exec(`INSERT INTO artifact_versions(id, artifact_id, version, content, summary, created_at) VALUES(?,?,?,?,?,?)`,
		uuid.NewString(), a.ID, a.Version, a.Content, summary, a.UpdatedAt)
	return &a, nil
}

func (s *Store) ListArtifactVersions(artifactID string) ([]ArtifactVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, artifact_id, version, content, summary, created_at FROM artifact_versions WHERE artifact_id=? ORDER BY version ASC`, artifactID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArtifactVersion{}
	for rows.Next() {
		var v ArtifactVersion
		if err := rows.Scan(&v.ID, &v.ArtifactID, &v.Version, &v.Content, &v.Summary, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) DeleteArtifact(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM artifacts WHERE id=?`, id)
	return err
}

// --- Memory ---

func (s *Store) AddMemory(workspaceID, category, content string) (*MemoryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if category == "" {
		category = "note"
	}
	m := &MemoryItem{
		ID:          uuid.NewString(),
		WorkspaceID: workspaceID,
		Category:    category,
		Content:     strings.TrimSpace(content),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	_, err := s.db.Exec(`INSERT INTO memories(id, workspace_id, category, content, created_at, updated_at) VALUES(?,?,?,?,?,?)`,
		m.ID, m.WorkspaceID, m.Category, m.Content, m.CreatedAt, m.UpdatedAt)
	return m, err
}

func (s *Store) ListMemories(workspaceID, query string) ([]MemoryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := strings.TrimSpace(query)
	var rows *sql.Rows
	var err error
	if q != "" {
		like := "%" + q + "%"
		rows, err = s.db.Query(`SELECT id, workspace_id, category, content, created_at, updated_at FROM memories WHERE (workspace_id='' OR workspace_id=?) AND content LIKE ? ORDER BY updated_at DESC LIMIT 50`, workspaceID, like)
	} else {
		rows, err = s.db.Query(`SELECT id, workspace_id, category, content, created_at, updated_at FROM memories WHERE (workspace_id='' OR workspace_id=?) ORDER BY updated_at DESC LIMIT 50`, workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MemoryItem{}
	for rows.Next() {
		var m MemoryItem
		if err := rows.Scan(&m.ID, &m.WorkspaceID, &m.Category, &m.Content, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DeleteMemory(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM memories WHERE id=?`, id)
	return err
}

// --- Approvals ---

func (s *Store) CreateApproval(threadID, toolName, summary, payload string) (*Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &Approval{
		ID:        uuid.NewString(),
		ThreadID:  threadID,
		ToolName:  toolName,
		Summary:   summary,
		Payload:   payload,
		Status:    "pending",
		CreatedAt: time.Now().UnixMilli(),
	}
	_, err := s.db.Exec(`INSERT INTO approvals(id, thread_id, tool_name, summary, payload, status, created_at, decided_at) VALUES(?,?,?,?,?,'pending',?,0)`,
		a.ID, a.ThreadID, a.ToolName, a.Summary, a.Payload, a.CreatedAt)
	return a, err
}

func (s *Store) DecideApproval(id, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE approvals SET status=?, decided_at=? WHERE id=?`, status, time.Now().UnixMilli(), id)
	return err
}

func (s *Store) ListPendingApprovals(threadID string) ([]Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, thread_id, tool_name, summary, payload, status, created_at, decided_at FROM approvals WHERE thread_id=? AND status='pending' ORDER BY created_at ASC`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Approval{}
	for rows.Next() {
		var a Approval
		if err := rows.Scan(&a.ID, &a.ThreadID, &a.ToolName, &a.Summary, &a.Payload, &a.Status, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// --- Vault ---

func (s *Store) ListVaultDocs(workspaceID string) ([]VaultDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, workspace_id, name, path, ext, size, mod_time, page_count, chunk_count, indexed_at FROM vault_docs WHERE workspace_id=? ORDER BY indexed_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VaultDoc{}
	for rows.Next() {
		var d VaultDoc
		if err := rows.Scan(&d.ID, &d.WorkspaceID, &d.Name, &d.Path, &d.Ext, &d.Size, &d.ModTime, &d.PageCount, &d.ChunkCount, &d.IndexedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetVaultDocByPath(workspaceID, path string) (*VaultDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d VaultDoc
	err := s.db.QueryRow(`SELECT id, workspace_id, name, path, ext, size, mod_time, page_count, chunk_count, indexed_at FROM vault_docs WHERE workspace_id=? AND path=?`, workspaceID, path).
		Scan(&d.ID, &d.WorkspaceID, &d.Name, &d.Path, &d.Ext, &d.Size, &d.ModTime, &d.PageCount, &d.ChunkCount, &d.IndexedAt)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) UpsertVaultDoc(doc VaultDoc, chunks []VaultChunk) (*VaultDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if doc.ID == "" {
		doc.ID = uuid.NewString()
	}
	// Preserve ID if replacing existing path.
	var existingID string
	if err := tx.QueryRow(`SELECT id FROM vault_docs WHERE workspace_id=? AND path=?`, doc.WorkspaceID, doc.Path).Scan(&existingID); err == nil && existingID != "" {
		doc.ID = existingID
		if _, err := tx.Exec(`DELETE FROM vault_chunks WHERE doc_id=?`, doc.ID); err != nil {
			return nil, err
		}
	}
	doc.ChunkCount = len(chunks)
	doc.IndexedAt = time.Now().UnixMilli()

	_, err = tx.Exec(`INSERT INTO vault_docs(id, workspace_id, name, path, ext, size, mod_time, page_count, chunk_count, indexed_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(workspace_id, path) DO UPDATE SET name=excluded.name, ext=excluded.ext, size=excluded.size, mod_time=excluded.mod_time, page_count=excluded.page_count, chunk_count=excluded.chunk_count, indexed_at=excluded.indexed_at`,
		doc.ID, doc.WorkspaceID, doc.Name, doc.Path, doc.Ext, doc.Size, doc.ModTime, doc.PageCount, doc.ChunkCount, doc.IndexedAt)
	if err != nil {
		return nil, err
	}

	stmt, err := tx.Prepare(`INSERT INTO vault_chunks(doc_id, workspace_id, page, heading, content, embedding_json) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	for _, ch := range chunks {
		emb := ""
		if len(ch.Embedding) > 0 {
			if b, err := json.Marshal(ch.Embedding); err == nil {
				emb = string(b)
			}
		}
		if _, err := stmt.Exec(doc.ID, doc.WorkspaceID, ch.Page, ch.Heading, ch.Content, emb); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &doc, nil
}

func (s *Store) DeleteVaultDoc(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM vault_docs WHERE id=?`, id)
	return err
}

func sanitizeFTSQuery(q string) string {
	fields := strings.Fields(q)
	var clean []string
	for _, f := range fields {
		f = strings.Trim(f, `"'()*:^+-~.,;!?[]{}`)
		if len(f) > 0 {
			clean = append(clean, `"`+strings.ReplaceAll(f, `"`, `""`)+`"`)
		}
	}
	if len(clean) == 0 {
		return ""
	}
	return strings.Join(clean, " OR ")
}

func (s *Store) SearchVaultFTS(workspaceID, query string, limit int) ([]VaultChunk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 {
		limit = 8
	}
	ftsQ := sanitizeFTSQuery(query)
	if ftsQ == "" {
		return []VaultChunk{}, nil
	}
	rows, err := s.db.Query(`
		SELECT c.id, c.doc_id, d.name, d.path, c.page, c.heading, c.content, -bm25(vault_chunks_fts) AS score
		FROM vault_chunks_fts
		JOIN vault_chunks c ON c.id = vault_chunks_fts.rowid
		JOIN vault_docs d ON d.id = c.doc_id
		WHERE vault_chunks_fts MATCH ? AND c.workspace_id = ?
		ORDER BY score DESC
		LIMIT ?`, ftsQ, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VaultChunk{}
	for rows.Next() {
		var c VaultChunk
		if err := rows.Scan(&c.ID, &c.DocID, &c.DocName, &c.DocPath, &c.Page, &c.Heading, &c.Content, &c.Score); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func nonNilSlice[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
