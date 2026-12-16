package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/tasks"
)

func (s *Service) registerWriteTools() {
	destructiveFalse := false
	additiveHints := &mcp.ToolAnnotations{DestructiveHint: &destructiveFalse}

	// 11. create_document
	type createDocumentIn struct {
		Title     string `json:"title" jsonschema:"Judul dokumen"`
		ContentMD string `json:"content_md" jsonschema:"Isi dokumen dalam format Markdown"`
		ProjectID string `json:"project_id,omitempty" jsonschema:"UUID project opsional"`
		DocType   string `json:"doc_type,omitempty" jsonschema:"Tipe dokumen: prd, code_convention, rfc, adr, runbook, general"`
		Slug      string `json:"slug,omitempty" jsonschema:"Slug unik opsional"`
		ParentID  string `json:"parent_id,omitempty" jsonschema:"UUID dokumen induk opsional"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "create_document",
		Description:    "Membuat dokumen baru dari Markdown dan mengonversinya otomatis ke Tiptap JSON ber-UUID blok (Rev.0).",
		RequiredScopes: []string{auth.ScopeDocsWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_document",
		Title:       "Buat Dokumen",
		Description: "Membuat dokumen engineering baru dengan content_md yang otomatis dikonversi ke Tiptap JSON ber-ID blok.",
		Annotations: additiveHints,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createDocumentIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		if strings.TrimSpace(in.Title) == "" {
			return toolErrorResult(ctx, "error", "invalid_input", "Judul dokumen (title) wajib diisi.")
		}
		var projID *uuid.UUID
		if strings.TrimSpace(in.ProjectID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.ProjectID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "project_id harus berupa UUID yang valid.")
			}
			if _, _, err := s.deps.AuthSvc.RequireProjectRole(ctx, id, user.ID, "member"); err != nil {
				return handleToolServiceError(ctx, err)
			}
			projID = &id
		}
		var parentID *uuid.UUID
		if strings.TrimSpace(in.ParentID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.ParentID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "parent_id harus berupa UUID yang valid.")
			}
			parentID = &id
		}

		doc, err := s.deps.DocsSvc.Create(ctx, user.ID, docs.CreateDocInput{
			WorkspaceID: pat.WorkspaceID,
			ProjectID:   projID,
			ParentID:    parentID,
			Title:       strings.TrimSpace(in.Title),
			Slug:        strings.TrimSpace(in.Slug),
			DocType:     strings.TrimSpace(in.DocType),
			ContentMD:   in.ContentMD,
		})
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(map[string]any{
			"document": doc,
			"blocks":   docs.ExtractBlocks(doc.ContentJSON),
		})
	})

	// 12. update_document
	type updateDocumentIn struct {
		DocID           string  `json:"doc_id" jsonschema:"UUID dokumen yang akan diperbarui"`
		ExpectedVersion int     `json:"expected_version" jsonschema:"Wajib: current_version dokumen untuk optimistic locking"`
		ContentMD       *string `json:"content_md,omitempty" jsonschema:"Isi dokumen Markdown baru (opsional)"`
		Title           *string `json:"title,omitempty" jsonschema:"Judul baru (opsional)"`
		Status          *string `json:"status,omitempty" jsonschema:"Status baru: draft, in_review, approved, deprecated"`
		ChangeSummary   string  `json:"change_summary" jsonschema:"Ringkasan perubahan untuk riwayat versi"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "update_document",
		Description:    "Memperbarui dokumen dengan optimistic locking wajib serta two-pass block matching agar tautan task tetap sinkron.",
		RequiredScopes: []string{auth.ScopeDocsWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_document",
		Title:       "Perbarui Dokumen",
		Description: "Memperbarui dokumen dengan expected_version wajib dan two-pass block matching saat content_md dikirim.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateDocumentIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		docID, parseErr := uuid.Parse(strings.TrimSpace(in.DocID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "doc_id harus berupa UUID yang valid.")
		}
		if in.ExpectedVersion <= 0 {
			return toolErrorResult(ctx, "error", "invalid_input", "expected_version (> 0) wajib disertakan. Panggil get_document terlebih dahulu untuk mendapatkan current_version.")
		}

		updated, err := s.deps.DocsSvc.Update(ctx, docID, user.ID, docs.UpdateDocInput{
			Title:           in.Title,
			Status:          in.Status,
			ContentMD:       in.ContentMD,
			ExpectedVersion: in.ExpectedVersion,
			ChangeSummary:   strings.TrimSpace(in.ChangeSummary),
		})
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(map[string]any{
			"document": updated,
			"blocks":   docs.ExtractBlocks(updated.ContentJSON),
		})
	})

	// 13. add_document_comment
	type addDocCommentIn struct {
		DocID           string `json:"doc_id" jsonschema:"UUID dokumen"`
		Body            string `json:"body" jsonschema:"Isi komentar review"`
		BlockID         string `json:"block_id,omitempty" jsonschema:"UUID blok dokumen opsional untuk komentar inline"`
		ParentCommentID string `json:"parent_comment_id,omitempty" jsonschema:"UUID komentar induk opsional untuk balasan"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "add_document_comment",
		Description:    "Menambahkan komentar review pada dokumen atau block_id tertentu.",
		RequiredScopes: []string{auth.ScopeDocsWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "add_document_comment",
		Title:       "Komentari Dokumen",
		Description: "Menambahkan komentar review pada dokumen atau block_id spesifik.",
		Annotations: additiveHints,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addDocCommentIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		docID, parseErr := uuid.Parse(strings.TrimSpace(in.DocID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "doc_id harus berupa UUID yang valid.")
		}
		if strings.TrimSpace(in.Body) == "" {
			return toolErrorResult(ctx, "error", "invalid_input", "Isi komentar (body) wajib diisi.")
		}
		var blockID *uuid.UUID
		if strings.TrimSpace(in.BlockID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.BlockID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "block_id harus berupa UUID yang valid.")
			}
			blockID = &id
		}
		var parentID *uuid.UUID
		if strings.TrimSpace(in.ParentCommentID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.ParentCommentID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "parent_comment_id harus berupa UUID yang valid.")
			}
			parentID = &id
		}
		c, err := s.deps.DocsSvc.AddComment(ctx, docID, user.ID, blockID, parentID, strings.TrimSpace(in.Body), nil)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(c)
	})

	// 14. create_task
	type docLinkIn struct {
		DocumentID string `json:"document_id" jsonschema:"UUID dokumen PRD/RFC sumber"`
		BlockID    string `json:"block_id,omitempty" jsonschema:"UUID blok dokumen target opsional"`
		BlockText  string `json:"block_text,omitempty" jsonschema:"Teks blok untuk hash sinkronisasi (opsional jika block_id valid)"`
	}
	type createTaskIn struct {
		ProjectID     string     `json:"project_id" jsonschema:"UUID project"`
		Title         string     `json:"title" jsonschema:"Judul task"`
		DescriptionMD string     `json:"description_md,omitempty" jsonschema:"Deskripsi task dalam format Markdown"`
		Priority      string     `json:"priority,omitempty" jsonschema:"Prioritas: urgent, high, medium, low"`
		StoryPoints   *int       `json:"story_points,omitempty" jsonschema:"Story points numerik"`
		TShirtSize    string     `json:"tshirt_size,omitempty" jsonschema:"Alternatif estimasi T-Shirt: XS, S, M, L, XL"`
		StatusID      string     `json:"status_id,omitempty" jsonschema:"UUID status awal opsional"`
		SprintID      string     `json:"sprint_id,omitempty" jsonschema:"UUID sprint opsional"`
		ParentTaskID  string     `json:"parent_task_id,omitempty" jsonschema:"UUID task induk untuk subtask"`
		AssigneeID    string     `json:"assignee_id,omitempty" jsonschema:"UUID pengguna assignee opsional"`
		DocLink       *docLinkIn `json:"doc_link,omitempty" jsonschema:"Tautan traceability ke blok dokumen"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "create_task",
		Description:    "Membuat task baru dengan kode sekuensial atomik, deskripsi Markdown, dan tautan blok dokumen opsional.",
		RequiredScopes: []string{auth.ScopeTasksWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "create_task",
		Title:       "Buat Task",
		Description: "Membuat task baru pada project beserta dukungan description_md dan tautan doc_link untuk Doc-to-Task Traceability.",
		Annotations: additiveHints,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		projID, parseErr := uuid.Parse(strings.TrimSpace(in.ProjectID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "project_id harus berupa UUID yang valid.")
		}
		if strings.TrimSpace(in.Title) == "" {
			return toolErrorResult(ctx, "error", "invalid_input", "Judul task (title) wajib diisi.")
		}

		pts := in.StoryPoints
		if pts == nil && strings.TrimSpace(in.TShirtSize) != "" {
			if parsedPts, ok := tasks.ParseStoryPointInput(in.TShirtSize); ok {
				pts = &parsedPts
			}
		}

		taskIn := tasks.CreateTaskInput{
			ProjectID:     projID,
			Title:         strings.TrimSpace(in.Title),
			DescriptionMD: in.DescriptionMD,
			Priority:      strings.TrimSpace(in.Priority),
			StoryPoints:   pts,
		}
		if err := parseOptionalUUID(in.StatusID, &taskIn.StatusID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "status_id harus berupa UUID yang valid.")
		}
		if err := parseOptionalUUID(in.SprintID, &taskIn.SprintID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "sprint_id harus berupa UUID yang valid.")
		}
		if err := parseOptionalUUID(in.ParentTaskID, &taskIn.ParentTaskID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "parent_task_id harus berupa UUID yang valid.")
		}
		if err := parseOptionalUUID(in.AssigneeID, &taskIn.AssigneeID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "assignee_id harus berupa UUID yang valid.")
		}

		if in.DocLink != nil {
			docID, err := uuid.Parse(strings.TrimSpace(in.DocLink.DocumentID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "doc_link.document_id harus berupa UUID yang valid.")
			}
			// Verify the target document belongs to the PAT's bound workspace.
			var docWS uuid.UUID
			if err := s.deps.Pool.QueryRow(ctx, `SELECT workspace_id FROM documents WHERE id = $1 AND deleted_at IS NULL`, docID).Scan(&docWS); err != nil {
				return toolErrorResult(ctx, "error", "not_found", "Dokumen pada doc_link tidak ditemukan.")
			}
			if docWS != pat.WorkspaceID {
				return toolErrorResult(ctx, "denied", "forbidden", "Dokumen pada doc_link tidak berada dalam workspace PAT.")
			}
			var blkID *uuid.UUID
			if err := parseOptionalUUID(in.DocLink.BlockID, &blkID); err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "doc_link.block_id harus berupa UUID yang valid.")
			}
			taskIn.DocLink = &struct {
				DocumentID uuid.UUID
				BlockID    *uuid.UUID
				BlockText  string
			}{
				DocumentID: docID,
				BlockID:    blkID,
				BlockText:  in.DocLink.BlockText,
			}
		}

		created, err := s.deps.TasksSvc.CreateTask(ctx, user.ID, taskIn)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(created)
	})

	// 15. update_task
	type updateTaskIn struct {
		TaskID        string  `json:"task_id,omitempty" jsonschema:"UUID task"`
		Code          string  `json:"code,omitempty" jsonschema:"Kode task (mis. RGK-12) jika tidak memakai task_id"`
		Title         *string `json:"title,omitempty" jsonschema:"Judul baru"`
		DescriptionMD *string `json:"description_md,omitempty" jsonschema:"Deskripsi Markdown baru"`
		StatusID      string  `json:"status_id,omitempty" jsonschema:"UUID status kolom baru"`
		StatusSlug    string  `json:"status_slug,omitempty" jsonschema:"Slug status kolom (alternatif status_id, mis. in-progress, done)"`
		Priority      *string `json:"priority,omitempty" jsonschema:"Prioritas baru: urgent, high, medium, low"`
		StoryPoints   *int    `json:"story_points,omitempty" jsonschema:"Story points baru"`
		SprintID      string  `json:"sprint_id,omitempty" jsonschema:"UUID sprint baru"`
		ClearSprint   bool    `json:"clear_sprint,omitempty" jsonschema:"Jika true, keluarkan task dari sprint ke backlog"`
		AssigneeID    string  `json:"assignee_id,omitempty" jsonschema:"UUID assignee baru"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "update_task",
		Description:    "Memperbarui task, mencatat riwayat aktivitas, dan mempublikasikan event real-time.",
		RequiredScopes: []string{auth.ScopeTasksWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "update_task",
		Title:       "Perbarui Task",
		Description: "Memperbarui atribut task (judul, deskripsi Markdown, status/status_slug, prioritas, story points, sprint, assignee).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		taskID, err := s.resolveWorkspaceTaskID(ctx, pat.WorkspaceID, in.TaskID, in.Code)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}

		upd := tasks.UpdateTaskInput{
			Title:         in.Title,
			DescriptionMD: in.DescriptionMD,
			Priority:      in.Priority,
			StoryPoints:   in.StoryPoints,
			ClearSprint:   in.ClearSprint,
		}
		if err := parseOptionalUUID(in.StatusID, &upd.StatusID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "status_id harus berupa UUID yang valid.")
		}
		if upd.StatusID == nil && strings.TrimSpace(in.StatusSlug) != "" {
			var statusID uuid.UUID
			err := s.deps.Pool.QueryRow(ctx, `
				SELECT ps.id
				FROM project_statuses ps
				JOIN tasks t ON t.project_id = ps.project_id
				WHERE t.id = $1 AND LOWER(ps.slug) = LOWER($2)
			`, taskID, strings.TrimSpace(in.StatusSlug)).Scan(&statusID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return toolErrorResult(ctx, "error", "not_found", "status_slug tidak ditemukan pada project task ini.")
				}
				return handleToolServiceError(ctx, err)
			}
			upd.StatusID = &statusID
		}
		if err := parseOptionalUUID(in.SprintID, &upd.SprintID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "sprint_id harus berupa UUID yang valid.")
		}
		if err := parseOptionalUUID(in.AssigneeID, &upd.AssigneeID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "assignee_id harus berupa UUID yang valid.")
		}

		updated, err := s.deps.TasksSvc.UpdateTask(ctx, taskID, user.ID, upd)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(updated)
	})

	// 16. add_task_comment
	type addTaskCommentIn struct {
		TaskID   string `json:"task_id,omitempty" jsonschema:"UUID task"`
		Code     string `json:"code,omitempty" jsonschema:"Kode task (mis. RGK-12) jika tidak memakai task_id"`
		Body     string `json:"body" jsonschema:"Isi komentar"`
		ParentID string `json:"parent_id,omitempty" jsonschema:"UUID komentar induk opsional"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "add_task_comment",
		Description:    "Menambahkan komentar pada task.",
		RequiredScopes: []string{auth.ScopeTasksWrite},
		MinRole:        "member",
		Mode:           "write",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "add_task_comment",
		Title:       "Komentari Task",
		Description: "Menambahkan komentar pada task berdasarkan task_id atau code.",
		Annotations: additiveHints,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addTaskCommentIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		if strings.TrimSpace(in.Body) == "" {
			return toolErrorResult(ctx, "error", "invalid_input", "Isi komentar (body) wajib diisi.")
		}
		taskID, err := s.resolveWorkspaceTaskID(ctx, pat.WorkspaceID, in.TaskID, in.Code)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		var parentID *uuid.UUID
		if err := parseOptionalUUID(in.ParentID, &parentID); err != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "parent_id harus berupa UUID yang valid.")
		}
		c, err := s.deps.TasksSvc.AddComment(ctx, taskID, user.ID, parentID, strings.TrimSpace(in.Body), nil)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(c)
	})
}

