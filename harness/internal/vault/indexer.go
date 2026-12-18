package vault

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"solusi/harness/internal/config"
	"solusi/harness/internal/store"
	"solusi/harness/internal/tools"
)

type Indexer struct {
	cfg      *config.Manager
	store    *store.Store
	mu       sync.Mutex
	indexing map[string]bool
}

func NewIndexer(cfg *config.Manager, st *store.Store) *Indexer {
	return &Indexer{
		cfg:      cfg,
		store:    st,
		indexing: map[string]bool{},
	}
}

func (ix *Indexer) IsIndexing(workspaceID string) bool {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return ix.indexing[workspaceID]
}

// IndexFile extracts pages from a single file and stores chunked text in SQLite FTS5.
func (ix *Indexer) IndexFile(workspaceID, filePath string) (*store.VaultDoc, error) {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(filePath))
	if !tools.SupportedDocExts[ext] {
		return nil, nil
	}
	abs, err := filepath.Abs(filePath)
	if err == nil {
		filePath = abs
	}
	// Skip unchanged files.
	if existing, err := ix.store.GetVaultDocByPath(workspaceID, filePath); err == nil {
		if existing.Size == info.Size() && existing.ModTime == info.ModTime().UnixMilli() {
			return existing, nil
		}
	}
	pages, err := tools.ExtractDocumentPages(filePath)
	if err != nil {
		return nil, err
	}
	var chunks []store.VaultChunk
	for _, p := range pages {
		for _, piece := range chunkText(p.Text, 1200, 180) {
			chunks = append(chunks, store.VaultChunk{
				Page:    p.Number,
				Heading: p.Heading,
				Content: piece,
			})
		}
	}
	doc := store.VaultDoc{
		WorkspaceID: workspaceID,
		Name:        filepath.Base(filePath),
		Path:        filePath,
		Ext:         ext,
		Size:        info.Size(),
		ModTime:     info.ModTime().UnixMilli(),
		PageCount:   len(pages),
	}
	return ix.store.UpsertVaultDoc(doc, chunks)
}

// SyncWorkspace scans a workspace's linked folder and uploads directory for new/updated files.
func (ix *Indexer) SyncWorkspace(workspaceID string) (int, error) {
	ix.mu.Lock()
	if ix.indexing[workspaceID] {
		ix.mu.Unlock()
		return 0, nil
	}
	ix.indexing[workspaceID] = true
	ix.mu.Unlock()
	defer func() {
		ix.mu.Lock()
		delete(ix.indexing, workspaceID)
		ix.mu.Unlock()
	}()

	ws, err := ix.store.GetWorkspace(workspaceID)
	if err != nil {
		return 0, err
	}
	roots := []string{filepath.Join(ix.cfg.UploadsDir, workspaceID)}
	if ws.FolderPath != "" {
		roots = append(roots, ws.FolderPath)
	}
	count := 0
	for _, root := range roots {
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if strings.HasPrefix(name, ".") || name == "node_modules" || name == "$RECYCLE.BIN" {
					return filepath.SkipDir
				}
				return nil
			}
			if count >= 400 {
				return filepath.SkipAll
			}
			if !tools.SupportedDocExts[strings.ToLower(filepath.Ext(p))] {
				return nil
			}
			if info, err := d.Info(); err == nil && info.Size() > 50*1024*1024 {
				return nil // Skip >50 MB files in automatic background crawl
			}
			if _, err := ix.IndexFile(workspaceID, p); err == nil {
				count++
			}
			return nil
		})
	}
	return count, nil
}

// StartBackground runs periodic lightweight syncs across all workspaces with linked folders.
func (ix *Indexer) StartBackground(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(45 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if list, err := ix.store.ListWorkspaces(); err == nil {
					for _, ws := range list {
						if ws.FolderPath != "" {
							_, _ = ix.SyncWorkspace(ws.ID)
						}
					}
				}
			}
		}
	}()
}

func chunkText(text string, size, overlap int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	if len(runes) <= size {
		return []string{text}
	}
	var out []string
	step := size - overlap
	if step <= 0 {
		step = size
	}
	for start := 0; start < len(runes); start += step {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		piece := strings.TrimSpace(string(runes[start:end]))
		if piece != "" {
			out = append(out, piece)
		}
		if end == len(runes) {
			break
		}
	}
	return out
}
