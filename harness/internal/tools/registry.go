package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"solusi/harness/internal/config"
	"solusi/harness/internal/llm"
	"solusi/harness/internal/store"
)

// ExecContext gives every tool access to the current thread, workspace, and event emitters.
type ExecContext struct {
	WorkspaceID     string
	WorkspaceFolder string
	ThreadID        string
	Config          *config.Manager
	Store           *store.Store
	EmitEvent       func(eventType string, data any)
	RequestApproval func(ctx context.Context, toolName, summary, payload string) (bool, error)
}

type Handler func(ctx context.Context, ec *ExecContext, args json.RawMessage) (string, error)

type Tool struct {
	Name        string
	Plugin      string // documents | research | academic | data | memory | workspace | vault | core | mcp
	Description string
	Parameters  map[string]any
	Network     bool // Blocked automatically when OfflineMode is enabled.
	Run         Handler
}

type Registry struct {
	tools []Tool
	byKey map[string]Tool
}

func NewRegistry() *Registry {
	return &Registry{byKey: map[string]Tool{}}
}

func (r *Registry) Register(t Tool) {
	if _, exists := r.byKey[t.Name]; exists {
		for i := range r.tools {
			if r.tools[i].Name == t.Name {
				r.tools[i] = t
				break
			}
		}
	} else {
		r.tools = append(r.tools, t)
	}
	r.byKey[t.Name] = t
}

func (r *Registry) UnregisterByPrefix(prefix string) {
	kept := r.tools[:0]
	for _, t := range r.tools {
		if strings.HasPrefix(t.Name, prefix) {
			delete(r.byKey, t.Name)
			continue
		}
		kept = append(kept, t)
	}
	r.tools = kept
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.byKey[name]
	return t, ok
}

func (r *Registry) IsPluginEnabled(plugin string, s config.Settings) bool {
	switch plugin {
	case "core", "mcp":
		return true
	case "documents":
		return s.Plugins.Documents
	case "research":
		return s.Plugins.Research
	case "academic":
		return s.Plugins.Academic
	case "data":
		return s.Plugins.Data
	case "memory":
		return s.Plugins.Memory
	case "workspace":
		return s.Plugins.Workspace
	case "vault":
		return s.Plugins.Vault
	default:
		return true
	}
}

func (r *Registry) ActiveDefinitions(s config.Settings) []llm.ToolDefinition {
	return r.FilteredDefinitions(s, nil)
}

// FilteredDefinitions returns tool schemas restricted to allowedNames (if non-nil) and enabled plugins.
func (r *Registry) FilteredDefinitions(s config.Settings, allowedPlugins map[string]bool) []llm.ToolDefinition {
	if allowedPlugins != nil && len(allowedPlugins) == 0 {
		return nil
	}
	var defs []llm.ToolDefinition
	for _, t := range r.tools {
		if !r.IsPluginEnabled(t.Plugin, s) {
			continue
		}
		if t.Network && s.OfflineMode {
			continue
		}
		if allowedPlugins != nil && !allowedPlugins[t.Plugin] && !allowedPlugins["tool:"+t.Name] {
			continue
		}
		defs = append(defs, llm.ToolDefinition{
			Type: "function",
			Function: llm.FunctionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}
	sort.Slice(defs, func(i, j int) bool {
		return defs[i].Function.Name < defs[j].Function.Name
	})
	return defs
}

func (r *Registry) Execute(ctx context.Context, ec *ExecContext, name string, rawArgs string) (string, error) {
	t, ok := r.byKey[name]
	if !ok {
		return "", fmt.Errorf("unknown tool %q", name)
	}
	s := ec.Config.Get()
	if !r.IsPluginEnabled(t.Plugin, s) {
		return "", fmt.Errorf("plugin %q is currently disabled in Settings", t.Plugin)
	}
	if t.Network && s.OfflineMode {
		return "", fmt.Errorf("blocked: Offline Privacy Lock is enabled (cannot run %s)", t.Name)
	}
	if strings.TrimSpace(rawArgs) == "" {
		rawArgs = "{}"
	}
	return t.Run(ctx, ec, json.RawMessage(rawArgs))
}

func truncate(s string, maxChars int) string {
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	return string(r[:maxChars]) + fmt.Sprintf("\n\n...[truncated: showing %d of %d characters]", maxChars, len(r))
}

// truncateForMode keeps tool outputs compact on local CPU inference so prefill stays responsive
// and multi-step sessions fit comfortably inside the context window.
func truncateForMode(ec *ExecContext, s string, localMax, cloudMax int) string {
	maxChars := localMax
	if ec != nil && ec.Config != nil && ec.Config.Get().Provider.Mode == "cloud" {
		maxChars = cloudMax
	}
	return truncate(s, maxChars)
}
