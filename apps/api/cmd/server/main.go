package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/crypto"
	"github.com/rangka/api/internal/db"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/httpx"
	"github.com/rangka/api/internal/integration"
	mcpserver "github.com/rangka/api/internal/mcp"
	"github.com/rangka/api/internal/notifications"
	"github.com/rangka/api/internal/realtime"
	"github.com/rangka/api/internal/search"
	"github.com/rangka/api/internal/storage"
	"github.com/rangka/api/internal/tasks"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			runHealthcheck()
			return
		case "seed":
			runSeed()
			return
		case "mcp-stdio":
			runMCPStdio()
			return
		}
	}

	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("postgres connection failed: %v", err)
	}
	defer pool.Close()

	rdb, err := db.ConnectRedis(ctx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis connection failed: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	cipher, err := crypto.NewCipher(cfg.AppEncryptionKey)
	if err != nil {
		log.Fatalf("encryption key invalid: %v", err)
	}

	authSvc := auth.NewService(pool)
	authHandler := auth.NewHandler(authSvc, cfg.CookieSecure)

	hub := realtime.NewHub(rdb, authSvc, cfg.AppOrigin)
	hub.StartSubscriber(ctx)

	notifSvc := notifications.NewService(pool, hub)
	notifHandler := notifications.NewHandler(notifSvc)

	storageSvc, err := storage.NewService(pool, rdb, cfg.S3URL)
	if err != nil {
		log.Fatalf("storage service init failed: %v", err)
	}
	storageSvc.StartCleanupScheduler(ctx)
	storageHandler := storage.NewHandler(storageSvc, authSvc)

	docsSvc := docs.NewService(pool, authSvc)
	docsHandler := docs.NewHandler(docsSvc)

	tasksSvc := tasks.NewService(pool, rdb, authSvc, notifSvc, hub)
	tasksSvc.StartSprintSnapshotScheduler(ctx)
	tasksHandler := tasks.NewHandler(tasksSvc)

	intSvc := integration.NewService(pool, rdb, cipher, authSvc, notifSvc, hub)
	intHandler := integration.NewHandler(intSvc)

	searchHandler := search.NewHandler(pool, authSvc)
	searchSvc := search.NewService(pool, authSvc)

	mcpSvc := mcpserver.NewService(mcpserver.Dependencies{
		Pool:            pool,
		AuthSvc:         authSvc,
		DocsSvc:         docsSvc,
		TasksSvc:        tasksSvc,
		IntSvc:          intSvc,
		SearchSvc:       searchSvc,
		Enabled:         cfg.MCPEnabled,
		RateLimitPerMin: cfg.MCPRateLimitPerMin,
	})

	mux := http.NewServeMux()

	// Healthcheck
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		dbStatus := "ok"
		if err := pool.Ping(r.Context()); err != nil {
			dbStatus = "error"
		}
		redisStatus := "ok"
		if err := rdb.Ping(r.Context()).Err(); err != nil {
			redisStatus = "error"
		}
		status := http.StatusOK
		overall := "ok"
		if dbStatus != "ok" || redisStatus != "ok" {
			status = http.StatusServiceUnavailable
			overall = "degraded"
		}
		httpx.WriteJSON(w, status, map[string]string{
			"status": overall,
			"db":     dbStatus,
			"redis":  redisStatus,
		})
	})

	// Rate-limited Auth, Webhook & MCP routes
	authRL := auth.RateLimitMiddleware(rdb, "auth", 30, time.Minute)
	webhookRL := auth.RateLimitMiddleware(rdb, "webhook", 120, time.Minute)
	mcpRL := auth.MCPRateLimitMiddleware(rdb, "mcp", cfg.MCPRateLimitPerMin, time.Minute)
	requirePATOnly := auth.AuthenticatePATOnlyMiddleware(pool)

	mux.Handle("POST /api/v1/auth/register", authRL(http.HandlerFunc(authHandler.Register)))
	mux.Handle("POST /api/v1/auth/login", authRL(http.HandlerFunc(authHandler.Login)))
	mux.HandleFunc("POST /api/v1/auth/logout", authHandler.Logout)
	mux.Handle("POST /api/v1/webhooks/{provider}", webhookRL(http.HandlerFunc(intHandler.ReceiveWebhook)))

	// Protected routes
	requireAuth := auth.AuthenticateMiddleware(pool)
	mux.Handle("GET /api/v1/auth/me", requireAuth(http.HandlerFunc(authHandler.Me)))
	mux.Handle("POST /api/v1/auth/pat", authRL(requireAuth(http.HandlerFunc(authHandler.CreatePAT))))
	mux.Handle("GET /api/v1/auth/pat", requireAuth(http.HandlerFunc(authHandler.ListPATs)))
	mux.Handle("DELETE /api/v1/auth/pat/{patId}", requireAuth(http.HandlerFunc(authHandler.DeletePAT)))

	// WebSocket
	mux.Handle("GET /api/v1/ws", requireAuth(http.HandlerFunc(hub.HandleWS)))

	// Notifications
	mux.Handle("GET /api/v1/notifications", requireAuth(http.HandlerFunc(notifHandler.List)))
	mux.Handle("POST /api/v1/notifications/{notificationId}/read", requireAuth(http.HandlerFunc(notifHandler.MarkRead)))

	// Workspaces & Projects
	mux.Handle("GET /api/v1/workspaces", requireAuth(http.HandlerFunc(authHandler.ListWorkspaces)))
	mux.Handle("POST /api/v1/workspaces", requireAuth(http.HandlerFunc(authHandler.CreateWorkspace)))
	mux.Handle("PATCH /api/v1/workspaces/{workspaceId}", requireAuth(http.HandlerFunc(authHandler.UpdateWorkspace)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceId}", requireAuth(http.HandlerFunc(authHandler.DeleteWorkspace)))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/members", requireAuth(http.HandlerFunc(authHandler.ListWorkspaceMembers)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/members", requireAuth(http.HandlerFunc(authHandler.AddWorkspaceMember)))
	mux.Handle("PATCH /api/v1/workspaces/{workspaceId}/members/{memberId}", requireAuth(http.HandlerFunc(authHandler.UpdateWorkspaceMember)))
	mux.Handle("DELETE /api/v1/workspaces/{workspaceId}/members/{memberId}", requireAuth(http.HandlerFunc(authHandler.RemoveWorkspaceMember)))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/projects", requireAuth(http.HandlerFunc(authHandler.ListProjects)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/projects", requireAuth(http.HandlerFunc(authHandler.CreateProject)))
	mux.Handle("PATCH /api/v1/projects/{projectId}", requireAuth(http.HandlerFunc(authHandler.UpdateProject)))
	mux.Handle("DELETE /api/v1/projects/{projectId}", requireAuth(http.HandlerFunc(authHandler.DeleteProject)))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/search", requireAuth(http.HandlerFunc(searchHandler.Search)))
	mux.Handle("GET /api/v1/projects/{projectId}/statuses", requireAuth(http.HandlerFunc(authHandler.ListProjectStatuses)))
	mux.Handle("POST /api/v1/projects/{projectId}/statuses", requireAuth(http.HandlerFunc(authHandler.CreateProjectStatus)))
	mux.Handle("PATCH /api/v1/projects/{projectId}/statuses/reorder", requireAuth(http.HandlerFunc(authHandler.ReorderProjectStatuses)))
	mux.Handle("PATCH /api/v1/projects/{projectId}/statuses/{statusId}", requireAuth(http.HandlerFunc(authHandler.UpdateProjectStatus)))
	mux.Handle("DELETE /api/v1/projects/{projectId}/statuses/{statusId}", requireAuth(http.HandlerFunc(authHandler.DeleteProjectStatus)))

	// Storage / Attachments
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/attachments/presign", requireAuth(http.HandlerFunc(storageHandler.CreatePresignedUpload)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/attachments/{attachmentId}/attach", requireAuth(http.HandlerFunc(storageHandler.Attach)))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/attachments/{attachmentId}/download", requireAuth(http.HandlerFunc(storageHandler.Download)))

	// Documentation
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/docs", requireAuth(http.HandlerFunc(docsHandler.List)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/docs", requireAuth(http.HandlerFunc(docsHandler.Create)))
	mux.Handle("GET /api/v1/docs/{docId}", requireAuth(http.HandlerFunc(docsHandler.Get)))
	mux.Handle("GET /api/v1/docs/{docId}/raw.md", requireAuth(http.HandlerFunc(docsHandler.GetRawMD)))
	mux.Handle("PUT /api/v1/docs/{docId}", requireAuth(http.HandlerFunc(docsHandler.Update)))
	mux.Handle("DELETE /api/v1/docs/{docId}", requireAuth(http.HandlerFunc(docsHandler.Delete)))
	mux.Handle("GET /api/v1/docs/{docId}/versions", requireAuth(http.HandlerFunc(docsHandler.ListVersions)))
	mux.Handle("GET /api/v1/docs/{docId}/comments", requireAuth(http.HandlerFunc(docsHandler.ListComments)))
	mux.Handle("POST /api/v1/docs/{docId}/comments", requireAuth(http.HandlerFunc(docsHandler.AddComment)))
	mux.Handle("POST /api/v1/docs/{docId}/comments/{commentId}/resolve", requireAuth(http.HandlerFunc(docsHandler.ResolveComment)))
	mux.Handle("GET /api/v1/docs/{docId}/task-links", requireAuth(http.HandlerFunc(tasksHandler.ListDocLinksForDocument)))

	// Tasks & Sprints
	mux.Handle("GET /api/v1/projects/{projectId}/tasks", requireAuth(http.HandlerFunc(tasksHandler.ListTasks)))
	mux.Handle("POST /api/v1/projects/{projectId}/tasks", requireAuth(http.HandlerFunc(tasksHandler.CreateTask)))
	mux.Handle("PATCH /api/v1/tasks/{taskId}", requireAuth(http.HandlerFunc(tasksHandler.UpdateTask)))
	mux.Handle("DELETE /api/v1/tasks/{taskId}", requireAuth(http.HandlerFunc(tasksHandler.DeleteTask)))
	mux.Handle("GET /api/v1/tasks/{code}", requireAuth(http.HandlerFunc(tasksHandler.GetTaskByCode)))
	mux.Handle("POST /api/v1/tasks/{taskId}/comments", requireAuth(http.HandlerFunc(tasksHandler.AddComment)))
	mux.Handle("GET /api/v1/tasks/{taskId}/git-ci", requireAuth(http.HandlerFunc(intHandler.GetTaskGitAndCI)))

	mux.Handle("GET /api/v1/projects/{projectId}/sprints", requireAuth(http.HandlerFunc(tasksHandler.ListSprints)))
	mux.Handle("POST /api/v1/projects/{projectId}/sprints", requireAuth(http.HandlerFunc(tasksHandler.CreateSprint)))
	mux.Handle("POST /api/v1/sprints/{sprintId}/start", requireAuth(http.HandlerFunc(tasksHandler.StartSprint)))
	mux.Handle("POST /api/v1/sprints/{sprintId}/complete", requireAuth(http.HandlerFunc(tasksHandler.CompleteSprint)))
	mux.Handle("GET /api/v1/sprints/{sprintId}/snapshots", requireAuth(http.HandlerFunc(tasksHandler.ListSprintSnapshots)))

	// Project Git & CI Integrations
	mux.Handle("GET /api/v1/projects/{projectId}/integrations", requireAuth(http.HandlerFunc(intHandler.ListProjectIntegrations)))
	mux.Handle("POST /api/v1/projects/{projectId}/integrations/git", requireAuth(http.HandlerFunc(intHandler.UpsertGit)))
	mux.Handle("POST /api/v1/projects/{projectId}/integrations/ci", requireAuth(http.HandlerFunc(intHandler.UpsertCI)))
	mux.Handle("POST /api/v1/ci/runs/{runId}/rerun", requireAuth(http.HandlerFunc(intHandler.RerunPipeline)))
	mux.Handle("GET /api/v1/ci/runs/{runId}/steps/{stepId}/logs", requireAuth(http.HandlerFunc(intHandler.GetPipelineLogs)))

	// MCP Streamable HTTP & Workspace AI Settings Helpers
	mux.Handle("/mcp", mcpRL(requirePATOnly(http.HandlerFunc(mcpSvc.ServeHTTP))))
	mux.Handle("GET /api/v1/workspaces/{workspaceId}/mcp/info", requireAuth(http.HandlerFunc(mcpSvc.GetInfo)))
	mux.Handle("POST /api/v1/workspaces/{workspaceId}/mcp/test", authRL(requireAuth(http.HandlerFunc(mcpSvc.TestConnection))))

	// Embedded static web SPA (for single-binary distroless deployment)
	mux.Handle("/", spaHandler())

	handler := auth.CORSMiddleware(cfg.AppOrigin)(mux)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Rangka API listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func runHealthcheck() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		os.Exit(1)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body["status"] != "ok" {
		os.Exit(1)
	}
}
