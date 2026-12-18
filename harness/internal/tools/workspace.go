package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SafeWorkspacePath ensures rel stays strictly inside the approved workspace root (blocks path traversal).
func SafeWorkspacePath(root, rel string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("no local folder is linked to this workspace yet; ask the user to link a folder in the sidebar")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var target string
	if filepath.IsAbs(rel) {
		target = filepath.Clean(rel)
	} else {
		target = filepath.Join(absRoot, rel)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rLow := strings.ToLower(absRoot)
	tLow := strings.ToLower(absTarget)
	if tLow != rLow && !strings.HasPrefix(tLow, rLow+string(os.PathSeparator)) {
		return "", fmt.Errorf("access denied: path %q is outside workspace folder %q", rel, absRoot)
	}
	return absTarget, nil
}

type FileOp struct {
	Action  string `json:"action"`            // mkdir | move | write | delete
	Path    string `json:"path"`              // relative to workspace root
	Dest    string `json:"dest,omitempty"`    // for move
	Content string `json:"content,omitempty"` // for write
}

func RegisterWorkspaceTools(r *Registry) {
	r.Register(Tool{
		Name:        "workspace_list",
		Plugin:      "workspace",
		Description: "List files and subfolders inside the user's linked Workspace folder (or a relative subfolder).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"subpath": map[string]any{"type": "string", "description": "Optional relative subfolder (default root)."},
			},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct{ Subpath string `json:"subpath"` }
			_ = json.Unmarshal(args, &in)
			dir, err := SafeWorkspacePath(ec.WorkspaceFolder, in.Subpath)
			if err != nil {
				return "", err
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				return "", err
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Folder: %s (%d items)\n", dir, len(entries)))
			for i, e := range entries {
				if i >= 200 {
					sb.WriteString("...(truncated at 200 items)\n")
					break
				}
				info, _ := e.Info()
				if e.IsDir() {
					sb.WriteString(fmt.Sprintf("- [DIR]  %s/\n", e.Name()))
				} else if info != nil {
					sb.WriteString(fmt.Sprintf("- [FILE] %s (%d bytes)\n", e.Name(), info.Size()))
				}
			}
			return sb.String(), nil
		},
	})

	r.Register(Tool{
		Name:        "workspace_preview_ops",
		Plugin:      "workspace",
		Description: "Dry-run preview of proposed file organization operations (mkdir, move, write, delete) inside the linked Workspace folder. No files are modified.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"operations": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"action": map[string]any{"type": "string", "enum": []string{"mkdir", "move", "write", "delete"}},
							"path":   map[string]any{"type": "string"},
							"dest":   map[string]any{"type": "string"},
						},
						"required": []string{"action", "path"},
					},
				},
			},
			"required": []string{"operations"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct{ Operations []FileOp `json:"operations"` }
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("Dry-run preview (%d operations):\n", len(in.Operations)))
			for i, op := range in.Operations {
				src, err := SafeWorkspacePath(ec.WorkspaceFolder, op.Path)
				if err != nil {
					return "", err
				}
				switch op.Action {
				case "move":
					dst, err := SafeWorkspacePath(ec.WorkspaceFolder, op.Dest)
					if err != nil {
						return "", err
					}
					sb.WriteString(fmt.Sprintf("%d. MOVE %s -> %s\n", i+1, src, dst))
				default:
					sb.WriteString(fmt.Sprintf("%d. %s %s\n", i+1, strings.ToUpper(op.Action), src))
				}
			}
			sb.WriteString("\nCall workspace_apply with these operations to request user approval and execute.")
			return sb.String(), nil
		},
	})

	r.Register(Tool{
		Name:        "workspace_apply",
		Plugin:      "workspace",
		Description: "Apply file operations (mkdir, move, write, delete) inside the linked Workspace folder. Automatically pauses and asks the user for explicit visual approval first.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"summary": map[string]any{"type": "string", "description": "Plain-English explanation of what these file changes accomplish."},
				"operations": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"action":  map[string]any{"type": "string", "enum": []string{"mkdir", "move", "write", "delete"}},
							"path":    map[string]any{"type": "string"},
							"dest":    map[string]any{"type": "string"},
							"content": map[string]any{"type": "string"},
						},
						"required": []string{"action", "path"},
					},
				},
			},
			"required": []string{"summary", "operations"},
		},
		Run: func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Summary    string   `json:"summary"`
				Operations []FileOp `json:"operations"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			// Validate all paths strictly before asking the user.
			var previewLines []string
			for _, op := range in.Operations {
				src, err := SafeWorkspacePath(ec.WorkspaceFolder, op.Path)
				if err != nil {
					return "", err
				}
				if op.Action == "move" {
					dst, err := SafeWorkspacePath(ec.WorkspaceFolder, op.Dest)
					if err != nil {
						return "", err
					}
					previewLines = append(previewLines, fmt.Sprintf("MOVE: %s -> %s", filepath.Base(src), dst))
				} else {
					previewLines = append(previewLines, fmt.Sprintf("%s: %s", strings.ToUpper(op.Action), src))
				}
			}
			if ec.RequestApproval != nil {
				approved, err := ec.RequestApproval(ctx, "workspace_apply", in.Summary, strings.Join(previewLines, "\n"))
				if err != nil {
					return "", err
				}
				if !approved {
					return "User denied the requested workspace file changes. No files were modified.", nil
				}
			} else {
				return "", fmt.Errorf("approval mechanism unavailable; refusing to modify user files")
			}

			var done []string
			for _, op := range in.Operations {
				src, _ := SafeWorkspacePath(ec.WorkspaceFolder, op.Path)
				switch op.Action {
				case "mkdir":
					if err := os.MkdirAll(src, 0o755); err != nil {
						return "", err
					}
					done = append(done, "Created folder "+op.Path)
				case "move":
					dst, _ := SafeWorkspacePath(ec.WorkspaceFolder, op.Dest)
					_ = os.MkdirAll(filepath.Dir(dst), 0o755)
					if err := os.Rename(src, dst); err != nil {
						return "", err
					}
					done = append(done, fmt.Sprintf("Moved %s -> %s", op.Path, op.Dest))
				case "write":
					_ = os.MkdirAll(filepath.Dir(src), 0o755)
					if err := os.WriteFile(src, []byte(op.Content), 0o644); err != nil {
						return "", err
					}
					done = append(done, "Wrote "+op.Path)
				case "delete":
					if err := os.RemoveAll(src); err != nil {
						return "", err
					}
					done = append(done, "Deleted "+op.Path)
				}
			}
			return "Completed approved operations:\n- " + strings.Join(done, "\n- "), nil
		},
	})
}
