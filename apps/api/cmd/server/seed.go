package main

import (
	"context"
	"log"

	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/db"
)

func runSeed() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("seed postgres failed: %v", err)
	}
	defer pool.Close()

	authSvc := auth.NewService(pool)

	user, _, err := authSvc.Register(ctx, "admin@rangka.dev", "Admin Rangka", "rangka12345")
	if err != nil {
		log.Printf("seed user skipped or exists: %v", err)
		return
	}

	ws, err := authSvc.CreateWorkspace(ctx, user.ID, "Rangka Engineering", "rangka-eng")
	if err != nil {
		log.Fatalf("seed workspace failed: %v", err)
	}

	proj, err := authSvc.CreateProject(ctx, ws.ID, user.ID, "RGK", "Rangka Platform", "fibonacci")
	if err != nil {
		log.Fatalf("seed project failed: %v", err)
	}

	log.Printf("Seed selesai: user=%s workspace=%s project=%s (%s)", user.Email, ws.Slug, proj.Name, proj.Key)
}
