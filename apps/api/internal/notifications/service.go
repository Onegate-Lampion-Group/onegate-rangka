package notifications

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/httpx"
	"github.com/rangka/api/internal/realtime"
)

type Notification struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	UserID      uuid.UUID `json:"user_id"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	EntityType  string    `json:"entity_type"`
	EntityID    uuid.UUID `json:"entity_id"`
	IsRead      bool      `json:"is_read"`
	CreatedAt   time.Time `json:"created_at"`
}

type Service struct {
	pool *pgxpool.Pool
	hub  *realtime.Hub
}

func NewService(pool *pgxpool.Pool, hub *realtime.Hub) *Service {
	return &Service{pool: pool, hub: hub}
}

func (s *Service) Create(ctx context.Context, workspaceID, userID uuid.UUID, nType, title, body, entityType string, entityID uuid.UUID) (Notification, error) {
	var n Notification
	err := s.pool.QueryRow(ctx, `
		INSERT INTO notifications (workspace_id, user_id, type, title, body, entity_type, entity_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, workspace_id, user_id, type, title, body, entity_type, entity_id, is_read, created_at
	`, workspaceID, userID, nType, title, body, entityType, entityID).Scan(
		&n.ID, &n.WorkspaceID, &n.UserID, &n.Type, &n.Title, &n.Body, &n.EntityType, &n.EntityID, &n.IsRead, &n.CreatedAt,
	)
	if err == nil && s.hub != nil {
		s.hub.Publish(ctx, realtime.Event{
			WorkspaceID: workspaceID,
			UserID:      userID,
			Type:        "notification.created",
			Payload:     n,
		})
	}
	return n, err
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]Notification, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, user_id, type, title, body, entity_type, entity_id, is_read, created_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 50
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.UserID, &n.Type, &n.Title, &n.Body, &n.EntityType, &n.EntityID, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) MarkRead(ctx context.Context, userID, notifID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE notifications SET is_read = TRUE WHERE id = $1 AND user_id = $2`, notifID, userID)
	return err
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	list, err := h.svc.List(r.Context(), au.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal memuat notifikasi")
		return
	}
	if list == nil {
		list = []Notification{}
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	id, err := uuid.Parse(r.PathValue("notificationId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID notifikasi tidak valid")
		return
	}
	if err := h.svc.MarkRead(r.Context(), au.ID, id); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal menandai notifikasi")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
