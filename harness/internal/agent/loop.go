package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"solusi/harness/internal/config"
	"solusi/harness/internal/llm"
	"solusi/harness/internal/mcp"
	"solusi/harness/internal/store"
	"solusi/harness/internal/tools"
)

type SSEEvent struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type RunRequest struct {
	ThreadID    string             `json:"thread_id"`
	ParentID    string             `json:"parent_id,omitempty"` // Optional: fork/branch from this message ID
	Content     string             `json:"content"`
	Thinking    *bool              `json:"thinking,omitempty"`
	ToolMode    string             `json:"tool_mode,omitempty"` // "auto" (default) | "chat" | "all"
	Attachments []store.Attachment `json:"attachments,omitempty"`
}

type Runner struct {
	cfg       *config.Manager
	store     *store.Store
	llm       *llm.Client
	registry  *tools.Registry
	mu        sync.Mutex
	active    map[string]context.CancelFunc
	approvals map[string]chan bool
}

func NewRunner(cfg *config.Manager, st *store.Store, client *llm.Client, reg *tools.Registry) *Runner {
	r := &Runner{
		cfg:       cfg,
		store:     st,
		llm:       client,
		registry:  reg,
		active:    map[string]context.CancelFunc{},
		approvals: map[string]chan bool{},
	}
	r.registerCoreUITools()
	return r
}

func (r *Runner) registerCoreUITools() {
	r.registry.Register(tools.Tool{
		Name:        "update_steps",
		Plugin:      "core",
		Description: "Display or update the live Antigravity-style step checklist shown to the user during multi-step tasks.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"steps": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"title":  map[string]any{"type": "string"},
							"status": map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "done", "failed", "skipped"}},
						},
						"required": []string{"title", "status"},
					},
				},
			},
			"required": []string{"steps"},
		},
		Run: func(ctx context.Context, ec *tools.ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Steps []store.StepItem `json:"steps"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if ec.EmitEvent != nil {
				ec.EmitEvent("steps", in.Steps)
			}
			return "OK", nil
		},
	})

	r.registry.Register(tools.Tool{
		Name:        "update_focus",
		Plugin:      "core",
		Description: "Update the brief live status summary shown to the user while tools are running (e.g. 'Comparing clauses across 3 contracts').",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"focus": map[string]any{"type": "string"},
			},
			"required": []string{"focus"},
		},
		Run: func(ctx context.Context, ec *tools.ExecContext, args json.RawMessage) (string, error) {
			var in struct {
				Focus string `json:"focus"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if ec.EmitEvent != nil {
				ec.EmitEvent("focus", map[string]string{"focus": in.Focus})
			}
			return "OK", nil
		},
	})
}

func (r *Runner) Cancel(threadID string) {
	r.mu.Lock()
	cancel, ok := r.active[threadID]
	r.mu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
}

func (r *Runner) ResolveApproval(approvalID string, approved bool) error {
	status := "denied"
	if approved {
		status = "approved"
	}
	if err := r.store.DecideApproval(approvalID, status); err != nil {
		return err
	}
	r.mu.Lock()
	ch, ok := r.approvals[approvalID]
	if ok {
		delete(r.approvals, approvalID)
	}
	r.mu.Unlock()
	if ok {
		select {
		case ch <- approved:
		default:
		}
	}
	return nil
}

func (r *Runner) waitForApproval(ctx context.Context, threadID, toolName, summary, payload string, emit func(string, any)) (bool, error) {
	ap, err := r.store.CreateApproval(threadID, toolName, summary, payload)
	if err != nil {
		return false, err
	}
	ch := make(chan bool, 1)
	r.mu.Lock()
	r.approvals[ap.ID] = ch
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		delete(r.approvals, ap.ID)
		r.mu.Unlock()
	}()

	emit("approval_request", ap)
	select {
	case <-ctx.Done():
		_ = r.store.DecideApproval(ap.ID, "denied")
		return false, ctx.Err()
	case decision := <-ch:
		emit("approval_resolved", map[string]any{"id": ap.ID, "approved": decision})
		return decision, nil
	}
}

