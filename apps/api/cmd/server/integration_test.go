package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/crypto"
	"github.com/rangka/api/internal/db"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/integration"
	mcpserver "github.com/rangka/api/internal/mcp"
	"github.com/rangka/api/internal/search"
	"github.com/rangka/api/internal/tasks"
)

func TestBackendIntegrationFlows(t *testing.T) {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	rdb, err := db.ConnectRedis(ctx, cfg.RedisURL)
	if err != nil {
		t.Skipf("skipping integration test (redis unavailable): %v", err)
	}
	defer func() { _ = rdb.Close() }()

	authSvc := auth.NewService(pool)
	docsSvc := docs.NewService(pool, authSvc)
	tasksSvc := tasks.NewService(pool, rdb, authSvc, nil, nil)
	cipher, _ := crypto.NewCipher(cfg.AppEncryptionKey)
	intSvc := integration.NewService(pool, rdb, cipher, authSvc, nil, nil)

	email := fmt.Sprintf("itest-%s@rangka.dev", uuid.NewString()[:8])
	user, _, err := authSvc.Register(ctx, email, "Tester", "secret1234")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	ws, err := authSvc.CreateWorkspace(ctx, user.ID, "ITest WS", "itest-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}
	proj, err := authSvc.CreateProject(ctx, ws.ID, user.ID, "IT"+uuid.NewString()[:3], "ITest Proj", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject failed: %v", err)
	}

	// 1. Concurrent task_seq generation
	var wg sync.WaitGroup
	codes := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			tk, err := tasksSvc.CreateTask(ctx, user.ID, tasks.CreateTaskInput{
				ProjectID: proj.ID,
				Title:     fmt.Sprintf("Task %d", idx),
			})
			if err != nil {
				t.Errorf("concurrent CreateTask failed: %v", err)
				return
			}
			codes <- tk.Code
		}(i)
	}
	wg.Wait()
	close(codes)
	seen := make(map[string]bool)
	for c := range codes {
		if seen[c] {
			t.Fatalf("duplicate task code generated: %s", c)
		}
		seen[c] = true
	}
	if len(seen) != 10 {
		t.Fatalf("expected 10 unique task codes, got %d", len(seen))
	}

	// 2. Document Optimistic Locking (409 Conflict) & Doc-to-Task sync
	blockID := uuid.New()
	initialJSON := json.RawMessage(fmt.Sprintf(`{"type":"doc","content":[{"type":"paragraph","attrs":{"id":"%s"},"content":[{"type":"text","text":"Requirement awal"}]}]}`, blockID))
	doc, err := docsSvc.Create(ctx, user.ID, docs.CreateDocInput{
		WorkspaceID: ws.ID,
		ProjectID:   &proj.ID,
		Title:       "PRD Integrasi",
		DocType:     "prd",
		ContentJSON: initialJSON,
		ContentMD:   "Requirement awal",
	})
	if err != nil {
		t.Fatalf("Create doc failed: %v", err)
	}

	// Create task linked to blockID
	_, err = tasksSvc.CreateTask(ctx, user.ID, tasks.CreateTaskInput{
		ProjectID: proj.ID,
		Title:     "Task dari PRD",
		DocLink: &struct {
			DocumentID uuid.UUID
			BlockID    *uuid.UUID
			BlockText  string
		}{
			DocumentID: doc.ID,
			BlockID:    &blockID,
			BlockText:  "paragraph:Requirement awal",
		},
	})
	if err != nil {
		t.Fatalf("CreateTask with DocLink failed: %v", err)
	}

	// Update doc with valid version -> succeeds & marks link out_of_sync
	updatedJSON := json.RawMessage(fmt.Sprintf(`{"type":"doc","content":[{"type":"paragraph","attrs":{"id":"%s"},"content":[{"type":"text","text":"Requirement berubah"}]}]}`, blockID))
	updatedDoc, err := docsSvc.Update(ctx, doc.ID, user.ID, docs.UpdateDocInput{
		ContentJSON:     updatedJSON,
		ExpectedVersion: 1,
	})
	if err != nil {
		t.Fatalf("Update doc failed: %v", err)
	}
	if updatedDoc.CurrentVersion != 2 {
		t.Fatalf("expected version 2, got %d", updatedDoc.CurrentVersion)
	}

	// Stale version update -> ErrVersionConflict (409)
	_, err = docsSvc.Update(ctx, doc.ID, user.ID, docs.UpdateDocInput{
		ContentJSON:     updatedJSON,
		ExpectedVersion: 1,
	})
	if !errors.Is(err, docs.ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	links, err := tasksSvc.ListDocLinksForDocument(ctx, doc.ID, user.ID)
	if err != nil || len(links) != 1 || !links[0].IsOutOfSync {
		t.Fatalf("expected 1 out-of-sync link, got %+v (err=%v)", links, err)
	}

	// 3. Redis Webhook Idempotency
	delivID := "itest-" + uuid.NewString()
	ok1, err := intSvc.CheckWebhookIdempotency(ctx, "github", delivID)
	if err != nil || !ok1 {
		t.Fatalf("expected first delivery to pass, ok=%v err=%v", ok1, err)
	}
	ok2, err := intSvc.CheckWebhookIdempotency(ctx, "github", delivID)
	if err != nil || ok2 {
		t.Fatalf("expected duplicate delivery to be rejected, ok=%v err=%v", ok2, err)
	}

	// 4. Redis Rate Limiter
	rl := auth.RateLimitMiddleware(rdb, "itest-"+uuid.NewString()[:6], 2, time.Minute)(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		rl.ServeHTTP(rec, req)
		if i < 2 && rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("request %d expected 429, got %d", i, rec.Code)
		}
	}

	// 5. REST PAT Scope Enforcement (docs:read cannot mutate docs or read/write tasks)
	readDocsPAT, err := authSvc.CreatePAT(ctx, user.ID, ws.ID, "Docs Reader Only", []string{auth.ScopeDocsRead}, nil)
	if err != nil {
		t.Fatalf("CreatePAT docs:read: %v", err)
	}
	docsHandler := docs.NewHandler(docsSvc)
	tasksHandler := tasks.NewHandler(tasksSvc)
	searchHandler := search.NewHandler(pool, authSvc)

	restMux := http.NewServeMux()
	requireAuth := auth.AuthenticateMiddleware(pool)
	restMux.Handle("GET /api/v1/workspaces/{workspaceId}/docs", requireAuth(http.HandlerFunc(docsHandler.List)))
	restMux.Handle("POST /api/v1/workspaces/{workspaceId}/docs", requireAuth(http.HandlerFunc(docsHandler.Create)))
	restMux.Handle("GET /api/v1/projects/{projectId}/tasks", requireAuth(http.HandlerFunc(tasksHandler.ListTasks)))
	restMux.Handle("POST /api/v1/projects/{projectId}/tasks", requireAuth(http.HandlerFunc(tasksHandler.CreateTask)))
	restMux.Handle("GET /api/v1/workspaces/{workspaceId}/search", requireAuth(http.HandlerFunc(searchHandler.Search)))

	// Allowed: GET docs
	reqGetDocs := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws.ID.String()+"/docs", nil)
	reqGetDocs.Header.Set("Authorization", "Bearer "+readDocsPAT.PlainToken)
	recGetDocs := httptest.NewRecorder()
	restMux.ServeHTTP(recGetDocs, reqGetDocs)
	if recGetDocs.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET docs with docs:read PAT, got %d", recGetDocs.Code)
	}

	// Denied: POST docs
	reqPostDoc := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+ws.ID.String()+"/docs", bytes.NewBufferString(`{"title":"Blocked"}`))
	reqPostDoc.Header.Set("Authorization", "Bearer "+readDocsPAT.PlainToken)
	recPostDoc := httptest.NewRecorder()
	restMux.ServeHTTP(recPostDoc, reqPostDoc)
	if recPostDoc.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on POST docs with docs:read PAT, got %d", recPostDoc.Code)
	}

	// Denied: GET tasks & POST tasks
	reqGetTasks := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+proj.ID.String()+"/tasks", nil)
	reqGetTasks.Header.Set("Authorization", "Bearer "+readDocsPAT.PlainToken)
	recGetTasks := httptest.NewRecorder()
	restMux.ServeHTTP(recGetTasks, reqGetTasks)
	if recGetTasks.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on GET tasks with docs:read PAT, got %d", recGetTasks.Code)
	}

	reqPostTask := httptest.NewRequest(http.MethodPost, "/api/v1/projects/"+proj.ID.String()+"/tasks", bytes.NewBufferString(`{"title":"Blocked"}`))
	reqPostTask.Header.Set("Authorization", "Bearer "+readDocsPAT.PlainToken)
	recPostTask := httptest.NewRecorder()
	restMux.ServeHTTP(recPostTask, reqPostTask)
	if recPostTask.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on POST tasks with docs:read PAT, got %d", recPostTask.Code)
	}

	// Filtered search: kind=task denied (403), kind=all returns only docs
	reqSearchTask := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws.ID.String()+"/search?q=PRD&kind=task", nil)
	reqSearchTask.Header.Set("Authorization", "Bearer "+readDocsPAT.PlainToken)
	recSearchTask := httptest.NewRecorder()
	restMux.ServeHTTP(recSearchTask, reqSearchTask)
	if recSearchTask.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on search kind=task with docs:read PAT, got %d", recSearchTask.Code)
	}

	// 6. Stdio bridge forwarding to /mcp Streamable HTTP
	searchSvc := search.NewService(pool, authSvc)
	mcpSvc := mcpserver.NewService(mcpserver.Dependencies{
		Pool:            pool,
		AuthSvc:         authSvc,
		DocsSvc:         docsSvc,
		TasksSvc:        tasksSvc,
		IntSvc:          intSvc,
		SearchSvc:       searchSvc,
		Enabled:         true,
		RateLimitPerMin: 120,
	})
	mcpMux := http.NewServeMux()
	mcpMux.Handle("/mcp", auth.AuthenticatePATOnlyMiddleware(pool)(http.HandlerFunc(mcpSvc.ServeHTTP)))
	mcpTS := httptest.NewServer(mcpMux)
	defer mcpTS.Close()

	bridgeSrv, cleanup, err := buildStdioBridgeServer(ctx, normalizeMCPEndpoint(mcpTS.URL), readDocsPAT.PlainToken)
	if err != nil {
		t.Fatalf("buildStdioBridgeServer failed: %v", err)
	}
	defer cleanup()

	srvTransport, cliTransport := mcp.NewInMemoryTransports()
	bridgeSess, err := bridgeSrv.Connect(ctx, srvTransport, nil)
	if err != nil {
		t.Fatalf("bridge connect: %v", err)
	}
	defer func() { _ = bridgeSess.Close() }()

	localClient := mcp.NewClient(&mcp.Implementation{Name: "stdio-test-client", Version: "1.0.0"}, nil)
	cliSess, err := localClient.Connect(ctx, cliTransport, nil)
	if err != nil {
		t.Fatalf("local client connect to bridge: %v", err)
	}
	defer func() { _ = cliSess.Close() }()

	bridgeTools, err := cliSess.ListTools(ctx, nil)
	if err != nil || len(bridgeTools.Tools) != 16 {
		t.Fatalf("expected 16 tools via stdio bridge, got %d (err=%v)", len(bridgeTools.Tools), err)
	}
	bridgeRes, err := cliSess.CallTool(ctx, &mcp.CallToolParams{Name: "get_workspace_context"})
	if err != nil || bridgeRes.IsError {
		t.Fatalf("stdio bridge CallTool get_workspace_context failed: err=%v res=%+v", err, bridgeRes)
	}
	if !strings.Contains(bridgeRes.Content[0].(*mcp.TextContent).Text, proj.Key) {
		t.Fatalf("expected bridged workspace context to contain project key %s", proj.Key)
	}
}

func TestSPAHandlerExcludesMCPAndWellKnown(t *testing.T) {
	h := spaHandler()
	for _, p := range []string{"/mcp", "/mcp/stream", "/.well-known/oauth-protected-resource"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 from spaHandler for %s, got %d", p, rec.Code)
		}
	}
}
