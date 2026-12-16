package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type patRoundTripper struct {
	token string
	base  http.RoundTripper
}

func (rt *patRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+rt.token)
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(cloned)
}

func runMCPStdio() {
	// Stdio transport uses stdout exclusively for JSON-RPC frames; keep logs on stderr.
	log.SetOutput(os.Stderr)

	apiURL := strings.TrimSpace(os.Getenv("RANGKA_API_URL"))
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}
	pat := strings.TrimSpace(os.Getenv("RANGKA_PAT"))
	if pat == "" {
		log.Fatal("RANGKA_PAT wajib diisi (format: rgk_live_...)")
	}

	endpoint := normalizeMCPEndpoint(apiURL)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv, cleanup, err := buildStdioBridgeServer(ctx, endpoint, pat)
	if err != nil {
		log.Fatalf("gagal menginisialisasi bridge MCP stdio ke %s: %v", endpoint, err)
	}
	defer cleanup()

	if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatalf("server MCP stdio berhenti: %v", err)
	}
}

func normalizeMCPEndpoint(rawURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if strings.HasSuffix(trimmed, "/mcp") {
		return trimmed
	}
	return trimmed + "/mcp"
}

func buildStdioBridgeServer(ctx context.Context, endpoint, pat string) (*mcp.Server, func(), error) {
	httpClient := &http.Client{
		Timeout:   60 * time.Second,
		Transport: &patRoundTripper{token: pat},
	}

	upstreamClient := mcp.NewClient(&mcp.Implementation{
		Name:    "rangka-mcp-stdio-bridge",
		Version: "0.1.0",
	}, nil)

	upstreamSession, err := upstreamClient.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("connect upstream: %w", err)
	}

	cleanup := func() {
		_ = upstreamSession.Close()
	}

	initRes := upstreamSession.InitializeResult()
	impl := &mcp.Implementation{Name: "rangka-mcp", Version: "0.1.0"}
	instructions := ""
	if initRes != nil {
		instructions = initRes.Instructions
		if initRes.ServerInfo != nil {
			impl = initRes.ServerInfo
		}
	}

	localServer := mcp.NewServer(impl, &mcp.ServerOptions{
		Instructions: instructions,
	})

	for tool, err := range upstreamSession.Tools(ctx, nil) {
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("list upstream tools: %w", err)
		}
		toolCopy := *tool
		localServer.AddTool(&toolCopy, func(callCtx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var args any
			if len(req.Params.Arguments) > 0 {
				args = json.RawMessage(req.Params.Arguments)
			}
			return upstreamSession.CallTool(callCtx, &mcp.CallToolParams{
				Meta:      req.Params.Meta,
				Name:      req.Params.Name,
				Arguments: args,
			})
		})
	}

	for res, err := range upstreamSession.Resources(ctx, nil) {
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("list upstream resources: %w", err)
		}
		resCopy := *res
		localServer.AddResource(&resCopy, func(readCtx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return upstreamSession.ReadResource(readCtx, &mcp.ReadResourceParams{
				Meta: req.Params.Meta,
				URI:  req.Params.URI,
			})
		})
	}

	for tmpl, err := range upstreamSession.ResourceTemplates(ctx, nil) {
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("list upstream resource templates: %w", err)
		}
		tmplCopy := *tmpl
		localServer.AddResourceTemplate(&tmplCopy, func(readCtx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return upstreamSession.ReadResource(readCtx, &mcp.ReadResourceParams{
				Meta: req.Params.Meta,
				URI:  req.Params.URI,
			})
		})
	}

	for prompt, err := range upstreamSession.Prompts(ctx, nil) {
		if err != nil {
			cleanup()
			return nil, nil, fmt.Errorf("list upstream prompts: %w", err)
		}
		promptCopy := *prompt
		localServer.AddPrompt(&promptCopy, func(promptCtx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			return upstreamSession.GetPrompt(promptCtx, &mcp.GetPromptParams{
				Meta:      req.Params.Meta,
				Name:      req.Params.Name,
				Arguments: req.Params.Arguments,
			})
		})
	}

	return localServer, cleanup, nil
}
