package mcpserver

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/tasks"
)

func (s *Service) registerReadTools() {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	// 1. get_workspace_context
	s.tools = append(s.tools, ToolInfo{
		Name:           "get_workspace_context",
		Description:    "Mengembalikan info workspace terikat PAT, daftar project beserta status kolomnya, dan daftar anggota.",
		RequiredScopes: []string{},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_workspace_context",
		Title:       "Konteks Workspace",
		Description: "Mengembalikan metadata workspace yang terikat dengan PAT, daftar project, status kanban, dan anggota workspace.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		data, err := s.deps.AuthSvc.GetWorkspaceContext(ctx, pat.WorkspaceID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(data)
	})

	// 2. search_workspace
	type searchWorkspaceIn struct {
		Query string `json:"query" jsonschema:"Kata kunci pencarian (full-text search PostgreSQL)"`
		Kind  string `json:"kind,omitempty" jsonschema:"Jenis entitas: all, doc, atau task (default: all)"`
		Limit int    `json:"limit,omitempty" jsonschema:"Jumlah maksimum hasil (default: 25, maks: 100)"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "search_workspace",
		Description:    "Pencarian full-text pada dokumen dan task dalam workspace terfilter sesuai scope read PAT.",
		RequiredScopes: []string{auth.ScopeSearchRead, auth.ScopeDocsRead, auth.ScopeTasksRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "search_workspace",
		Title:       "Cari di Workspace",
		Description: "Mencari dokumen dan task menggunakan PostgreSQL tsvector pada workspace saat ini. Hasil otomatis difilter sesuai scope PAT.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchWorkspaceIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		res, err := s.deps.SearchSvc.SearchWorkspace(ctx, pat.WorkspaceID, user.ID, in.Query, in.Kind, in.Limit)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		return toolJSONResult(map[string]any{"results": res})
	})

	// 3. list_documents
	type listDocumentsIn struct {
		ProjectID string `json:"project_id,omitempty" jsonschema:"Filter UUID project opsional"`
		DocType   string `json:"doc_type,omitempty" jsonschema:"Filter tipe dokumen: prd, code_convention, rfc, adr, runbook, general"`
		Status    string `json:"status,omitempty" jsonschema:"Filter status: draft, in_review, approved, deprecated"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "list_documents",
		Description:    "Daftar metadata dokumen engineering pada workspace (judul, slug, tipe, status, versi).",
		RequiredScopes: []string{auth.ScopeDocsRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_documents",
		Title:       "Daftar Dokumen",
		Description: "Mengambil daftar metadata dokumen pada workspace saat ini dengan filter opsional project_id, doc_type, dan status.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listDocumentsIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		var projID *uuid.UUID
		if strings.TrimSpace(in.ProjectID) != "" {
			parsed, parseErr := uuid.Parse(strings.TrimSpace(in.ProjectID))
			if parseErr != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "project_id harus berupa UUID yang valid.")
			}
			if _, _, err := s.deps.AuthSvc.RequireProjectRole(ctx, parsed, user.ID, "viewer"); err != nil {
				return handleToolServiceError(ctx, err)
			}
			projID = &parsed
		}
		list, err := s.deps.DocsSvc.ListFiltered(ctx, pat.WorkspaceID, projID, in.DocType, in.Status, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		type docSummary struct {
			ID             uuid.UUID  `json:"id"`
			ProjectID      *uuid.UUID `json:"project_id"`
			Title          string     `json:"title"`
			Slug           string     `json:"slug"`
			DocType        string     `json:"doc_type"`
			Status         string     `json:"status"`
			CurrentVersion int        `json:"current_version"`
			UpdatedAt      any        `json:"updated_at"`
		}
		summaries := make([]docSummary, 0, len(list))
		for _, d := range list {
			summaries = append(summaries, docSummary{
				ID:             d.ID,
				ProjectID:      d.ProjectID,
				Title:          d.Title,
				Slug:           d.Slug,
				DocType:        d.DocType,
				Status:         d.Status,
				CurrentVersion: d.CurrentVersion,
				UpdatedAt:      d.UpdatedAt,
			})
		}
		return toolJSONResult(map[string]any{"documents": summaries})
	})

	// 4. get_document
	type getDocumentIn struct {
		DocID         string `json:"doc_id,omitempty" jsonschema:"UUID dokumen"`
		Slug          string `json:"slug,omitempty" jsonschema:"Slug dokumen jika tidak memakai doc_id"`
		IncludeBlocks bool   `json:"include_blocks,omitempty" jsonschema:"Sertakan daftar block_id terstruktur untuk tautan task"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "get_document",
		Description:    "Mengambil isi Markdown, current_version, daftar blok ber-ID (opsional), dan tautan task dokumen.",
		RequiredScopes: []string{auth.ScopeDocsRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_document",
		Title:       "Detail Dokumen",
		Description: "Membaca dokumen berdasarkan doc_id atau slug beserta current_version, content_md, task_links, dan daftar block_id opsional.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getDocumentIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		var doc docs.Document
		switch {
		case strings.TrimSpace(in.DocID) != "":
			docID, parseErr := uuid.Parse(strings.TrimSpace(in.DocID))
			if parseErr != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "doc_id harus berupa UUID yang valid.")
			}
			doc, err = s.deps.DocsSvc.GetByID(ctx, docID, user.ID)
		case strings.TrimSpace(in.Slug) != "":
			doc, err = s.deps.DocsSvc.GetBySlug(ctx, pat.WorkspaceID, in.Slug, user.ID)
		default:
			return toolErrorResult(ctx, "error", "invalid_input", "Sertakan doc_id atau slug dokumen.")
		}
		if err != nil {
			return handleToolServiceError(ctx, err)
		}

		links, _ := s.deps.TasksSvc.ListDocLinksForDocument(ctx, doc.ID, user.ID)
		if links == nil {
			links = []tasks.TaskDocLink{}
		}
		payload := map[string]any{
			"id":              doc.ID,
			"workspace_id":    doc.WorkspaceID,
			"project_id":      doc.ProjectID,
			"parent_id":       doc.ParentID,
			"title":           doc.Title,
			"slug":            doc.Slug,
			"doc_type":        doc.DocType,
			"status":          doc.Status,
			"current_version": doc.CurrentVersion,
			"content_md":      doc.ContentMD,
			"task_links":      links,
			"updated_at":      doc.UpdatedAt,
		}
		if in.IncludeBlocks {
			payload["blocks"] = docs.ExtractBlocks(doc.ContentJSON)
		}
		return toolJSONResult(payload)
	})

	// 5. list_document_comments
	type listDocCommentsIn struct {
		DocID          string `json:"doc_id" jsonschema:"UUID dokumen"`
		OnlyUnresolved bool   `json:"only_unresolved,omitempty" jsonschema:"Jika true, hanya tampilkan komentar yang belum diselesaikan"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "list_document_comments",
		Description:    "Mengambil daftar komentar review pada dokumen atau blok tertentu.",
		RequiredScopes: []string{auth.ScopeDocsRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_document_comments",
		Title:       "Daftar Komentar Dokumen",
		Description: "Membaca daftar komentar review dokumen, dengan opsi penyaringan komentar yang belum diselesaikan.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listDocCommentsIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		docID, parseErr := uuid.Parse(strings.TrimSpace(in.DocID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "doc_id harus berupa UUID yang valid.")
		}
		comments, err := s.deps.DocsSvc.ListComments(ctx, docID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		filtered := make([]docs.DocumentComment, 0, len(comments))
		for _, c := range comments {
			if in.OnlyUnresolved && c.ResolvedAt != nil {
				continue
			}
			filtered = append(filtered, c)
		}
		return toolJSONResult(map[string]any{"comments": filtered})
	})

	// 6. list_tasks
	type listTasksIn struct {
		ProjectID  string `json:"project_id" jsonschema:"UUID project"`
		StatusSlug string `json:"status_slug,omitempty" jsonschema:"Filter slug status kolom (mis. backlog, todo, in-progress, in-review, done)"`
		SprintID   string `json:"sprint_id,omitempty" jsonschema:"Filter UUID sprint"`
		AssigneeID string `json:"assignee_id,omitempty" jsonschema:"Filter UUID pengguna assignee"`
		Priority   string `json:"priority,omitempty" jsonschema:"Filter prioritas: urgent, high, medium, low"`
		Limit      int    `json:"limit,omitempty" jsonschema:"Batas jumlah task (default: 50, maks: 200)"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "list_tasks",
		Description:    "Daftar task dalam project beserta status dan ringkasan roll-up story points.",
		RequiredScopes: []string{auth.ScopeTasksRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_tasks",
		Title:       "Daftar Task",
		Description: "Mengambil daftar task dalam project beserta filter status_slug, sprint_id, assignee_id, priority, dan roll-up story points.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listTasksIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		projID, parseErr := uuid.Parse(strings.TrimSpace(in.ProjectID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "project_id harus berupa UUID yang valid.")
		}
		allTasks, err := s.deps.TasksSvc.ListTasks(ctx, projID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		statuses, err := s.deps.AuthSvc.ListProjectStatuses(ctx, projID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		statusByID := make(map[uuid.UUID]auth.ProjectStatus, len(statuses))
		for _, st := range statuses {
			statusByID[st.ID] = st
		}

		var filterSprintID *uuid.UUID
		if strings.TrimSpace(in.SprintID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.SprintID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "sprint_id harus berupa UUID yang valid.")
			}
			filterSprintID = &id
		}
		var filterAssigneeID *uuid.UUID
		if strings.TrimSpace(in.AssigneeID) != "" {
			id, err := uuid.Parse(strings.TrimSpace(in.AssigneeID))
			if err != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "assignee_id harus berupa UUID yang valid.")
			}
			filterAssigneeID = &id
		}

		limit := in.Limit
		if limit <= 0 || limit > 200 {
			limit = 50
		}

		filteredRaw := make([]tasks.Task, 0, len(allTasks))
		type taskView struct {
			tasks.Task
			StatusSlug string `json:"status_slug,omitempty"`
			StatusName string `json:"status_name,omitempty"`
		}
		views := make([]taskView, 0, len(allTasks))
		for _, tk := range allTasks {
			st := statusByID[tk.StatusID]
			if in.StatusSlug != "" && !strings.EqualFold(st.Slug, strings.TrimSpace(in.StatusSlug)) {
				continue
			}
			if filterSprintID != nil && (tk.SprintID == nil || *tk.SprintID != *filterSprintID) {
				continue
			}
			if filterAssigneeID != nil && (tk.AssigneeID == nil || *tk.AssigneeID != *filterAssigneeID) {
				continue
			}
			if in.Priority != "" && !strings.EqualFold(tk.Priority, strings.TrimSpace(in.Priority)) {
				continue
			}
			filteredRaw = append(filteredRaw, tk)
			views = append(views, taskView{
				Task:       tk,
				StatusSlug: st.Slug,
				StatusName: st.Name,
			})
			if len(views) >= limit {
				break
			}
		}

		return toolJSONResult(map[string]any{
			"tasks":   views,
			"rollups": tasks.ComputeColumnRollup(filteredRaw),
		})
	})

	// 7. get_task
	type getTaskIn struct {
		Code   string `json:"code,omitempty" jsonschema:"Kode task seperti RGK-12"`
		TaskID string `json:"task_id,omitempty" jsonschema:"UUID task jika tidak memakai code"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "get_task",
		Description:    "Detail task lengkap beserta doc_links, komentar, aktivitas, git_links, dan pipeline_runs CI.",
		RequiredScopes: []string{auth.ScopeTasksRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_task",
		Title:       "Detail Task",
		Description: "Mengambil detail task lengkap berdasarkan code (mis. RGK-12) atau task_id, termasuk doc_links, komentar, aktivitas, dan status Git/CI.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getTaskIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		var detail tasks.TaskDetail
		switch {
		case strings.TrimSpace(in.TaskID) != "":
			taskID, parseErr := uuid.Parse(strings.TrimSpace(in.TaskID))
			if parseErr != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "task_id harus berupa UUID yang valid.")
			}
			detail, err = s.deps.TasksSvc.GetTaskByID(ctx, taskID, user.ID)
		case strings.TrimSpace(in.Code) != "":
			taskID, resolveErr := s.resolveWorkspaceTaskID(ctx, pat.WorkspaceID, "", in.Code)
			if resolveErr != nil {
				return handleToolServiceError(ctx, resolveErr)
			}
			detail, err = s.deps.TasksSvc.GetTaskByID(ctx, taskID, user.ID)
		default:
			return toolErrorResult(ctx, "error", "invalid_input", "Sertakan code (mis. RGK-1) atau task_id.")
		}
		if err != nil {
			return handleToolServiceError(ctx, err)
		}

		gitLinks, pipelineRuns, _ := s.deps.IntSvc.GetTaskGitAndCI(ctx, detail.Task.ID, user.ID)
		return toolJSONResult(map[string]any{
			"task":          detail.Task,
			"doc_links":     detail.DocLinks,
			"comments":      detail.Comments,
			"activities":    detail.Activities,
			"git_links":     gitLinks,
			"pipeline_runs": pipelineRuns,
		})
	})

	// 8. list_sprints
	type listSprintsIn struct {
		ProjectID string `json:"project_id" jsonschema:"UUID project"`
		Status    string `json:"status,omitempty" jsonschema:"Filter status sprint: planned, active, completed"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "list_sprints",
		Description:    "Daftar sprint pada project (planned, active, completed) beserta kapasitas poin.",
		RequiredScopes: []string{auth.ScopeTasksRead, auth.ScopeSprintsRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "list_sprints",
		Title:       "Daftar Sprint",
		Description: "Mengambil daftar sprint pada suatu project dengan filter opsional status (planned, active, completed).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listSprintsIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		projID, parseErr := uuid.Parse(strings.TrimSpace(in.ProjectID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "project_id harus berupa UUID yang valid.")
		}
		list, err := s.deps.TasksSvc.ListSprints(ctx, projID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		out := make([]tasks.Sprint, 0, len(list))
		for _, sp := range list {
			if in.Status != "" && !strings.EqualFold(sp.Status, strings.TrimSpace(in.Status)) {
				continue
			}
			out = append(out, sp)
		}
		return toolJSONResult(map[string]any{"sprints": out})
	})

	// 9. get_sprint_burndown
	type getSprintBurndownIn struct {
		SprintID string `json:"sprint_id" jsonschema:"UUID sprint"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "get_sprint_burndown",
		Description:    "Snapshot burndown harian sprint (remaining_points dan completed_points).",
		RequiredScopes: []string{auth.ScopeTasksRead, auth.ScopeSprintsRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_sprint_burndown",
		Title:       "Burndown Sprint",
		Description: "Mengambil data snapshot burndown harian sprint.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getSprintBurndownIn) (*mcp.CallToolResult, any, error) {
		user, _, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		sprintID, parseErr := uuid.Parse(strings.TrimSpace(in.SprintID))
		if parseErr != nil {
			return toolErrorResult(ctx, "error", "invalid_input", "sprint_id harus berupa UUID yang valid.")
		}
		snaps, err := s.deps.TasksSvc.ListSprintSnapshots(ctx, sprintID, user.ID)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		if snaps == nil {
			snaps = []tasks.SprintSnapshot{}
		}
		return toolJSONResult(map[string]any{"snapshots": snaps})
	})

	// 10. get_task_git_ci
	type getTaskGitCIIn struct {
		TaskID string `json:"task_id,omitempty" jsonschema:"UUID task"`
		Code   string `json:"code,omitempty" jsonschema:"Kode task (mis. RGK-12) jika tidak memakai task_id"`
	}
	s.tools = append(s.tools, ToolInfo{
		Name:           "get_task_git_ci",
		Description:    "Informasi branch/PR Git serta eksekusi pipeline Woodpecker CI terkait task.",
		RequiredScopes: []string{auth.ScopeTasksRead, auth.ScopeGitCIRead},
		MinRole:        "viewer",
		Mode:           "read",
	})
	mcp.AddTool(s.mcpServer, &mcp.Tool{
		Name:        "get_task_git_ci",
		Title:       "Status Git & CI Task",
		Description: "Mengambil tautan branch/Pull Request Git dan riwayat eksekusi pipeline CI untuk sebuah task.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getTaskGitCIIn) (*mcp.CallToolResult, any, error) {
		user, pat, err := requireMCPAuth(ctx)
		if err != nil {
			return handleToolServiceError(ctx, err)
		}
		switch {
		case strings.TrimSpace(in.TaskID) != "":
			taskID, parseErr := uuid.Parse(strings.TrimSpace(in.TaskID))
			if parseErr != nil {
				return toolErrorResult(ctx, "error", "invalid_input", "task_id harus berupa UUID yang valid.")
			}
			gitLinks, runs, err := s.deps.IntSvc.GetTaskGitAndCI(ctx, taskID, user.ID)
			if err != nil {
				return handleToolServiceError(ctx, err)
			}
			return toolJSONResult(map[string]any{"task_id": taskID, "git_links": gitLinks, "pipeline_runs": runs})
		case strings.TrimSpace(in.Code) != "":
			taskID, gitLinks, runs, err := s.deps.IntSvc.GetTaskGitAndCIByCode(ctx, pat.WorkspaceID, strings.TrimSpace(in.Code), user.ID)
			if err != nil {
				return handleToolServiceError(ctx, err)
			}
			return toolJSONResult(map[string]any{"task_id": taskID, "git_links": gitLinks, "pipeline_runs": runs})
		default:
			return toolErrorResult(ctx, "error", "invalid_input", "Sertakan task_id atau code task.")
		}
	})
}