// Run executes one user turn (including any multi-step tool calls) and emits SSE events via emit.
func (r *Runner) Run(parentCtx context.Context, req RunRequest, emit func(string, any)) error {
	thread, err := r.store.GetThread(req.ThreadID)
	if err != nil {
		return fmt.Errorf("thread not found: %w", err)
	}
	ws, err := r.store.GetWorkspace(thread.WorkspaceID)
	if err != nil {
		return fmt.Errorf("workspace not found: %w", err)
	}

	// Handle /compact command directly.
	trimmed := strings.TrimSpace(req.Content)
	if trimmed == "/compact" || strings.HasPrefix(trimmed, "/compact ") {
		return r.runCompact(parentCtx, thread, emit)
	}

	// Cancel any existing run on this thread.
	r.Cancel(thread.ID)
	ctx, cancel := context.WithCancel(parentCtx)
	r.mu.Lock()
	r.active[thread.ID] = cancel
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		if cur, ok := r.active[thread.ID]; ok && cur != nil {
			delete(r.active, thread.ID)
		}
		r.mu.Unlock()
	}()

	parentID := req.ParentID
	if parentID == "" {
		parentID = thread.ActiveLeafID
	}

	s := r.cfg.Get()

	// Auto-compact older turns BEFORE persisting the new user message so the branch tree stays linear.
	if preHistory, gErr := r.store.GetThreadMessages(thread.ID); gErr == nil && s.CtxSize >= 4096 && estimateHistoryTokens(preHistory) > (s.CtxSize*3)/4 {
		emit("focus", map[string]string{"focus": "Compacting older context to preserve speed & headroom…"})
		if cm, cErr := r.autoCompactOlder(ctx, thread, parentID, preHistory); cErr == nil && cm != nil {
			parentID = cm.ID
		}
	}

	// Persist user message.
	userMsg, err := r.store.AddMessage(store.Message{
		ThreadID:    thread.ID,
		ParentID:    parentID,
		Role:        "user",
		Content:     req.Content,
		Attachments: req.Attachments,
	})
	if err != nil {
		return err
	}
	emit("user_message", userMsg)

	// Auto-title first message on "New Conversation".
	if thread.Title == "New Conversation" && strings.TrimSpace(req.Content) != "" {
		title := strings.TrimSpace(req.Content)
		if len([]rune(title)) > 52 {
			title = string([]rune(title)[:52]) + "..."
		}
		if updated, err := r.store.UpdateThread(thread.ID, &title, nil, nil); err == nil {
			emit("thread_updated", updated)
		}
	}

	thinking := s.DefaultThinking
	if req.Thinking != nil {
		thinking = *req.Thinking
	}

	skills := mcp.LoadSkills(r.cfg.SkillsDir)
	var activeSkill *mcp.Skill
	if strings.HasPrefix(trimmed, "/") {
		cmdWord := strings.ToLower(strings.Fields(trimmed)[0])
		for i := range skills {
			if strings.ToLower(skills[i].Command) == cmdWord {
				activeSkill = &skills[i]
				break
			}
		}
	}

	// Build conversation history from the active branch (respecting last compaction node).
	history, err := r.store.GetThreadMessages(thread.ID)
	if err != nil {
		return err
	}

	memories, _ := r.store.ListMemories(ws.ID, "")
	pickedPlugins := UnionThreadToolPlugins(req.ToolMode, history, activeSkill, s)
	toolDefs := r.registry.FilteredDefinitions(s, pickedPlugins)

	var sysPrompt string
	var turnContext string
	if len(toolDefs) == 0 && activeSkill == nil {
		sysPrompt = BuildFastChatPrompt(memories)
		turnContext = BuildTurnContext(s, ws, memories, nil, nil, false, false)
	} else {
		vaultDocs, _ := r.store.ListVaultDocs(ws.ID)
		includeVault := pickedPlugins == nil || pickedPlugins["vault"] || pickedPlugins["documents"]
		sysPrompt = BuildSystemPrompt(s, ws, memories, vaultDocs, activeSkill, includeVault)
		turnContext = BuildTurnContext(s, ws, memories, vaultDocs, activeSkill, includeVault, true)
	}

	chatMsgs := buildLLMMessages(sysPrompt, history, turnContext)

	curParentID := userMsg.ID
	var latestSteps []store.StepItem

	// Create the live assistant message wrapper that collects content, reasoning, steps, and tool calls.
	assistantMsg, err := r.store.AddMessage(store.Message{
		ThreadID: thread.ID,
		ParentID: curParentID,
		Role:     "assistant",
	})
	if err != nil {
		return err
	}
	emit("assistant_start", assistantMsg)

	ec := &tools.ExecContext{
		WorkspaceID:     ws.ID,
		WorkspaceFolder: ws.FolderPath,
		ThreadID:        thread.ID,
		Config:          r.cfg,
		Store:           r.store,
		EmitEvent: func(evType string, data any) {
			if evType == "steps" {
				if st, ok := data.([]store.StepItem); ok {
					latestSteps = st
					assistantMsg.Steps = st
				}
			}
			emit(evType, data)
		},
		RequestApproval: func(aCtx context.Context, toolName, summary, payload string) (bool, error) {
			return r.waitForApproval(aCtx, thread.ID, toolName, summary, payload, emit)
		},
	}

	maxSteps := s.MaxToolSteps
	if maxSteps <= 0 {
		maxSteps = 16
	}

	for step := 0; step < maxSteps; step++ {
		if ctx.Err() != nil {
			break
		}
		// Poll local llama-server /slots while waiting for the first token so the UI shows live prefill progress.
		pollCtx, stopPoll := context.WithCancel(ctx)
		if s.Provider.Mode != "cloud" {
			go r.pollPrefillProgress(pollCtx, len(toolDefs), emit)
		}
		gotFirst := false
		res, err := r.llm.StreamChat(ctx, chatMsgs, toolDefs, thinking, func(ev llm.StreamEvent) {
			if !gotFirst && (ev.Content != "" || ev.Reasoning != "") {
				gotFirst = true
				stopPoll()
				emit("focus", map[string]string{"focus": ""})
			}
			if ev.Reasoning != "" {
				assistantMsg.Reasoning += ev.Reasoning
				emit("reasoning_delta", map[string]string{"id": assistantMsg.ID, "delta": ev.Reasoning})
			}
			if ev.Content != "" {
				assistantMsg.Content += ev.Content
				emit("content_delta", map[string]string{"id": assistantMsg.ID, "delta": ev.Content})
			}
		})
		stopPoll()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				break
			}
			_ = r.store.UpdateMessage(*assistantMsg)
			emit("error", map[string]string{"message": err.Error()})
			return err
		}

		if len(res.ToolCalls) == 0 {
			break
		}

		// Record assistant tool_calls message in chat context (preserving reasoning for multi-step tool loops).
		chatMsgs = append(chatMsgs, llm.ChatMessage{
			Role:             "assistant",
			Content:          res.Content,
			ReasoningContent: res.Reasoning,
			ToolCalls:        res.ToolCalls,
		})

		for _, tc := range res.ToolCalls {
			if tc.ID == "" {
				tc.ID = "call_" + uuid.NewString()[:8]
			}
			rec := store.ToolCallRecord{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
				Status:    "running",
			}
			assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, rec)
			emit("tool_start", map[string]any{"message_id": assistantMsg.ID, "tool": rec})

			out, terr := r.registry.Execute(ctx, ec, tc.Function.Name, tc.Function.Arguments)
			isErr := false
			if terr != nil {
				out = "Error: " + terr.Error()
				isErr = true
			}

			// Update tool call record.
			for i := range assistantMsg.ToolCalls {
				if assistantMsg.ToolCalls[i].ID == tc.ID {
					assistantMsg.ToolCalls[i].Result = out
					assistantMsg.ToolCalls[i].IsError = isErr
					if isErr {
						assistantMsg.ToolCalls[i].Status = "error"
					} else {
						assistantMsg.ToolCalls[i].Status = "done"
					}
					rec = assistantMsg.ToolCalls[i]
					break
				}
			}
			emit("tool_end", map[string]any{"message_id": assistantMsg.ID, "tool": rec})

			chatMsgs = append(chatMsgs, llm.ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    out,
			})
		}

		// Add clean newline separator if the model streams more prose after a tool call.
		if assistantMsg.Content != "" && !strings.HasSuffix(assistantMsg.Content, "\n") {
			assistantMsg.Content += "\n\n"
			emit("content_delta", map[string]string{"id": assistantMsg.ID, "delta": "\n\n"})
		}
		_ = r.store.UpdateMessage(*assistantMsg)
	}

	if len(latestSteps) > 0 {
		assistantMsg.Steps = latestSteps
	}
	if err := r.store.UpdateMessage(*assistantMsg); err != nil {
		return err
	}
	emit("done", assistantMsg)
	return nil
}

