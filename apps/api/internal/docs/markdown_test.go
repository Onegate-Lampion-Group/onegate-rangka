package docs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/config"
	"github.com/rangka/api/internal/db"
)

func TestMarkdownToTiptapConversion(t *testing.T) {
	md := `# Arsitektur Sistem

Paragraf dengan **tebal**, *miring*, ~~coret~~, ` + "`kode`" + `, dan [tautan](https://rangka.dev).

- Poin satu
- Poin dua

1. Langkah pertama
2. Langkah kedua

> Catatan penting arsitektur

` + "```mermaid\nflowchart TD\n  A --> B\n```" + `

| Kolom A | Kolom B |
| :--- | :--- |
| Nilai 1 | Nilai 2 |

---
`

	raw, err := MarkdownToTiptap(md)
	if err != nil {
		t.Fatalf("MarkdownToTiptap failed: %v", err)
	}

	var doc TiptapNode
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal Tiptap JSON: %v", err)
	}
	if doc.Type != "doc" {
		t.Fatalf("expected root type doc, got %s", doc.Type)
	}

	blocks := ExtractBlocks(raw)
	if len(blocks) == 0 {
		t.Fatalf("expected extracted blocks with UUIDs")
	}

	seenTypes := map[string]bool{}
	for _, b := range blocks {
		if _, err := uuid.Parse(b.ID); err != nil {
			t.Fatalf("block %s has invalid UUID %q: %v", b.Type, b.ID, err)
		}
		seenTypes[b.Type] = true
	}

	for _, reqType := range []string{"heading", "paragraph", "listItem", "blockquote", "codeBlock", "table"} {
		if !seenTypes[reqType] {
			t.Fatalf("expected block type %s in converted document; got %v", reqType, seenTypes)
		}
	}

	// Verify mermaid language attribute preserved
	var foundMermaid bool
	for _, b := range blocks {
		if b.Type == "codeBlock" && b.Language == "mermaid" {
			foundMermaid = true
			break
		}
	}
	if !foundMermaid {
		t.Fatalf("expected codeBlock with language=mermaid")
	}

	// Verify inline marks on paragraph
	para := doc.Content[1]
	if para.Type != "paragraph" {
		t.Fatalf("expected second node to be paragraph, got %s", para.Type)
	}
	markTypes := map[string]bool{}
	for _, ch := range para.Content {
		for _, m := range ch.Marks {
			markTypes[m.Type] = true
		}
	}
	for _, expectedMark := range []string{"bold", "italic", "strike", "code", "link"} {
		if !markTypes[expectedMark] {
			t.Fatalf("expected inline mark %s, got %v", expectedMark, markTypes)
		}
	}
}

func TestMatchBlocksTwoPass(t *testing.T) {
	oldDoc := TiptapNode{
		Type: "doc",
		Content: []TiptapNode{
			{
				Type:    "heading",
				Attrs:   map[string]any{"id": "blk-1", "level": 1},
				Content: []TiptapNode{{Type: "text", Text: "Pendahuluan"}},
			},
			{
				Type:    "paragraph",
				Attrs:   map[string]any{"id": "blk-2"},
				Content: []TiptapNode{{Type: "text", Text: "Requirement A lama"}},
			},
			{
				Type:    "paragraph",
				Attrs:   map[string]any{"id": "blk-3"},
				Content: []TiptapNode{{Type: "text", Text: "Requirement B yang akan dihapus"}},
			},
		},
	}

	newDoc := TiptapNode{
		Type: "doc",
		Content: []TiptapNode{
			{
				Type:    "heading",
				Attrs:   map[string]any{"level": 1},
				Content: []TiptapNode{{Type: "text", Text: "Pendahuluan"}},
			},
			{
				Type:    "paragraph",
				Content: []TiptapNode{{Type: "text", Text: "Requirement A diperbarui"}},
			},
			{
				Type:    "codeBlock",
				Content: []TiptapNode{{Type: "text", Text: "fmt.Println(\"baru\")"}},
			},
		},
	}

	oldRaw, _ := json.Marshal(oldDoc)
	newRaw, _ := json.Marshal(newDoc)

	mergedRaw, err := MatchBlocksTwoPass(oldRaw, newRaw)
	if err != nil {
		t.Fatalf("MatchBlocksTwoPass failed: %v", err)
	}

	var merged TiptapNode
	if err := json.Unmarshal(mergedRaw, &merged); err != nil {
		t.Fatalf("unmarshal merged: %v", err)
	}

	if got := tiptapNodeID(merged.Content[0]); got != "blk-1" {
		t.Fatalf("expected Pass 1 to preserve blk-1, got %q", got)
	}
	if got := tiptapNodeID(merged.Content[1]); got != "blk-2" {
		t.Fatalf("expected Pass 2 to preserve blk-2, got %q", got)
	}
	if got := tiptapNodeID(merged.Content[2]); got == "" || got == "blk-3" {
		t.Fatalf("expected fresh UUID for new codeBlock, got %q", got)
	}
	if _, err := uuid.Parse(tiptapNodeID(merged.Content[2])); err != nil {
		t.Fatalf("expected valid UUID v4 for new block, got %q: %v", tiptapNodeID(merged.Content[2]), err)
	}
}