func parseOptionalUUID(raw string, dst **uuid.UUID) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return err
	}
	*dst = &id
	return nil
}

func (s *Service) resolveWorkspaceTaskID(ctx context.Context, workspaceID uuid.UUID, taskIDStr, codeStr string) (uuid.UUID, error) {
	if trimmed := strings.TrimSpace(taskIDStr); trimmed != "" {
		id, err := uuid.Parse(trimmed)
		if err != nil {
			return uuid.Nil, auth.ErrInvalidInput
		}
		var taskWS uuid.UUID
		err = s.deps.Pool.QueryRow(ctx, `
			SELECT p.workspace_id
			FROM tasks t
			JOIN projects p ON p.id = t.project_id
			WHERE t.id = $1 AND t.deleted_at IS NULL AND p.deleted_at IS NULL
		`, id).Scan(&taskWS)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, tasks.ErrNotFound
			}
			return uuid.Nil, err
		}
		if taskWS != workspaceID {
			return uuid.Nil, auth.ErrForbidden
		}
		return id, nil
	}

	if code := strings.TrimSpace(codeStr); code != "" {
		var id uuid.UUID
		err := s.deps.Pool.QueryRow(ctx, `
			SELECT t.id
			FROM tasks t
			JOIN projects p ON p.id = t.project_id
			WHERE p.workspace_id = $1 AND UPPER(t.code) = UPPER($2) AND t.deleted_at IS NULL AND p.deleted_at IS NULL
		`, workspaceID, code).Scan(&id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, tasks.ErrNotFound
			}
			return uuid.Nil, err
		}
		return id, nil
	}
	return uuid.Nil, auth.ErrInvalidInput
}