func (r *Runner) pollPrefillProgress(ctx context.Context, toolCount int, emit func(string, any)) {
	client := &http.Client{Timeout: 1 * time.Second}
	url := strings.TrimRight(r.cfg.LlamaURL, "/") + "/slots"
	start := time.Now()
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			var slots []struct {
				IsProcessing bool `json:"is_processing"`
				NPrompt      int  `json:"n_prompt_tokens"`
				NProcessed   int  `json:"n_prompt_tokens_processed"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&slots)
			_ = resp.Body.Close()
			if len(slots) > 0 && slots[0].IsProcessing {
				secs := int(time.Since(start).Seconds())
				if slots[0].NPrompt > 0 {
					emit("focus", map[string]string{
						"focus": fmt.Sprintf("Reading prompt (%d / %d tokens · %ds · %d tools)…", slots[0].NProcessed, slots[0].NPrompt, secs, toolCount),
					})
				} else {
					emit("focus", map[string]string{
						"focus": fmt.Sprintf("Reading prompt (%ds)…", secs),
					})
				}
			}
		}
	}
}

func (r *Runner) runCompact(ctx context.Context, thread *store.Thread, emit func(string, any)) error {
	history, err := r.store.GetThreadMessages(thread.ID)
	if err != nil {
		return err
	}
	if len(history) < 2 {
		emit("error", map[string]string{"message": "Not enough messages to compact yet."})
		return nil
	}
	var transcript strings.Builder
	for _, m := range history {
		if m.Role == "user" || m.Role == "assistant" || m.Role == "compaction" {
			transcript.WriteString(fmt.Sprintf("%s: %s\n\n", strings.ToUpper(m.Role), m.Content))
		}
	}
	msgs := []llm.ChatMessage{
		{Role: "system", Content: "Summarize the following conversation into a concise, accurate checkpoint preserving all user goals, key facts, citations, decisions, open questions, and artifact IDs/titles. Keep it under 400 words."},
		{Role: "user", Content: transcript.String()},
	}
	res, err := r.llm.StreamChat(ctx, msgs, nil, false, nil)
	if err != nil {
		emit("error", map[string]string{"message": "Compaction failed: " + err.Error()})
		return err
	}
	parentID := thread.ActiveLeafID
	cm, err := r.store.AddMessage(store.Message{
		ThreadID: thread.ID,
		ParentID: parentID,
		Role:     "compaction",
		Content:  strings.TrimSpace(res.Content),
	})
	if err != nil {
		return err
	}
	emit("done", cm)
	return nil
}

func estimateHistoryTokens(history []store.Message) int {
	startIdx := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "compaction" {
			startIdx = i
			break
		}
	}
	chars := 0
	for i := startIdx; i < len(history); i++ {
		chars += len(history[i].Content) + 32
	}
	return chars / 3
}

func (r *Runner) autoCompactOlder(ctx context.Context, thread *store.Thread, parentID string, history []store.Message) (*store.Message, error) {
	startIdx := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "compaction" {
			startIdx = i
			break
		}
	}
	active := history[startIdx:]
	if len(active) < 4 {
		return nil, nil
	}
	var transcript strings.Builder
	for _, m := range active {
		if m.Role == "user" || m.Role == "assistant" || m.Role == "compaction" {
			transcript.WriteString(fmt.Sprintf("%s: %s\n\n", strings.ToUpper(m.Role), m.Content))
		}
	}
	msgs := []llm.ChatMessage{
		{Role: "system", Content: "Summarize this conversation into a dense checkpoint preserving all user goals, key facts, citations, decisions, open questions, and artifact titles. Keep it under 350 words."},
		{Role: "user", Content: transcript.String()},
	}
	res, err := r.llm.StreamChat(ctx, msgs, nil, false, nil)
	if err != nil || strings.TrimSpace(res.Content) == "" {
		return nil, err
	}
	return r.store.AddMessage(store.Message{
		ThreadID: thread.ID,
		ParentID: parentID,
		Role:     "compaction",
		Content:  strings.TrimSpace(res.Content),
	})
}

func buildLLMMessages(sysPrompt string, history []store.Message, turnContext string) []llm.ChatMessage {
	msgs := []llm.ChatMessage{{Role: "system", Content: sysPrompt}}
	startIdx := 0
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "compaction" {
			startIdx = i
			break
		}
	}
	lastUserIdx := -1
	for i := len(history) - 1; i >= startIdx; i-- {
		if history[i].Role == "user" {
			lastUserIdx = i
			break
		}
	}
	for i := startIdx; i < len(history); i++ {
		m := history[i]
		switch m.Role {
		case "compaction":
			msgs = append(msgs, llm.ChatMessage{
				Role:    "system",
				Content: "Conversation summary up to this point:\n" + m.Content,
			})
		case "user":
			content := m.Content
			if len(m.Attachments) > 0 {
				var names []string
				for _, a := range m.Attachments {
					names = append(names, a.Name)
				}
				content = fmt.Sprintf("[Attached files: %s]\n\n%s", strings.Join(names, ", "), content)
			}
			if i == lastUserIdx && strings.TrimSpace(turnContext) != "" {
				content = fmt.Sprintf("[Context]\n%s\n\n%s", turnContext, content)
			}
			msgs = append(msgs, llm.ChatMessage{Role: "user", Content: content})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" {
				msgs = append(msgs, llm.ChatMessage{Role: "assistant", Content: m.Content})
			}
		}
	}
	return msgs
}