func TestDocsServiceMarkdownAndTwoPassSync(t *testing.T) {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.ConnectPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping docs markdown integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	authSvc := auth.NewService(pool)
	docsSvc := NewService(pool, authSvc)

	suffix := uuid.NewString()[:8]
	user, _, err := authSvc.Register(ctx, fmt.Sprintf("md-%s@rangka.dev", suffix), "MD Tester", "secret1234")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	ws, err := authSvc.CreateWorkspace(ctx, user.ID, "MD Workspace", "md-ws-"+suffix)
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	proj, err := authSvc.CreateProject(ctx, ws.ID, user.ID, "MD"+suffix[:3], "MD Project", "fibonacci")
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// Create document using ContentMD only
	doc, err := docsSvc.Create(ctx, user.ID, CreateDocInput{
		WorkspaceID: ws.ID,
		ProjectID:   &proj.ID,
		Title:       "PRD Markdown",
		DocType:     "prd",
		ContentMD:   "# Ringkasan\n\nSistem wajib mendukung autentikasi PAT.\n\nBlok kedua akan dihapus.",
	})
	if err != nil {
		t.Fatalf("Create doc with MD only: %v", err)
	}

	blocks := ExtractBlocks(doc.ContentJSON)
	if len(blocks) < 3 {
		t.Fatalf("expected at least 3 blocks, got %d", len(blocks))
	}

	keptBlock := blocks[1]
	removedBlock := blocks[2]

	// Create a task and link both blocks directly in DB to simulate task_doc_links
	var statusID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM project_statuses WHERE project_id = $1 LIMIT 1`, proj.ID).Scan(&statusID); err != nil {
		t.Fatalf("fetch status: %v", err)
	}
	var taskID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO tasks (project_id, code, title, status_id, reporter_id)
		VALUES ($1, $2, 'Traceability Test', $3, $4)
		RETURNING id
	`, proj.ID, proj.Key+"-1", statusID, user.ID).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	keptSum := sha256.Sum256([]byte(keptBlock.Type + ":" + keptBlock.Text))
	keptHash := hex.EncodeToString(keptSum[:])
	remSum := sha256.Sum256([]byte(removedBlock.Type + ":" + removedBlock.Text))
	remHash := hex.EncodeToString(remSum[:])

	if _, err := pool.Exec(ctx, `
		INSERT INTO task_doc_links (task_id, document_id, block_id, block_content_hash)
		VALUES ($1, $2, $3, $4), ($1, $2, $5, $6)
	`, taskID, doc.ID, keptBlock.ID, keptHash, removedBlock.ID, remHash); err != nil {
		t.Fatalf("insert task_doc_links: %v", err)
	}

	// Update doc using ContentMD only: insert a new paragraph before keptBlock and drop removedBlock
	newMD := "# Ringkasan\n\nParagraf sisipan baru.\n\nSistem wajib mendukung autentikasi PAT."
	updated, err := docsSvc.Update(ctx, doc.ID, user.ID, UpdateDocInput{
		ContentMD:       &newMD,
		ExpectedVersion: doc.CurrentVersion,
		ChangeSummary:   "Update via Markdown",
	})
	if err != nil {
		t.Fatalf("Update doc with MD only: %v", err)
	}

	updatedBlocks := ExtractBlocks(updated.ContentJSON)
	var foundKept bool
	for _, b := range updatedBlocks {
		if b.ID == keptBlock.ID {
			foundKept = true
			break
		}
	}
	if !foundKept {
		t.Fatalf("expected shifted block %s to preserve ID after Pass 1 matching", keptBlock.ID)
	}

	// Verify kept link is NOT orphaned and NOT out_of_sync, while removed link IS orphaned
	var keptOrphan, keptOutOfSync bool
	if err := pool.QueryRow(ctx, `
		SELECT is_orphaned, is_out_of_sync FROM task_doc_links WHERE task_id = $1 AND block_id = $2
	`, taskID, keptBlock.ID).Scan(&keptOrphan, &keptOutOfSync); err != nil {
		t.Fatalf("query kept link: %v", err)
	}
	if keptOrphan || keptOutOfSync {
		t.Fatalf("expected kept link to remain synced (orphan=%v, outOfSync=%v)", keptOrphan, keptOutOfSync)
	}

	var remOrphan bool
	if err := pool.QueryRow(ctx, `
		SELECT is_orphaned FROM task_doc_links WHERE task_id = $1 AND block_id = $2
	`, taskID, removedBlock.ID).Scan(&remOrphan); err != nil {
		t.Fatalf("query removed link: %v", err)
	}
	if !remOrphan {
		t.Fatalf("expected removed block link to be marked orphaned")
	}
}
