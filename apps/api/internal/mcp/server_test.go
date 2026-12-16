package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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
	"github.com/rangka/api/internal/search"
	"github.com/rangka/api/internal/tasks"
)

type bearerRT struct {
	token string
	base  http.RoundTripper
}

func (b *bearerRT) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.Header.Set("Authorization", "Bearer "+b.token)
	base := b.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(cloned)
}

func connectTestMCPClient(t *testing.T, ctx context.Context, endpoint, patToken string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-mcp-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           &http.Client{Timeout: 10 * time.Second, Transport: &bearerRT{token: patToken}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	return session
}

func firstTextContent(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatalf("expected non-empty tool content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Content[0])
	}
	return tc.Text
}

func TestMCPEndToEndStreamableHTTPAndAudit(t *testing.T) {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping MCP integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	rdb, err := db.ConnectRedis(ctx, cfg.RedisURL)
	if err != nil {
		t.Skipf("skipping MCP integration test (redis unavailable): %v", err)
	}
	defer func() { _ = rdb.Close() }()

	authSvc := auth.NewService(pool)
	docsSvc := docs.NewService(pool, authSvc)
	tasksSvc := tasks.NewService(pool, rdb, authSvc, nil, nil)
	cipher, _ := crypto.NewCipher(cfg.AppEncryptionKey)
	intSvc := integration.NewService(pool, rdb, cipher, authSvc, nil, nil)
	searchSvc := search.NewService(pool, authSvc)

	mcpSvc := NewService(Dependencies{
		Pool:            pool,
		AuthSvc:         authSvc,
		DocsSvc:         docsSvc,
		TasksSvc:        tasksSvc,
		IntSvc:          intSvc,
		SearchSvc:       searchSvc,
		Enabled:         true,
		RateLimitPerMin: 120,
	})

	suffix := uuid.NewString()[:8]
	owner, _, err := authSvc.Register(ctx, fmt.Sprintf("mcp-owner-%s@rangka.dev", suffix), "MCP Owner", "secret1234")
	if err != nil {
		t.Fatalf("Register owner: %v", err)
	}
	member, _, err := authSvc.Register(ctx, fmt.Sprintf("mcp-member-%s@rangka.dev", suffix), "MCP Member", "secret1234")
	if err != nil {
		t.Fatalf("Register member: %v", err)
	}

	wsA, err := authSvc.CreateWorkspace(ctx, owner.ID, "MCP WS A", "mcp-ws-a-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace A: %v", err)
	}
	wsB, err := authSvc.CreateWorkspace(ctx, owner.ID, "MCP WS B", "mcp-ws-b-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace B: %v", err)
	}
	if _, err := authSvc.AddWorkspaceMember(ctx, wsA.ID, owner.ID, member.Email, "member"); err != nil {
		t.Fatalf("AddWorkspaceMember: %v", err)
	}

	projA, err := authSvc.CreateProject(ctx, wsA.ID, owner.ID, "MA"+suffix[:3], "Project Alpha", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	projB, err := authSvc.CreateProject(ctx, wsB.ID, owner.ID, "MB"+suffix[:3], "Project Beta", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject B: %v", err)
	}

	fullPAT, err := authSvc.CreatePAT(ctx, owner.ID, wsA.ID, "AI Full Agent", []string{
		auth.ScopeDocsRead, auth.ScopeDocsWrite,
		auth.ScopeTasksRead, auth.ScopeTasksWrite,
		auth.ScopeSearchRead, auth.ScopeSprintsRead, auth.ScopeGitCIRead,
	}, nil)
	if err != nil {
		t.Fatalf("CreatePAT full: %v", err)
	}

	readOnlyPAT, err := authSvc.CreatePAT(ctx, member.ID, wsA.ID, "AI Reader Member", []string{
		auth.ScopeDocsRead,
	}, nil)
	if err != nil {
		t.Fatalf("CreatePAT read-only: %v", err)
	}

	mux := http.NewServeMux()
	requirePAT := auth.AuthenticatePATOnlyMiddleware(pool)
	requireAuth := auth.AuthenticateMiddleware(pool)
	mux.Handle("/mcp", auth.MCPRateLimitMiddleware(rdb, "mcp-test-"+suffix, 120, time.Minute)(requirePAT(http.HandlerFunc(mcpSvc.ServeHTTP))))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/mcp/info", requireAuth(http.HandlerFunc(mcpSvc.GetInfo)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/mcp/test", requireAuth(http.HandlerFunc(mcpSvc.TestConnection)))

	ts := httptest.NewServer(auth.CORSMiddleware("http://localhost:5173")(mux))
	defer ts.Close()
	mcpURL := ts.URL + "/mcp"

	// 1. Connect full-scope PAT client and verify initialize + list operations
	session := connectTestMCPClient(t, ctx, mcpURL, fullPAT.PlainToken)
	defer func() { _ = session.Close() }()

	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil || len(toolsRes.Tools) != 16 {
		t.Fatalf("expected 16 tools, got %d (err=%v)", len(toolsRes.Tools), err)
	}
	resList, err := session.ListResources(ctx, nil)
	if err != nil || len(resList.Resources) != 1 {
		t.Fatalf("expected 1 static resource, got %d (err=%v)", len(resList.Resources), err)
	}
	tmplList, err := session.ListResourceTemplates(ctx, nil)
	if err != nil || len(tmplList.ResourceTemplates) != 2 {
		t.Fatalf("expected 2 resource templates, got %d (err=%v)", len(tmplList.ResourceTemplates), err)
	}
	promptList, err := session.ListPrompts(ctx, nil)
	if err != nil || len(promptList.Prompts) != 3 {
		t.Fatalf("expected 3 prompts, got %d (err=%v)", len(promptList.Prompts), err)
	}

	// 2. Call get_workspace_context
	ctxRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "get_workspace_context"})
	if err != nil || ctxRes.IsError {
		t.Fatalf("get_workspace_context failed: err=%v, res=%+v", err, ctxRes)
	}
	if !strings.Contains(firstTextContent(t, ctxRes), projA.Key) {
		t.Fatalf("expected workspace context to contain project key %s", projA.Key)
	}

	// 3. Call create_document -> verify blocks & content_json generated
	createDocRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_document",
		Arguments: map[string]any{
			"project_id": projA.ID.String(),
			"title":      "PRD Pembayaran MCP",
			"doc_type":   "prd",
			"content_md": "# Spesifikasi\n\nMendukung pembayaran QRIS instan.",
		},
	})
	if err != nil || createDocRes.IsError {
		t.Fatalf("create_document failed: err=%v, res=%+v", err, createDocRes)
	}
	var createdDocPayload struct {
		Document docs.Document   `json:"document"`
		Blocks   []docs.DocBlock `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(firstTextContent(t, createDocRes)), &createdDocPayload); err != nil {
		t.Fatalf("unmarshal create_document response: %v", err)
	}
	if len(createdDocPayload.Blocks) < 2 {
		t.Fatalf("expected at least 2 blocks in created doc, got %d", len(createdDocPayload.Blocks))
	}
	targetBlock := createdDocPayload.Blocks[1]

	// 4. Call update_document with valid expected_version -> succeeds, then stale version -> structured error
	updDocRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_document",
		Arguments: map[string]any{
			"doc_id":           createdDocPayload.Document.ID.String(),
			"expected_version": 1,
			"content_md":       "# Spesifikasi\n\nMendukung pembayaran QRIS instan.",
			"change_summary":   "Konfirmasi versi 2",
		},
	})
	if err != nil || updDocRes.IsError {
		t.Fatalf("update_document v1->v2 failed: err=%v, res=%+v", err, updDocRes)
	}

	conflictRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_document",
		Arguments: map[string]any{
			"doc_id":           createdDocPayload.Document.ID.String(),
			"expected_version": 1,
			"content_md":       "# Spesifikasi\n\nVersi usang.",
			"change_summary":   "Stale update",
		},
	})
	if err != nil {
		t.Fatalf("update_document stale call returned transport error: %v", err)
	}
	if !conflictRes.IsError || !strings.Contains(firstTextContent(t, conflictRes), "get_document") {
		t.Fatalf("expected instructive IsError mentioning get_document on version conflict, got: %+v", conflictRes)
	}

	// 5. Call create_task with doc_link & description_md -> then update_task
	createTaskRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"project_id":     projA.ID.String(),
			"title":          "Implementasi QRIS Webhook",
			"description_md": "Tangani callback **QRIS** secara idempoten.",
			"priority":       "high",
			"tshirt_size":    "M",
			"doc_link": map[string]any{
				"document_id": createdDocPayload.Document.ID.String(),
				"block_id":    targetBlock.ID,
			},
		},
	})
	if err != nil || createTaskRes.IsError {
		t.Fatalf("create_task failed: err=%v, res=%+v", err, createTaskRes)
	}
	var createdTask tasks.Task
	if err := json.Unmarshal([]byte(firstTextContent(t, createTaskRes)), &createdTask); err != nil {
		t.Fatalf("unmarshal created task: %v", err)
	}
	if createdTask.StoryPoints == nil || *createdTask.StoryPoints != 3 {
		t.Fatalf("expected T-Shirt M -> 3 story points, got %v", createdTask.StoryPoints)
	}

	updTaskRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"code":        createdTask.Code,
			"status_slug": "in-progress",
		},
	})
	if err != nil || updTaskRes.IsError {
		t.Fatalf("update_task failed: err=%v, res=%+v", err, updTaskRes)
	}

	// 6. Call search_workspace
	searchRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search_workspace",
		Arguments: map[string]any{
			"query": "QRIS",
			"kind":  "all",
		},
	})
	if err != nil || searchRes.IsError {
		t.Fatalf("search_workspace failed: err=%v, res=%+v", err, searchRes)
	}
	if !strings.Contains(firstTextContent(t, searchRes), createdTask.Code) {
		t.Fatalf("expected search_workspace to find %s, got: %s", createdTask.Code, firstTextContent(t, searchRes))
	}

	// 7. Read resources & get prompt
	ovRes, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "rangka://workspace/overview"})
	if err != nil || len(ovRes.Contents) == 0 || !strings.Contains(ovRes.Contents[0].Text, projA.Name) {
		t.Fatalf("read overview resource failed: err=%v, res=%+v", err, ovRes)
	}
	docRes, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: "rangka://docs/" + createdDocPayload.Document.ID.String()})
	if err != nil || len(docRes.Contents) == 0 || !strings.Contains(docRes.Contents[0].Text, "QRIS") {
		t.Fatalf("read doc resource failed: err=%v, res=%+v", err, docRes)
	}
	promptRes, err := session.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "audit_prd_traceability",
		Arguments: map[string]string{"doc_id": createdDocPayload.Document.ID.String()},
	})
	if err != nil || len(promptRes.Messages) == 0 {
		t.Fatalf("get prompt failed: err=%v", err)
	}

	// 8. Cross-workspace denial with Workspace A PAT targeting Project B
	crossRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_tasks",
		Arguments: map[string]any{
			"project_id": projB.ID.String(),
		},
	})
	if err != nil || !crossRes.IsError {
		t.Fatalf("expected cross-workspace list_tasks to be denied with IsError=true, got err=%v res=%+v", err, crossRes)
	}

	// 9. Read-only PAT (docs:read) calling create_task -> denied & audited as 'denied'
	roSession := connectTestMCPClient(t, ctx, mcpURL, readOnlyPAT.PlainToken)
	defer func() { _ = roSession.Close() }()

	deniedRes, err := roSession.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"project_id": projA.ID.String(),
			"title":      "Unauthorized Task",
		},
	})
	if err != nil || !deniedRes.IsError {
		t.Fatalf("expected docs:read PAT calling create_task to fail with IsError=true, got err=%v res=%+v", err, deniedRes)
	}

	// 10. Verify mcp_audit_logs recorded ok, error, and denied
	rows, err := pool.Query(ctx, `SELECT status, COUNT(*) FROM mcp_audit_logs WHERE workspace_id = $1 GROUP BY status`, wsA.ID)
	if err != nil {
		t.Fatalf("query mcp_audit_logs: %v", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var st string
		var cnt int
		_ = rows.Scan(&st, &cnt)
		counts[st] = cnt
	}
	if counts["ok"] == 0 || counts["error"] == 0 || counts["denied"] == 0 {
		t.Fatalf("expected ok, error, and denied entries in mcp_audit_logs, got: %+v", counts)
	}

	// 11. Verify GET /mcp/info visibility: owner sees all logs, member sees only member's logs
	ownerSess, err := authSvc.CreateSession(ctx, owner.ID)
	if err != nil {
		t.Fatalf("CreateSession owner: %v", err)
	}
	memberSess, err := authSvc.CreateSession(ctx, member.ID)
	if err != nil {
		t.Fatalf("CreateSession member: %v", err)
	}

	infoReqOwner, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/workspaces/"+wsA.ID.String()+"/mcp/info", nil)
	infoReqOwner.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: ownerSess})
	infoRespOwner, err := http.DefaultClient.Do(infoReqOwner)
	if err != nil || infoRespOwner.StatusCode != http.StatusOK {
		t.Fatalf("owner GET /mcp/info failed: err=%v, resp=%+v", err, infoRespOwner)
	}
	defer func() { _ = infoRespOwner.Body.Close() }()
	var ownerInfo struct {
		Enabled   bool            `json:"enabled"`
		Tools     []ToolInfo      `json:"tools"`
		AuditLogs []AuditLogEntry `json:"audit_logs"`
	}
	if err := json.NewDecoder(infoRespOwner.Body).Decode(&ownerInfo); err != nil {
		t.Fatalf("decode owner /mcp/info: %v", err)
	}
	if !ownerInfo.Enabled || len(ownerInfo.Tools) != 16 || len(ownerInfo.AuditLogs) < 3 {
		t.Fatalf("unexpected owner /mcp/info payload: enabled=%v tools=%d logs=%d", ownerInfo.Enabled, len(ownerInfo.Tools), len(ownerInfo.AuditLogs))
	}

	infoReqMember, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/workspaces/"+wsA.ID.String()+"/mcp/info", nil)
	infoReqMember.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: memberSess})
	infoRespMember, err := http.DefaultClient.Do(infoReqMember)
	if err != nil || infoRespMember.StatusCode != http.StatusOK {
		t.Fatalf("member GET /mcp/info failed: err=%v, resp=%+v", err, infoRespMember)
	}
	defer func() { _ = infoRespMember.Body.Close() }()
	var memberInfo struct {
		AuditLogs []AuditLogEntry `json:"audit_logs"`
	}
	if err := json.NewDecoder(infoRespMember.Body).Decode(&memberInfo); err != nil {
		t.Fatalf("decode member /mcp/info: %v", err)
	}
	for _, entry := range memberInfo.AuditLogs {
		if entry.UserID == nil || *entry.UserID != member.ID {
			t.Fatalf("member should only see own audit logs, saw user_id=%v", entry.UserID)
		}
	}

	// 12. Verify POST /mcp/test succeeds in-process handshake
	testReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/workspaces/"+wsA.ID.String()+"/mcp/test", bytes.NewBufferString(`{}`))
	testReq.Header.Set("Content-Type", "application/json")
	testReq.Header.Set("X-Requested-With", "Rangka-Web")
	testReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: ownerSess})
	testResp, err := http.DefaultClient.Do(testReq)
	if err != nil || testResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp/test failed: err=%v, resp=%+v", err, testResp)
	}
	defer func() { _ = testResp.Body.Close() }()
	var testBody struct {
		OK         bool `json:"ok"`
		ToolsCount int  `json:"tools_count"`
	}
	if err := json.NewDecoder(testResp.Body).Decode(&testBody); err != nil {
		t.Fatalf("decode /mcp/test: %v", err)
	}
	if !testBody.OK || testBody.ToolsCount != 16 {
		t.Fatalf("unexpected /mcp/test response: %+v", testBody)
	}

	// 13. Toggle workspace mcp_enabled = false -> /mcp returns 403, /mcp/test returns 403, /mcp/info reflects disabled
	disabled := false
	updWS, err := authSvc.UpdateWorkspace(ctx, wsA.ID, owner.ID, "", "", &disabled)
	if err != nil || updWS.MCPEnabled {
		t.Fatalf("expected UpdateWorkspace mcp_enabled=false to succeed, got ws=%+v err=%v", updWS, err)
	}

	blockedHTTPReq, _ := http.NewRequest(http.MethodPost, mcpURL, bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	blockedHTTPReq.Header.Set("Authorization", "Bearer "+fullPAT.PlainToken)
	blockedHTTPReq.Header.Set("Content-Type", "application/json")
	blockedHTTPResp, err := http.DefaultClient.Do(blockedHTTPReq)
	if err != nil || blockedHTTPResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when workspace mcp_enabled=false, got err=%v resp=%+v", err, blockedHTTPResp)
	}
	_ = blockedHTTPResp.Body.Close()

	blockedTestReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/workspaces/"+wsA.ID.String()+"/mcp/test", bytes.NewBufferString(`{}`))
	blockedTestReq.Header.Set("Content-Type", "application/json")
	blockedTestReq.Header.Set("X-Requested-With", "Rangka-Web")
	blockedTestReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: ownerSess})
	blockedTestResp, err := http.DefaultClient.Do(blockedTestReq)
	if err != nil || blockedTestResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 on /mcp/test when workspace mcp_enabled=false, got err=%v resp=%+v", err, blockedTestResp)
	}
	_ = blockedTestResp.Body.Close()

	// Re-enable workspace mcp_enabled = true -> /mcp/test succeeds again
	enabled := true
	if _, err := authSvc.UpdateWorkspace(ctx, wsA.ID, owner.ID, "", "", &enabled); err != nil {
		t.Fatalf("re-enable mcp_enabled failed: %v", err)
	}
	reTestReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/workspaces/"+wsA.ID.String()+"/mcp/test", bytes.NewBufferString(`{}`))
	reTestReq.Header.Set("Content-Type", "application/json")
	reTestReq.Header.Set("X-Requested-With", "Rangka-Web")
	reTestReq.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: ownerSess})
	reTestResp, err := http.DefaultClient.Do(reTestReq)
	if err != nil || reTestResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /mcp/test after re-enabling, got err=%v resp=%+v", err, reTestResp)
	}
	_ = reTestResp.Body.Close()
}
