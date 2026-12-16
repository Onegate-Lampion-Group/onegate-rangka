package storage

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/httpx"
)

type Handler struct {
	svc     *Service
	authSvc *auth.Service
}

func NewHandler(svc *Service, authSvc *auth.Service) *Handler {
	return &Handler{svc: svc, authSvc: authSvc}
}

func (h *Handler) CreatePresignedUpload(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	if _, err := h.authSvc.RequireRole(r.Context(), wsID, au.ID, "member"); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Anda tidak memiliki izin mengunggah berkas")
		return
	}
	if err := auth.RequireAnyScope(r.Context(), auth.ScopeDocsWrite, auth.ScopeTasksWrite); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Scope token tidak mencukupi")
		return
	}
	var req struct {
		Filename  string `json:"filename"`
		MIMEType  string `json:"mime_type"`
		SizeBytes int64  `json:"size_bytes"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	att, err := h.svc.CreatePendingAttachment(r.Context(), wsID, au.ID, req.Filename, req.MIMEType, req.SizeBytes)
	if err != nil {
		switch {
		case errors.Is(err, ErrFileTooLarge):
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, err.Error())
		case errors.Is(err, ErrUnsupportedMIME):
			httpx.WriteError(w, http.StatusUnsupportedMediaType, err.Error())
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "Gagal membuat URL unggah")
		}
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, att)
}

func (h *Handler) Attach(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	if _, err := h.authSvc.RequireRole(r.Context(), wsID, au.ID, "member"); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}
	if err := auth.RequireAnyScope(r.Context(), auth.ScopeDocsWrite, auth.ScopeTasksWrite); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Scope token tidak mencukupi")
		return
	}
	attID, err := uuid.Parse(r.PathValue("attachmentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID lampiran tidak valid")
		return
	}
	var req struct {
		EntityType string `json:"entity_type"`
		EntityID   string `json:"entity_id"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	entityID, err := uuid.Parse(req.EntityID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "entity_id tidak valid")
		return
	}
	if err := h.svc.MarkAttached(r.Context(), attID, wsID, req.EntityType, entityID); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal menautkan lampiran")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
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
	if err := auth.RequireAnyScope(r.Context(), auth.ScopeDocsRead, auth.ScopeTasksRead); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Scope token tidak mencukupi")
		return
	}
	attID, err := uuid.Parse(r.PathValue("attachmentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID lampiran tidak valid")
		return
	}
	urlStr, disp, err := h.svc.GetDownloadURL(r.Context(), attID, wsID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "Lampiran tidak ditemukan")
		return
	}
	w.Header().Set("Content-Disposition", disp)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{
		"url":                 urlStr,
		"content_disposition": disp,
	})
}
