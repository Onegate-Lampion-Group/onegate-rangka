package search

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/httpx"
)

type SearchResult struct {
	Kind      string     `json:"kind"` // doc | task
	ID        uuid.UUID  `json:"id"`
	ProjectID *uuid.UUID `json:"project_id"`
	Code      string     `json:"code,omitempty"`
	Title     string     `json:"title"`
	Subtitle  string     `json:"subtitle"`
	Rank      float32    `json:"rank"`
}

type Service struct {
	pool    *pgxpool.Pool
	authSvc *auth.Service
}

func NewService(pool *pgxpool.Pool, authSvc *auth.Service) *Service {
	return &Service{pool: pool, authSvc: authSvc}
}

func (s *Service) SearchWorkspace(ctx context.Context, wsID, userID uuid.UUID, q, kind string, limit int) ([]SearchResult, error) {
	if _, err := s.authSvc.RequireRole(ctx, wsID, userID, "viewer"); err != nil {
		return nil, err
	}

	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "all"
	}
	if kind != "all" && kind != "doc" && kind != "task" {
		return nil, auth.ErrInvalidInput
	}

	allowDocs := auth.HasScope(ctx, auth.ScopeSearchRead) || auth.HasScope(ctx, auth.ScopeDocsRead)
	allowTasks := auth.HasScope(ctx, auth.ScopeSearchRead) || auth.HasScope(ctx, auth.ScopeTasksRead)
	if !allowDocs && !allowTasks {
		return nil, auth.ErrForbidden
	}
	if kind == "doc" && !allowDocs {
		return nil, auth.ErrForbidden
	}
	if kind == "task" && !allowTasks {
		return nil, auth.ErrForbidden
	}

	includeDocs := allowDocs && (kind == "all" || kind == "doc")
	includeTasks := allowTasks && (kind == "all" || kind == "task")

	q = strings.TrimSpace(q)
	if q == "" {
		return []SearchResult{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 25
	}

	var rows pgx.Rows
	var err error
	switch {
	case includeDocs && includeTasks:
		rows, err = s.pool.Query(ctx, `
			WITH query AS (SELECT websearch_to_tsquery('simple', $2) AS tsq)
			SELECT 'doc' AS kind, d.id, d.project_id, '' AS code, d.title, d.doc_type AS subtitle,
			       ts_rank(d.search_vector, query.tsq) AS rank
			FROM documents d, query
			WHERE d.workspace_id = $1 AND d.deleted_at IS NULL AND d.search_vector @@ query.tsq
			UNION ALL
			SELECT 'task' AS kind, t.id, t.project_id, t.code, t.title, t.priority AS subtitle,
			       ts_rank(t.search_vector, query.tsq) AS rank
			FROM tasks t
			JOIN projects p ON p.id = t.project_id, query
			WHERE p.workspace_id = $1 AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND t.search_vector @@ query.tsq
			ORDER BY rank DESC
			LIMIT $3
		`, wsID, q, limit)
	case includeDocs:
		rows, err = s.pool.Query(ctx, `
			WITH query AS (SELECT websearch_to_tsquery('simple', $2) AS tsq)
			SELECT 'doc' AS kind, d.id, d.project_id, '' AS code, d.title, d.doc_type AS subtitle,
			       ts_rank(d.search_vector, query.tsq) AS rank
			FROM documents d, query
			WHERE d.workspace_id = $1 AND d.deleted_at IS NULL AND d.search_vector @@ query.tsq
			ORDER BY rank DESC
			LIMIT $3
		`, wsID, q, limit)
	case includeTasks:
		rows, err = s.pool.Query(ctx, `
			WITH query AS (SELECT websearch_to_tsquery('simple', $2) AS tsq)
			SELECT 'task' AS kind, t.id, t.project_id, t.code, t.title, t.priority AS subtitle,
			       ts_rank(t.search_vector, query.tsq) AS rank
			FROM tasks t
			JOIN projects p ON p.id = t.project_id, query
			WHERE p.workspace_id = $1 AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND t.search_vector @@ query.tsq
			ORDER BY rank DESC
			LIMIT $3
		`, wsID, q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var sr SearchResult
		if err := rows.Scan(&sr.Kind, &sr.ID, &sr.ProjectID, &sr.Code, &sr.Title, &sr.Subtitle, &sr.Rank); err != nil {
			return nil, err
		}
		results = append(results, sr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if results == nil {
		results = []SearchResult{}
	}
	return results, nil
}

type Handler struct {
	svc *Service
}

func NewHandler(pool *pgxpool.Pool, authSvc *auth.Service) *Handler {
	return &Handler{svc: NewService(pool, authSvc)}
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	limit := 25
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		if parsed, parseErr := strconv.Atoi(rawLimit); parseErr == nil {
			limit = parsed
		}
	}
	results, err := h.svc.SearchWorkspace(
		r.Context(),
		wsID,
		au.ID,
		r.URL.Query().Get("q"),
		r.URL.Query().Get("kind"),
		limit,
	)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		case errors.Is(err, auth.ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "Parameter pencarian tidak valid")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "Gagal melakukan pencarian")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, results)
}
