package search

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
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

type Handler struct {
	pool    *pgxpool.Pool
	authSvc *auth.Service
}

func NewHandler(pool *pgxpool.Pool, authSvc *auth.Service) *Handler {
	return &Handler{pool: pool, authSvc: authSvc}
}

func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	if _, err := h.authSvc.RequireRole(r.Context(), wsID, au.ID, "viewer"); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}

	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		httpx.WriteJSON(w, http.StatusOK, []SearchResult{})
		return
	}

	rows, err := h.pool.Query(r.Context(), `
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
		LIMIT 25
	`, wsID, q)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal melakukan pencarian")
		return
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var sr SearchResult
		if err := rows.Scan(&sr.Kind, &sr.ID, &sr.ProjectID, &sr.Code, &sr.Title, &sr.Subtitle, &sr.Rank); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Gagal membaca hasil pencarian")
			return
		}
		results = append(results, sr)
	}
	if results == nil {
		results = []SearchResult{}
	}
	httpx.WriteJSON(w, http.StatusOK, results)
}
