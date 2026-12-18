package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"solusi/harness/internal/tools"
)

// ServerConfig matches standard Claude Desktop / Antigravity mcp.json entries.
type ServerConfig struct {
	Command string            `json:"command,omitempty"` // stdio transport
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"` // Streamable HTTP / SSE transport
	Headers map[string]string `json:"headers,omitempty"`
	Enabled *bool             `json:"enabled,omitempty"`
}

func (c ServerConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

type FileConfig struct {
	MCPServers map[string]ServerConfig `json:"mcpServers"`
}

type ServerStatus struct {
	Name      string       `json:"name"`
	Config    ServerConfig `json:"config"`
	Connected bool         `json:"connected"`
	ToolCount int          `json:"tool_count"`
	Tools     []string     `json:"tools"`
	Error     string       `json:"error,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type stdioConn struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	mu     sync.Mutex
	nextID atomic.Int64
}

func newStdioConn(ctx context.Context, cfg ServerConfig) (*stdioConn, error) {
	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	if len(cfg.Env) > 0 {
		env := os.Environ()
		for k, v := range cfg.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &stdioConn{cmd: cmd, stdin: stdin, stdout: bufio.NewReaderSize(stdout, 1024*1024)}, nil
}

func (c *stdioConn) call(method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := c.nextID.Add(1)
	req := rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	b, _ := json.Marshal(req)
	if _, err := c.stdin.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	for {
		line, err := c.stdout.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		var resp rpcResponse
		if err := json.Unmarshal(bytes.TrimSpace(line), &resp); err != nil {
			continue
		}
		if resp.ID != id {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("mcp %s: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	}
}

func (c *stdioConn) notify(method string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method})
	_, _ = c.stdin.Write(append(b, '\n'))
}

func (c *stdioConn) close() {
	_ = c.stdin.Close()
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	_ = c.cmd.Wait()
}

type httpConn struct {
	url       string
	headers   map[string]string
	sessionID string
	client    *http.Client
	nextID    atomic.Int64
	mu        sync.Mutex
}

func (c *httpConn) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	sid := c.sessionID
	c.mu.Unlock()

	id := c.nextID.Add(1)
	b, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if newSid := resp.Header.Get("Mcp-Session-Id"); newSid != "" {
		c.mu.Lock()
		c.sessionID = newSid
		c.mu.Unlock()
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mcp HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	// Handle either direct JSON response or SSE stream carrying data: JSON.
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		sc := bufio.NewScanner(bytes.NewReader(raw))
		for sc.Scan() {
			ln := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(ln, "data:") {
				var rr rpcResponse
				if err := json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(ln, "data:"))), &rr); err == nil && rr.ID == id {
					if rr.Error != nil {
						return nil, fmt.Errorf("mcp %s: %s", method, rr.Error.Message)
					}
					return rr.Result, nil
				}
			}
		}
		return nil, fmt.Errorf("mcp SSE response missing matching JSON-RPC result")
	}
	var rr rpcResponse
	if err := json.Unmarshal(raw, &rr); err != nil {
		return nil, err
	}
	if rr.Error != nil {
		return nil, fmt.Errorf("mcp %s: %s", method, rr.Error.Message)
	}
	return rr.Result, nil
}

type managedServer struct {
	name   string
	cfg    ServerConfig
	stdio  *stdioConn
	http   *httpConn
	status ServerStatus
}

// Host manages all configured MCP servers and bridges their tools into the Registry.
type Host struct {
	configPath string
	registry   *tools.Registry
	mu         sync.Mutex
	servers    map[string]*managedServer
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewHost(configPath string, reg *tools.Registry) *Host {
	ctx, cancel := context.WithCancel(context.Background())
	return &Host{
		configPath: configPath,
		registry:   reg,
		servers:    map[string]*managedServer{},
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (h *Host) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, ms := range h.servers {
		if ms.stdio != nil {
			ms.stdio.close()
		}
	}
	h.servers = map[string]*managedServer{}
	h.cancel()
}

func (h *Host) LoadConfig() FileConfig {
	fc := FileConfig{MCPServers: map[string]ServerConfig{}}
	b, err := os.ReadFile(h.configPath)
	if err != nil {
		return fc
	}
	_ = json.Unmarshal(b, &fc)
	if fc.MCPServers == nil {
		fc.MCPServers = map[string]ServerConfig{}
	}
	return fc
}

func (h *Host) SaveConfig(fc FileConfig) error {
	if fc.MCPServers == nil {
		fc.MCPServers = map[string]ServerConfig{}
	}
	b, err := json.MarshalIndent(fc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(h.configPath, b, 0o644)
}

func (h *Host) Reload() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, ms := range h.servers {
		if ms.stdio != nil {
			ms.stdio.close()
		}
		h.registry.UnregisterByPrefix("mcp_" + name + "_")
	}
	h.servers = map[string]*managedServer{}

	fc := h.LoadConfig()
	for name, cfg := range fc.MCPServers {
		ms := &managedServer{
			name:   name,
			cfg:    cfg,
			status: ServerStatus{Name: name, Config: cfg, Tools: []string{}},
		}
		h.servers[name] = ms
		if cfg.IsEnabled() {
			go h.connectServer(ms)
		}
	}
}

func (h *Host) connectServer(ms *managedServer) {
	initParams := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "Solusi", "version": "0.2.0"},
	}

	var listRaw json.RawMessage
	var err error

	if strings.TrimSpace(ms.cfg.URL) != "" {
		hc := &httpConn{
			url:     ms.cfg.URL,
			headers: ms.cfg.Headers,
			client:  &http.Client{Timeout: 25 * time.Second},
		}
		ctx, cancel := context.WithTimeout(h.ctx, 15*time.Second)
		_, err = hc.call(ctx, "initialize", initParams)
		if err == nil {
			listRaw, err = hc.call(ctx, "tools/list", map[string]any{})
		}
		cancel()
		if err == nil {
			ms.http = hc
		}
	} else if strings.TrimSpace(ms.cfg.Command) != "" {
		sc, serr := newStdioConn(h.ctx, ms.cfg)
		if serr != nil {
			err = serr
		} else {
			_, err = sc.call("initialize", initParams)
			if err == nil {
				sc.notify("notifications/initialized")
				listRaw, err = sc.call("tools/list", map[string]any{})
			}
			if err == nil {
				ms.stdio = sc
			} else {
				sc.close()
			}
		}
	} else {
		err = fmt.Errorf("server must specify either 'command' or 'url'")
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		ms.status.Connected = false
		ms.status.Error = err.Error()
		return
	}

	var listed struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(listRaw, &listed); err != nil {
		ms.status.Error = err.Error()
		return
	}

	ms.status.Connected = true
	ms.status.Error = ""
	ms.status.Tools = []string{}
	isRemote := strings.TrimSpace(ms.cfg.URL) != "" && !strings.Contains(ms.cfg.URL, "127.0.0.1") && !strings.Contains(ms.cfg.URL, "localhost")

	for _, t := range listed.Tools {
		toolName := "mcp_" + ms.name + "_" + t.Name
		origName := t.Name
		ms.status.Tools = append(ms.status.Tools, origName)
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		h.registry.Register(tools.Tool{
			Name:        toolName,
			Plugin:      "mcp",
			Network:     isRemote,
			Description: fmt.Sprintf("[MCP:%s] %s", ms.name, t.Description),
			Parameters:  schema,
			Run: func(ctx context.Context, ec *tools.ExecContext, args json.RawMessage) (string, error) {
				var parsed any
				_ = json.Unmarshal(args, &parsed)
				if parsed == nil {
					parsed = map[string]any{}
				}
				params := map[string]any{"name": origName, "arguments": parsed}
				var resRaw json.RawMessage
				var cerr error
				if ms.stdio != nil {
					resRaw, cerr = ms.stdio.call("tools/call", params)
				} else if ms.http != nil {
					resRaw, cerr = ms.http.call(ctx, "tools/call", params)
				} else {
					return "", fmt.Errorf("MCP server %s disconnected", ms.name)
				}
				if cerr != nil {
					return "", cerr
				}
				var out struct {
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
					IsError bool `json:"isError"`
				}
				if err := json.Unmarshal(resRaw, &out); err != nil {
					return string(resRaw), nil
				}
				var parts []string
				for _, c := range out.Content {
					if c.Text != "" {
						parts = append(parts, c.Text)
					}
				}
				joined := strings.Join(parts, "\n")
				if out.IsError {
					return "", fmt.Errorf("%s", joined)
				}
				return joined, nil
			},
		})
	}
	ms.status.ToolCount = len(ms.status.Tools)
}

func (h *Host) Statuses() []ServerStatus {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]ServerStatus, 0, len(h.servers))
	for _, ms := range h.servers {
		out = append(out, ms.status)
	}
	return out
}

func (h *Host) UpsertServer(name string, cfg ServerConfig) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("server name is required")
	}
	fc := h.LoadConfig()
	fc.MCPServers[name] = cfg
	if err := h.SaveConfig(fc); err != nil {
		return err
	}
	h.Reload()
	return nil
}

func (h *Host) DeleteServer(name string) error {
	fc := h.LoadConfig()
	delete(fc.MCPServers, name)
	if err := h.SaveConfig(fc); err != nil {
		return err
	}
	h.Reload()
	return nil
}
