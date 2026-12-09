package docs

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var projID *uuid.UUID
	if pStr := r.URL.Query().Get("project_id"); pStr != "" {
		id, err := uuid.Parse(pStr)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "project_id tidak valid")
			return
		}
		projID = &id
	}
	list, err := h.svc.List(r.Context(), wsID, projID, au.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if list == nil {
		list = []Document{}
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var req struct {
		ProjectID   *uuid.UUID      `json:"project_id"`
		ParentID    *uuid.UUID      `json:"parent_id"`
		Title       string          `json:"title"`
		Slug        string          `json:"slug"`
		DocType     string          `json:"doc_type"`
		ContentJSON json.RawMessage `json:"content_json"`
		ContentMD   string          `json:"content_md"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Title == "" {
		httpx.WriteError(w, http.StatusBadRequest, "Judul dokumen wajib diisi")
		return
	}
	doc, err := h.svc.Create(r.Context(), au.ID, CreateDocInput{
		WorkspaceID: wsID,
		ProjectID:   req.ProjectID,
		ParentID:    req.ParentID,
		Title:       req.Title,
		Slug:        req.Slug,
		DocType:     req.DocType,
		ContentJSON: req.ContentJSON,
		ContentMD:   req.ContentMD,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, doc)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	doc, err := h.svc.GetByID(r.Context(), docID, au.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, doc)
}

func (h *Handler) GetRawMD(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	doc, err := h.svc.GetByID(r.Context(), docID, au.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(doc.ContentMD))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	var req struct {
		Title           *string         `json:"title"`
		DocType         *string         `json:"doc_type"`
		Status          *string         `json:"status"`
		ContentJSON     json.RawMessage `json:"content_json"`
		ContentMD       *string         `json:"content_md"`
		ExpectedVersion int             `json:"expected_version"`
		ChangeSummary   string          `json:"change_summary"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	if ifMatch := r.Header.Get("If-Match"); ifMatch != "" && req.ExpectedVersion == 0 {
		if v, err := strconv.Atoi(ifMatch); err == nil {
			req.ExpectedVersion = v
		}
	}
	doc, err := h.svc.Update(r.Context(), docID, au.ID, UpdateDocInput{
		Title:           req.Title,
		DocType:         req.DocType,
		Status:          req.Status,
		ContentJSON:     req.ContentJSON,
		ContentMD:       req.ContentMD,
		ExpectedVersion: req.ExpectedVersion,
		ChangeSummary:   req.ChangeSummary,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, doc)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	if err := h.svc.SoftDelete(r.Context(), docID, au.ID); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListVersions(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	versions, err := h.svc.ListVersions(r.Context(), docID, au.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if versions == nil {
		versions = []DocumentVersion{}
	}
	httpx.WriteJSON(w, http.StatusOK, versions)
}

func (h *Handler) ListComments(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	comments, err := h.svc.ListComments(r.Context(), docID, au.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	if comments == nil {
		comments = []DocumentComment{}
	}
	httpx.WriteJSON(w, http.StatusOK, comments)
}

func (h *Handler) AddComment(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	var req struct {
		BlockID          *uuid.UUID  `json:"block_id"`
		ParentCommentID  *uuid.UUID  `json:"parent_comment_id"`
		Body             string      `json:"body"`
		MentionedUserIDs []uuid.UUID `json:"mentioned_user_ids"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Body == "" {
		httpx.WriteError(w, http.StatusBadRequest, "Isi komentar wajib diisi")
		return
	}
	c, err := h.svc.AddComment(r.Context(), docID, au.ID, req.BlockID, req.ParentCommentID, req.Body, req.MentionedUserIDs)
	if err != nil {
		writeErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) ResolveComment(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	docID, err := uuid.Parse(r.PathValue("docId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID dokumen tidak valid")
		return
	}
	commentID, err := uuid.Parse(r.PathValue("commentId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID komentar tidak valid")
		return
	}
	var req struct {
		Resolved bool `json:"resolved"`
	}
	_ = httpx.DecodeJSON(r, &req)
	if err := h.svc.ResolveComment(r.Context(), docID, commentID, au.ID, req.Resolved); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrVersionConflict):
		httpx.WriteError(w, http.StatusConflict, "Dokumen telah diubah oleh pengguna lain. Silakan muat ulang.", "version_conflict")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "Dokumen tidak ditemukan")
	case errors.Is(err, auth.ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
	case errors.Is(err, auth.ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "Slug dokumen sudah digunakan")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "Terjadi kesalahan pada server")
	}
}
