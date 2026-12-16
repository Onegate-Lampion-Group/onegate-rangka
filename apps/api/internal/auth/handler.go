package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/rangka/api/internal/httpx"
)

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	u, sessionID, err := h.svc.Register(r.Context(), req.Email, req.Name, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrConflict):
			httpx.WriteError(w, http.StatusConflict, "Email sudah terdaftar")
		case errors.Is(err, ErrInvalidInput):
			httpx.WriteError(w, http.StatusBadRequest, "Email, nama, dan kata sandi (min. 8 karakter) wajib diisi")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "Gagal mendaftarkan pengguna")
		}
		return
	}
	h.setSessionCookie(w, sessionID)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	u, sessionID, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "Email atau kata sandi salah")
		return
	}
	h.setSessionCookie(w, sessionID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_ = h.svc.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	au, ok := UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "Autentikasi diperlukan")
		return
	}
	u, err := h.svc.GetUserByID(r.Context(), au.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "Pengguna tidak ditemukan")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

func (h *Handler) CreatePAT(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	var req struct {
		WorkspaceID string     `json:"workspace_id"`
		Name        string     `json:"name"`
		Scopes      []string   `json:"scopes"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	wsID, err := uuid.Parse(req.WorkspaceID)
	if err != nil || req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "workspace_id dan nama token wajib diisi")
		return
	}
	pat, err := h.svc.CreatePAT(r.Context(), au.ID, wsID, req.Name, req.Scopes, req.ExpiresAt)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, pat)
}

func (h *Handler) ListPATs(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	pats, err := h.svc.ListPATs(r.Context(), au.ID)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	if pats == nil {
		pats = []PAT{}
	}
	httpx.WriteJSON(w, http.StatusOK, pats)
}

func (h *Handler) DeletePAT(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	patID, err := uuid.Parse(r.PathValue("patId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID token tidak valid")
		return
	}
	if err := h.svc.DeletePAT(r.Context(), au.ID, patID); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	list, err := h.svc.ListWorkspaces(r.Context(), au.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal memuat workspace")
		return
	}
	if list == nil {
		list = []Workspace{}
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	var req struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	ws, err := h.svc.CreateWorkspace(r.Context(), au.ID, req.Name, req.Slug)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ws)
}

func (h *Handler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var req struct {
		Name       string `json:"name"`
		Slug       string `json:"slug"`
		MCPEnabled *bool  `json:"mcp_enabled"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	ws, err := h.svc.UpdateWorkspace(r.Context(), wsID, au.ID, req.Name, req.Slug, req.MCPEnabled)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ws)
}

func (h *Handler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var req struct {
		ConfirmSlug string `json:"confirm_slug"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Konfirmasi slug wajib diisi dalam format JSON")
		return
	}
	if err := h.svc.DeleteWorkspace(r.Context(), wsID, au.ID, req.ConfirmSlug); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListWorkspaceMembers(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	members, err := h.svc.ListWorkspaceMembers(r.Context(), wsID, au.ID)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	if members == nil {
		members = []WorkspaceMember{}
	}
	httpx.WriteJSON(w, http.StatusOK, members)
}

func (h *Handler) AddWorkspaceMember(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	m, err := h.svc.AddWorkspaceMember(r.Context(), wsID, au.ID, req.Email, req.Role)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, m)
}

func (h *Handler) UpdateWorkspaceMember(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	memberID, err := uuid.Parse(r.PathValue("memberId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID anggota tidak valid")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	m, err := h.svc.UpdateWorkspaceMember(r.Context(), wsID, au.ID, memberID, req.Role)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, m)
}

func (h *Handler) RemoveWorkspaceMember(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	memberID, err := uuid.Parse(r.PathValue("memberId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID anggota tidak valid")
		return
	}
	if err := h.svc.RemoveWorkspaceMember(r.Context(), wsID, au.ID, memberID); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListProjects(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	list, err := h.svc.ListProjects(r.Context(), wsID, au.ID)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	if list == nil {
		list = []Project{}
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	var req struct {
		Key             string `json:"key"`
		Name            string `json:"name"`
		StoryPointScale string `json:"story_point_scale"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	p, err := h.svc.CreateProject(r.Context(), wsID, au.ID, req.Key, req.Name, req.StoryPointScale)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, p)
}

func (h *Handler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	var req struct {
		Name            string `json:"name"`
		StoryPointScale string `json:"story_point_scale"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	p, err := h.svc.UpdateProject(r.Context(), projID, au.ID, req.Name, req.StoryPointScale)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) DeleteProject(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	if err := h.svc.DeleteProject(r.Context(), projID, au.ID); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListProjectStatuses(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	list, err := h.svc.ListProjectStatuses(r.Context(), projID, au.ID)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	if list == nil {
		list = []ProjectStatus{}
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) DeleteProjectStatus(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	statusID, err := uuid.Parse(r.PathValue("statusId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID status tidak valid")
		return
	}
	if err := h.svc.DeleteProjectStatus(r.Context(), projID, statusID, au.ID); err != nil {
		writeServiceErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) CreateProjectStatus(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Slug     string `json:"slug"`
		Category string `json:"category"`
		Color    string `json:"color"`
		Position *int   `json:"position"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	st, err := h.svc.CreateProjectStatus(r.Context(), projID, au.ID, req.Name, req.Slug, req.Category, req.Color, req.Position)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, st)
}

func (h *Handler) UpdateProjectStatus(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	statusID, err := uuid.Parse(r.PathValue("statusId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID status tidak valid")
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Category *string `json:"category"`
		Color    *string `json:"color"`
		Position *int    `json:"position"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	st, err := h.svc.UpdateProjectStatus(r.Context(), projID, statusID, au.ID, req.Name, req.Category, req.Color, req.Position)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, st)
}

func (h *Handler) ReorderProjectStatuses(w http.ResponseWriter, r *http.Request) {
	au, _ := UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	var req struct {
		StatusIDs []string `json:"status_ids"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}
	ids := make([]uuid.UUID, 0, len(req.StatusIDs))
	for _, raw := range req.StatusIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "ID status tidak valid")
			return
		}
		ids = append(ids, id)
	}
	list, err := h.svc.ReorderProjectStatuses(r.Context(), projID, au.ID, ids)
	if err != nil {
		writeServiceErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, sessionID string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionID,
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func writeServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "Anda tidak memiliki izin untuk aksi ini")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "Data tidak ditemukan")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "Data sudah ada")
	case errors.Is(err, ErrStatusHasTask):
		httpx.WriteError(w, http.StatusConflict, "Status tidak dapat dihapus karena masih memiliki task aktif")
	case errors.Is(err, ErrLastOwner):
		httpx.WriteError(w, http.StatusBadRequest, "Tidak dapat mengubah atau menghapus owner terakhir")
	case errors.Is(err, ErrConfirmMismatch):
		httpx.WriteError(w, http.StatusBadRequest, "Konfirmasi slug workspace tidak sesuai")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "Input tidak valid")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "Terjadi kesalahan pada server")
	}
}
