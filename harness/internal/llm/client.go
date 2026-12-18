package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"solusi/harness/internal/config"
)

type ChatMessage struct {
	Role             string          `json:"role"`
	Content          any             `json:"content,omitempty"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	ToolCalls        []ToolCallDelta `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
	Name             string          `json:"name,omitempty"`
}

type ToolDefinition struct {
	Type     string             `json:"type"`
	Function FunctionDefinition `json:"function"`
}

type FunctionDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolCallDelta struct {
	Index    int    `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type StreamEvent struct {
	Content   string
	Reasoning string
	ToolCalls []ToolCallDelta
	Done      bool
}

type StreamResult struct {
	Content          string
	Reasoning        string
	ToolCalls        []ToolCallDelta
	PromptTokens     int
	CompletionTokens int
}

type Client struct {
	cfg        *config.Manager
	httpClient *http.Client
}

func NewClient(cfg *config.Manager) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 0, // Streaming requests controlled via ctx cancellation.
		},
	}
}

func (c *Client) CheckLocalHealth(ctx context.Context) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.cfg.LlamaURL, "/")+"/health", nil)
	if err != nil {
		return false, err.Error()
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode == 200 && strings.Contains(string(body), `"ok"`) {
		return true, "ok"
	}
	return false, fmt.Sprintf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

func (c *Client) StreamChat(
	ctx context.Context,
	messages []ChatMessage,
	tools []ToolDefinition,
	thinking bool,
	onDelta func(StreamEvent),
) (*StreamResult, error) {
	s := c.cfg.Get()
	baseURL := strings.TrimRight(c.cfg.LlamaURL, "/") + "/v1"
	apiKey := ""
	model := c.cfg.ModelName
	isLocal := true

	if s.Provider.Mode == "cloud" && strings.TrimSpace(s.Provider.CloudURL) != "" {
		if s.OfflineMode {
			return nil, errors.New("Offline Privacy Lock is enabled. Switch to Local model or turn off Offline Lock to use the cloud provider.")
		}
		baseURL = strings.TrimRight(s.Provider.CloudURL, "/")
		apiKey = s.Provider.CloudAPIKey
		model = s.Provider.CloudModel
		if model == "" {
			model = "gpt-4o-mini"
		}
		isLocal = false
	}

	payload := map[string]any{
		"model":    model,
		"messages": messages,
		"stream":   true,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
	}
	if s.Temperature > 0 {
		payload["temperature"] = s.Temperature
	}
	if isLocal {
		// Pin slot 0 and reuse KV + recurrent cache across turns for fast CPU/local harness loops.
		payload["cache_prompt"] = true
		payload["id_slot"] = 0
		payload["stream_options"] = map[string]any{"include_usage": true}

		family := strings.ToLower(strings.TrimSpace(c.cfg.ModelFamily))
		ctk := map[string]any{
			"enable_thinking": thinking,
		}
		switch family {
		case "nanbeige":
			// Nanbeige4.3-3B does not use Loyal's 1.5 presence penalty or Qwen's reasoning_effort.
			// It recommends preserve_thinking=true for multi-turn tool use and XML tool call format.
			payload["presence_penalty"] = 0
			payload["top_p"] = 0.95
			payload["top_k"] = 20
			ctk["preserve_thinking"] = thinking && len(tools) > 0
			if len(tools) > 0 {
				ctk["tool_call_format"] = "xml"
			}
		case "generic":
			payload["presence_penalty"] = 0
		default:
			// Loyal 6GB (Qwen3.8-27B ternary)
			payload["presence_penalty"] = s.PresencePenalty
			if thinking {
				// Default to "low" effort on local CPU so Deep Think stays responsive instead of xhigh.
				ctk["reasoning_effort"] = "low"
			}
		}
		payload["chat_template_kwargs"] = ctk
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("LLM API error (%d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	type chunkChoice struct {
		Delta struct {
			Content          string          `json:"content"`
			ReasoningContent string          `json:"reasoning_content"`
			Reasoning        string          `json:"reasoning"`
			ToolCalls        []ToolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	}
	type streamUsage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	}
	type streamChunk struct {
		Choices []chunkChoice `json:"choices"`
		Usage   *streamUsage  `json:"usage,omitempty"`
	}

	res := &StreamResult{}
	toolMap := map[int]*ToolCallDelta{}
	var toolOrder []int

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	inThinkTag := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var ch streamChunk
		if err := json.Unmarshal([]byte(data), &ch); err != nil {
			continue
		}
		if ch.Usage != nil {
			res.PromptTokens = ch.Usage.PromptTokens
			res.CompletionTokens = ch.Usage.CompletionTokens
		}
		if len(ch.Choices) == 0 {
			continue
		}
		d := ch.Choices[0].Delta
		rChunk := d.ReasoningContent
		if rChunk == "" {
			rChunk = d.Reasoning
		}
		cChunk := d.Content

		// Fallback extraction if model emits inline <think>...</think> tags without reasoning_content field.
		if cChunk != "" && rChunk == "" {
			if strings.Contains(cChunk, "<think>") {
				parts := strings.SplitN(cChunk, "<think>", 2)
				cChunk = parts[0]
				rChunk = parts[1]
				inThinkTag = true
			}
			if inThinkTag {
				if strings.Contains(rChunk, "</think>") {
					parts := strings.SplitN(rChunk, "</think>", 2)
					rChunk = parts[0]
					cChunk += parts[1]
					inThinkTag = false
				} else if strings.Contains(cChunk, "</think>") {
					parts := strings.SplitN(cChunk, "</think>", 2)
					rChunk += parts[0]
					cChunk = parts[1]
					inThinkTag = false
				} else if rChunk == "" {
					rChunk = cChunk
					cChunk = ""
				}
			}
		}

		if rChunk != "" || cChunk != "" {
			res.Reasoning += rChunk
			res.Content += cChunk
			if onDelta != nil {
				onDelta(StreamEvent{Content: cChunk, Reasoning: rChunk})
			}
		}

		if len(d.ToolCalls) > 0 {
			for _, tc := range d.ToolCalls {
				entry, ok := toolMap[tc.Index]
				if !ok {
					copyTC := ToolCallDelta{Index: tc.Index, Type: "function"}
					toolMap[tc.Index] = &copyTC
					toolOrder = append(toolOrder, tc.Index)
					entry = &copyTC
				}
				if tc.ID != "" {
					entry.ID = tc.ID
				}
				if tc.Type != "" {
					entry.Type = tc.Type
				}
				if tc.Function.Name != "" {
					entry.Function.Name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					entry.Function.Arguments += tc.Function.Arguments
				}
			}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, context.Canceled) {
		return res, err
	}

	for _, idx := range toolOrder {
		entry := toolMap[idx]
		if entry.ID == "" {
			entry.ID = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), idx)
		}
		res.ToolCalls = append(res.ToolCalls, *entry)
	}
	if onDelta != nil {
		onDelta(StreamEvent{Done: true, ToolCalls: res.ToolCalls})
	}
	return res, nil
}
