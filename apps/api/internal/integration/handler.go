package integration

import (
	"errors"
	"io"
	"net/http"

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

func (h *Handler) ListProjectIntegrations(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	g, c, err := h.svc.ListProjectIntegrations(r.Context(), projID, au.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}
	if g == nil {
		g = []GitIntegration{}
	}
	if c == nil {
		c = []CIIntegration{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"git": g, "ci": c})
}

func (h *Handler) UpsertGit(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	var req struct {
		Provider      string `json:"provider"`
		RepoFullName  string `json:"repo_full_name"`
		WebhookSecret string `json:"webhook_secret"`
		AccessToken   string `json:"access_token"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Provider == "" || req.RepoFullName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "Provider dan nama repositori wajib diisi")
		return
	}
	gi, err := h.svc.UpsertGitIntegration(r.Context(), projID, au.ID, req.Provider, req.RepoFullName, req.WebhookSecret, req.AccessToken)
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal menyimpan integrasi Git")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, gi)
}

func (h *Handler) UpsertCI(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	projID, err := uuid.Parse(r.PathValue("projectId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID proyek tidak valid")
		return
	}
	var req struct {
		Provider       string `json:"provider"`
		BaseURL        string `json:"base_url"`
		ExternalRepoID string `json:"external_repo_id"`
		APIToken       string `json:"api_token"`
		WebhookSecret  string `json:"webhook_secret"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || req.Provider == "" || req.BaseURL == "" {
		httpx.WriteError(w, http.StatusBadRequest, "Provider dan base URL wajib diisi")
		return
	}
	ciCfg, err := h.svc.UpsertCIIntegration(r.Context(), projID, au.ID, req.Provider, req.BaseURL, req.ExternalRepoID, req.APIToken, req.WebhookSecret)
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal menyimpan integrasi CI")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, ciCfg)
}

func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if provider == "woodpecker" {
		if err := h.svc.ProcessWoodpeckerWebhook(r.Context(), r); err != nil {
			if errors.Is(err, auth.ErrForbidden) {
				httpx.WriteError(w, http.StatusUnauthorized, "Signature webhook tidak valid")
				return
			}
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	linked, err := h.svc.ProcessGitWebhook(r.Context(), provider, r)
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			httpx.WriteError(w, http.StatusUnauthorized, "Signature webhook tidak valid")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok", "linked_tasks": linked})
}

func (h *Handler) GetTaskGitAndCI(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	taskID, err := uuid.Parse(r.PathValue("taskId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID task tidak valid")
		return
	}
	g, c, err := h.svc.GetTaskGitAndCI(r.Context(), taskID, au.ID)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "Task tidak ditemukan")
			return
		}
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}
	if g == nil {
		g = []TaskGitLink{}
	}
	if c == nil {
		c = []CIPipelineRun{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"git_links": g, "pipeline_runs": c})
}

func (h *Handler) RerunPipeline(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	runID, err := uuid.Parse(r.PathValue("runId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID pipeline tidak valid")
		return
	}
	if err := h.svc.RerunPipeline(r.Context(), runID, au.ID); err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "requeued"})
}

func (h *Handler) GetPipelineLogs(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	runID, err := uuid.Parse(r.PathValue("runId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID pipeline tidak valid")
		return
	}
	stepID := r.PathValue("stepId")
	rc, err := h.svc.GetPipelineLogs(r.Context(), runID, au.ID, stepID)
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer func() { _ = rc.Close() }()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
}
