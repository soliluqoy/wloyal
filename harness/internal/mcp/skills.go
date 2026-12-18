package mcp

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"solusi/harness/internal/tools"
)

//go:embed default_skills/*/SKILL.md
var defaultSkillsFS embed.FS

type Skill struct {
	Name        string `json:"name"`
	Command     string `json:"command"`
	Description string `json:"description"`
	Source      string `json:"source"` // builtin | user
	Body        string `json:"body"`
}

func parseSkillMarkdown(name, source, raw string) Skill {
	sk := Skill{
		Name:    name,
		Command: "/" + name,
		Source:  source,
		Body:    strings.TrimSpace(raw),
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if strings.HasPrefix(raw, "---\n") {
		if end := strings.Index(raw[4:], "\n---"); end >= 0 {
			front := raw[4 : 4+end]
			sk.Body = strings.TrimSpace(raw[4+end+4:])
			for _, ln := range strings.Split(front, "\n") {
				if k, v, ok := strings.Cut(ln, ":"); ok {
					k = strings.TrimSpace(strings.ToLower(k))
					v = strings.Trim(strings.TrimSpace(v), `"'`)
					switch k {
					case "name":
						if v != "" {
							sk.Name = v
							sk.Command = "/" + v
						}
					case "description":
						sk.Description = v
					}
				}
			}
		}
	}
	return sk
}

// LoadSkills merges embedded default skills with user-defined SKILL.md files in skillsDir.
func LoadSkills(skillsDir string) []Skill {
	byName := map[string]Skill{}
	_ = fs.WalkDir(defaultSkillsFS, "default_skills", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "SKILL.md" {
			return nil
		}
		b, err := defaultSkillsFS.ReadFile(p)
		if err != nil {
			return nil
		}
		folder := filepath.Base(filepath.Dir(p))
		sk := parseSkillMarkdown(folder, "builtin", string(b))
		byName[sk.Name] = sk
		return nil
	})

	if skillsDir != "" {
		entries, err := os.ReadDir(skillsDir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				p := filepath.Join(skillsDir, e.Name(), "SKILL.md")
				if b, err := os.ReadFile(p); err == nil {
					sk := parseSkillMarkdown(e.Name(), "user", string(b))
					byName[sk.Name] = sk
				}
			}
		}
	}

	out := make([]Skill, 0, len(byName))
	for _, sk := range byName {
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func RegisterSkillTool(r *tools.Registry, skillsDir string) {
	r.Register(tools.Tool{
		Name:        "load_skill",
		Plugin:      "core",
		Description: "Load the detailed step-by-step instructions for a bundled or user-installed SKILL.md workflow (e.g. research, summarize, compare, draft, analyze).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "description": "Skill name (without leading slash)."},
			},
			"required": []string{"name"},
		},
		Run: func(ctx context.Context, ec *tools.ExecContext, args json.RawMessage) (string, error) {
			var in struct{ Name string `json:"name"` }
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			target := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(in.Name)), "/")
			for _, sk := range LoadSkills(skillsDir) {
				if strings.ToLower(sk.Name) == target {
					return fmt.Sprintf("# Skill: %s\n\n%s", sk.Name, sk.Body), nil
				}
			}
			return "", fmt.Errorf("skill %q not found", in.Name)
		},
	})
}
