package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/db"
)

func TestScopeValidationAndHelpers(t *testing.T) {
	// Default scopes when empty
	def, err := ValidateAndNormalizeScopes(nil)
	if err != nil || len(def) != 2 || def[0] != ScopeDocsRead || def[1] != ScopeTasksRead {
		t.Fatalf("unexpected default scopes: %v, err=%v", def, err)
	}

	// Deduplication & trimming
	norm, err := ValidateAndNormalizeScopes([]string{" docs:read ", "search:read", "docs:read"})
	if err != nil || len(norm) != 2 {
		t.Fatalf("expected deduplicated 2 scopes, got %v, err=%v", norm, err)
	}

	// Reject unknown scope
	if _, err := ValidateAndNormalizeScopes([]string{"docs:read", "admin:superuser"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for invalid scope, got %v", err)
	}

	// Scope checks with PAT context
	wsID := uuid.New()
	u := AuthUser{ID: uuid.New(), Email: "ai@rangka.dev", Name: "AI"}
	patCtx := PATContext{TokenID: uuid.New(), WorkspaceID: wsID, Scopes: []string{ScopeDocsRead}}
	ctx := WithUserAndPAT(context.Background(), u, &patCtx)

	if !HasScope(ctx, ScopeDocsRead) {
		t.Fatalf("expected HasScope(docs:read) to pass")
	}
	if !HasScope(ctx, ScopeProjectsRead) {
		t.Fatalf("expected HasScope(projects:read) compatibility fallback to pass for docs:read")
	}
	if HasScope(ctx, ScopeDocsWrite) {
		t.Fatalf("expected HasScope(docs:write) to fail")
	}
	if HasScope(ctx, ScopeTasksRead) {
		t.Fatalf("expected HasScope(tasks:read) to fail")
	}
	if err := RequireSessionOrInternal(ctx); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for RequireSessionOrInternal on PAT ctx, got %v", err)
	}
}

func TestPATIsolationScopeAndExpiry(t *testing.T) {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping PAT integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	svc := NewService(pool)
	handler := NewHandler(svc, false)

	suffix := uuid.NewString()[:8]
	owner, _, err := svc.Register(ctx, fmt.Sprintf("pat-owner-%s@rangka.dev", suffix), "PAT Owner", "secret1234")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	wsA, err := svc.CreateWorkspace(ctx, owner.ID, "Workspace A", "pat-ws-a-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace A: %v", err)
	}
	wsB, err := svc.CreateWorkspace(ctx, owner.ID, "Workspace B", "pat-ws-b-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace B: %v", err)
	}

	projB, err := svc.CreateProject(ctx, wsB.ID, owner.ID, "PB"+suffix[:3], "Project B", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject B: %v", err)
	}

	// Create PAT bound to Workspace A with docs:read only
	patA, err := svc.CreatePAT(ctx, owner.ID, wsA.ID, "AI Reader A", []string{ScopeDocsRead}, nil)
	if err != nil {
		t.Fatalf("CreatePAT A: %v", err)
	}

	// 1. AuthenticateMiddleware loads PATContext and isolates Workspace A vs B
	mux := http.NewServeMux()
	requireAuth := AuthenticateMiddleware(pool)
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/projects", requireAuth(http.HandlerFunc(handler.ListProjects)))
	mux.Handle("GET /api/v1/projects/{projectId}/statuses", requireAuth(http.HandlerFunc(handler.ListProjectStatuses)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/projects", requireAuth(http.HandlerFunc(handler.CreateProject)))

	// Accessing Workspace A projects succeeds (200)
	reqA := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+wsA.ID.String()+"/projects", nil)
	reqA.Header.Set("Authorization", "Bearer "+patA.PlainToken)
	recA := httptest.NewRecorder()
	mux.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("expected 200 on Workspace A projects, got %d (%s)", recA.Code, recA.Body.String())
	}

	// Accessing Workspace B projects with Workspace A PAT returns 403 Forbidden
	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+wsB.ID.String()+"/projects", nil)
	reqB.Header.Set("Authorization", "Bearer "+patA.PlainToken)
	recB := httptest.NewRecorder()
	mux.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on cross-workspace projects, got %d (%s)", recB.Code, recB.Body.String())
	}

	// Accessing Project B statuses with Workspace A PAT returns 403 Forbidden
	reqProjB := httptest.NewRequest(http.MethodGet, "/api/v1/projects/"+projB.ID.String()+"/statuses", nil)
	reqProjB.Header.Set("Authorization", "Bearer "+patA.PlainToken)
	recProjB := httptest.NewRecorder()
	mux.ServeHTTP(recProjB, reqProjB)
	if recProjB.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on cross-workspace project statuses, got %d (%s)", recProjB.Code, recProjB.Body.String())
	}

	// Admin mutation using PAT returns 403 Forbidden
	reqMut := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsA.ID.String()+"/projects", bytes.NewBufferString(`{"key":"XX","name":"Hack"}`))
	reqMut.Header.Set("Authorization", "Bearer "+patA.PlainToken)
	recMut := httptest.NewRecorder()
	mux.ServeHTTP(recMut, reqMut)
	if recMut.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden when PAT tries admin mutation, got %d", recMut.Code)
	}

	// 2. Expired PAT returns 401 Unauthorized
	past := time.Now().Add(-1 * time.Hour)
	expiredPAT, err := svc.CreatePAT(ctx, owner.ID, wsA.ID, "Expired Token", []string{ScopeDocsRead}, &past)
	if err != nil {
		t.Fatalf("CreatePAT expired: %v", err)
	}
	reqExp := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+wsA.ID.String()+"/projects", nil)
	reqExp.Header.Set("Authorization", "Bearer "+expiredPAT.PlainToken)
	recExp := httptest.NewRecorder()
	mux.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for expired PAT, got %d", recExp.Code)
	}

	// 3. AuthenticatePATOnlyMiddleware rejects session cookie and allows valid Bearer PAT
	patOnly := AuthenticatePATOnlyMiddleware(pool)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PATFromContext(r.Context())
		if !ok || p.WorkspaceID != wsA.ID {
			t.Fatalf("expected PATContext bound to wsA")
		}
		w.WriteHeader(http.StatusOK)
	}))
	sessID, err := svc.CreateSession(ctx, owner.ID)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	reqCookie := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	reqCookie.AddCookie(&http.Cookie{Name: SessionCookieName, Value: sessID})
	recCookie := httptest.NewRecorder()
	patOnly.ServeHTTP(recCookie, reqCookie)
	if recCookie.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when cookie used on PAT-only endpoint, got %d", recCookie.Code)
	}

	reqValidPAT := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	reqValidPAT.Header.Set("Authorization", "Bearer "+patA.PlainToken)
	recValidPAT := httptest.NewRecorder()
	patOnly.ServeHTTP(recValidPAT, reqValidPAT)
	if recValidPAT.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid Bearer PAT on PAT-only endpoint, got %d", recValidPAT.Code)
	}
}
