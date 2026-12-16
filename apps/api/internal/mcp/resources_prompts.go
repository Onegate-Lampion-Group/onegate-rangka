package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
)

func (s *Service) registerResourcesAndPrompts() {
	// Resource 1: Workspace Overview
	s.mcpServer.AddResource(&mcp.Resource{
		URI:         "rangka://workspace/overview",
		Name:        "workspace-overview",
		Title:       "Ringkasan Workspace & Standar Proyek",
		Description: "Metadata workspace, daftar project, status, dan ringkasan konvensi kode / ADR yang telah disetujui.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return nil, err
		}
		data, err := s.deps.AuthSvc.GetWorkspaceContext(ctx, pat.WorkspaceID, user.ID)
		if err != nil {
			return nil, err
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("# Workspace: %s (`%s`)\n\n", data.Workspace.Name, data.Workspace.Slug))
		sb.WriteString("## Daftar Project\n\n")
		for _, p := range data.Projects {
			sb.WriteString(fmt.Sprintf("- **%s** (`%s`, id: `%s`, scale: `%s`)\n", p.Project.Name, p.Project.Key, p.Project.ID, p.Project.StoryPointScale))
			if len(p.Statuses) > 0 {
				var stNames []string
				for _, st := range p.Statuses {
					stNames = append(stNames, fmt.Sprintf("%s (`%s`)", st.Name, st.Slug))
				}
				sb.WriteString("  - Status: " + strings.Join(stNames, ", ") + "\n")
			}
		}

		if auth.HasScope(ctx, auth.ScopeDocsRead) {
			docsList, err := s.deps.DocsSvc.ListFiltered(ctx, pat.WorkspaceID, nil, "", "approved", user.ID)
			if err == nil {
				sb.WriteString("\n## Dokumen Standar Disetujui (Code Convention & ADR)\n\n")
				found := false
				for _, d := range docsList {
					if d.DocType == "code_convention" || d.DocType == "adr" {
						found = true
						sb.WriteString(fmt.Sprintf("### %s (`%s`, `%s`, v%d)\n\n", d.Title, d.DocType, d.ID, d.CurrentVersion))
						if strings.TrimSpace(d.ContentMD) != "" {
							sb.WriteString(d.ContentMD + "\n\n")
						}
					}
				}
				if !found {
					sb.WriteString("_Belum ada dokumen code_convention atau adr berstatus approved._\n")
				}
			}
		}

		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     sb.String(),
			}},
		}, nil
	})

	// Resource Template 2: Document by ID
	s.mcpServer.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "rangka://docs/{doc_id}",
		Name:        "document-markdown",
		Title:       "Dokumen Rangka (Markdown)",
		Description: "Isi dokumen Rangka dalam format text/markdown berdasarkan UUID dokumen.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return nil, err
		}
		rawID := strings.TrimPrefix(req.Params.URI, "rangka://docs/")
		docID, parseErr := uuid.Parse(strings.TrimSpace(rawID))
		if parseErr != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		doc, err := s.deps.DocsSvc.GetByID(ctx, docID, user.ID)
		if err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				setAuditOutcome(ctx, "denied", "insufficient_scope")
				return nil, err
			}
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		content := fmt.Sprintf("# %s\n\n- **ID**: `%s`\n- **Tipe**: `%s`\n- **Status**: `%s`\n- **Versi**: %d\n\n%s",
			doc.Title, doc.ID, doc.DocType, doc.Status, doc.CurrentVersion, doc.ContentMD)
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     content,
			}},
		}, nil
	})

	// Resource Template 3: Task by Code
	s.mcpServer.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "rangka://tasks/{code}",
		Name:        "task-summary",
		Title:       "Ringkasan Task Rangka",
		Description: "Ringkasan task Rangka dalam format text/markdown berdasarkan kode task (mis. RGK-12).",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return nil, err
		}
		code := strings.TrimSpace(strings.TrimPrefix(req.Params.URI, "rangka://tasks/"))
		if code == "" {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		taskID, err := s.resolveWorkspaceTaskID(ctx, pat.WorkspaceID, "", code)
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		detail, err := s.deps.TasksSvc.GetTaskByID(ctx, taskID, user.ID)
		if err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				setAuditOutcome(ctx, "denied", "insufficient_scope")
				return nil, err
			}
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("# %s: %s\n\n", detail.Task.Code, detail.Task.Title))
		sb.WriteString(fmt.Sprintf("- **Prioritas**: %s\n", detail.Task.Priority))
		if detail.Task.StoryPoints != nil {
			sb.WriteString(fmt.Sprintf("- **Story Points**: %d\n", *detail.Task.StoryPoints))
		}
		sb.WriteString("\n## Deskripsi\n\n")
		sb.WriteString(detail.Task.DescriptionText + "\n\n")
		if len(detail.DocLinks) > 0 {
			sb.WriteString("## Dokumen Terkait\n\n")
			for _, l := range detail.DocLinks {
				status := "sinkron"
				if l.IsOrphaned {
					status = "orphaned"
				} else if l.IsOutOfSync {
					status = "out-of-sync"
				}
				sb.WriteString(fmt.Sprintf("- %s (Status: %s)\n", l.DocumentTitle, status))
			}
		}

		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     sb.String(),
			}},
		}, nil
	})

	// Prompt 1: audit_prd_traceability
	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "audit_prd_traceability",
		Title:       "Audit Keterlacakan PRD",
		Description: "Memeriksa keterlacakan dokumen PRD terhadap task_links (is_out_of_sync, is_orphaned, dan blok tanpa task).",
		Arguments: []*mcp.PromptArgument{
			{Name: "doc_id", Description: "UUID dokumen PRD yang akan diaudit", Required: false},
			{Name: "slug", Description: "Slug dokumen PRD jika doc_id tidak diberikan", Required: false},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		target := req.Params.Arguments["doc_id"]
		if target == "" {
			target = req.Params.Arguments["slug"]
		}
		if target == "" {
			target = "(pilih dokumen dari list_documents dengan doc_type=prd)"
		}
		msg := fmt.Sprintf(
			"Lakukan audit Doc-to-Task Traceability untuk PRD %s:\n"+
				"1. Panggil get_document dengan include_blocks=true untuk mengambil semua block_id dan task_links.\n"+
				"2. Identifikasi tautan yang berstatus is_out_of_sync=true atau is_orphaned=true.\n"+
				"3. Identifikasi blok requirement penting (heading/paragraph/listItem) yang belum memiliki tautan task.\n"+
				"4. Berikan ringkasan rekomendasi perbaikan yang terstruktur dalam Bahasa Indonesia.",
			target,
		)
		return &mcp.GetPromptResult{
			Description: "Panduan audit traceability PRD terhadap task",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: msg},
			}},
		}, nil
	})

	// Prompt 2: generate_tasks_from_prd
	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "generate_tasks_from_prd",
		Title:       "Pecah PRD Menjadi Task",
		Description: "Memecah requirement dalam PRD menjadi daftar task terstruktur lengkap dengan doc_link ke block_id.",
		Arguments: []*mcp.PromptArgument{
			{Name: "doc_id", Description: "UUID dokumen PRD sumber", Required: true},
			{Name: "project_id", Description: "UUID project tujuan", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		docID := req.Params.Arguments["doc_id"]
		projID := req.Params.Arguments["project_id"]
		msg := fmt.Sprintf(
			"Pecah dokumen PRD (`doc_id=%s`) menjadi task di project (`project_id=%s`):\n"+
				"1. Panggil get_workspace_context untuk mengetahui status kolom dan skala story points project.\n"+
				"2. Panggil get_document dengan doc_id=%s dan include_blocks=true.\n"+
				"3. Untuk setiap requirement utama yang belum tertaut di task_links, panggil create_task dengan description_md yang jelas serta doc_link {document_id, block_id}.\n"+
				"4. Rangkum daftar kode task yang berhasil dibuat.",
			docID, projID, docID,
		)
		return &mcp.GetPromptResult{
			Description: "Panduan membuat task terstruktur dari PRD",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: msg},
			}},
		}, nil
	})

	// Prompt 3: summarize_sprint_health
	s.mcpServer.AddPrompt(&mcp.Prompt{
		Name:        "summarize_sprint_health",
		Title:       "Ringkasan Kesehatan Sprint",
		Description: "Merangkum progres sprint aktif, bottleneck kolom kanban, dan kegagalan pipeline CI.",
		Arguments: []*mcp.PromptArgument{
			{Name: "project_id", Description: "UUID project", Required: true},
			{Name: "sprint_id", Description: "UUID sprint opsional (jika kosong, cek sprint active)", Required: false},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		projID := req.Params.Arguments["project_id"]
		sprintID := req.Params.Arguments["sprint_id"]
		msg := fmt.Sprintf(
			"Analisis kesehatan sprint untuk project (`project_id=%s`, sprint opsional `%s`):\n"+
				"1. Panggil list_sprints untuk menemukan sprint berstatus active (atau gunakan sprint_id yang ditentukan).\n"+
				"2. Panggil get_sprint_burndown untuk melihat tren remaining_points vs completed_points.\n"+
				"3. Panggil list_tasks untuk memetakan distribusi task & story points per kolom status.\n"+
				"4. Untuk task yang tertahan di in-progress/in-review, periksa status PR dan pipeline via get_task_git_ci.\n"+
				"5. Susun laporan ringkas: progres saat ini, risiko keterlambatan, bottleneck, dan kegagalan CI.",
			projID, sprintID,
		)
		return &mcp.GetPromptResult{
			Description: "Panduan merangkum progres dan risiko sprint aktif",
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: msg},
			}},
		}, nil
	})
}
