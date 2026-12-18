package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"solusi/harness/internal/agent"
	"solusi/harness/internal/config"
	"solusi/harness/internal/llm"
	"solusi/harness/internal/mcp"
	"solusi/harness/internal/server"
	"solusi/harness/internal/store"
	"solusi/harness/internal/tools"
	"solusi/harness/internal/vault"
)

func main() {
	port := flag.Int("port", 8787, "Local HTTP port for Solusi harness")
	host := flag.String("host", "127.0.0.1", "Bind address (localhost only by default)")
	llamaURL := flag.String("llama-url", "http://127.0.0.1:8080", "Base URL of patched llama-server.exe")
	dataDir := flag.String("data-dir", "", "Solusi data directory (defaults to %LOCALAPPDATA%\\Solusi)")
	modelID := flag.String("model-id", "loyal-6gb", "Active local model preset ID")
	modelName := flag.String("model-name", "loyal", "Active local model alias for llama-server")
	modelLabel := flag.String("model-label", "Loyal 6GB", "Display label for active local model")
	modelFamily := flag.String("model-family", "loyal", "Model family (loyal | nanbeige | generic)")
	flag.Parse()

	cfg, err := config.NewManager(*dataDir, *llamaURL)
	if err != nil {
		log.Fatalf("init config: %v", err)
	}
	cfg.SetLocalModel(*modelID, *modelName, *modelLabel, *modelFamily)
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	reg := tools.NewRegistry()
	tools.RegisterDocTools(reg)
	tools.RegisterArtifactTools(reg)
	tools.RegisterDataTools(reg)
	tools.RegisterResearchTools(reg)
	tools.RegisterWorkspaceTools(reg)
	tools.RegisterMemoryTools(reg)
	tools.RegisterVaultTools(reg)
	mcp.RegisterSkillTool(reg, cfg.SkillsDir)

	mcpHost := mcp.NewHost(cfg.MCPConfig, reg)
	defer mcpHost.Close()
	mcpHost.Reload()

	ix := vault.NewIndexer(cfg, st)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	ix.StartBackground(bgCtx)

	client := llm.NewClient(cfg)
	runner := agent.NewRunner(cfg, st, client, reg)
	srv := server.New(cfg, st, client, mcpHost, ix, runner)

	addr := fmt.Sprintf("%s:%d", *host, *port)
	httpSrv := &http.Server{
		Addr:    addr,
		Handler: srv.Handler(),
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
		<-sigCh
		bgCancel()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	log.Printf("Solusi Harness v%s listening on http://%s (llama: %s, data: %s)", config.AppVersion, addr, cfg.LlamaURL, cfg.DataDir)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server: %v", err)
	}
}
