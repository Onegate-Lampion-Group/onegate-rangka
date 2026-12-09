package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/crypto"
	"github.com/rangka/api/internal/db"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/integration"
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
}
