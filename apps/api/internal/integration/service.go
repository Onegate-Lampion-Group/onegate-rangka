package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/crypto"
	"github.com/rangka/api/internal/integration/ci"
	"github.com/rangka/api/internal/integration/git"
	"github.com/rangka/api/internal/notifications"
	"github.com/rangka/api/internal/realtime"
	"github.com/redis/go-redis/v9"
)

type GitIntegration struct {
	ID           uuid.UUID `json:"id"`
	ProjectID    uuid.UUID `json:"project_id"`
	Provider     string    `json:"provider"`
	RepoFullName string    `json:"repo_full_name"`
	KeyVersion   int       `json:"key_version"`
	CreatedAt    time.Time `json:"created_at"`
}

type CIIntegration struct {
	ID             uuid.UUID `json:"id"`
	ProjectID      uuid.UUID `json:"project_id"`
	Provider       string    `json:"provider"`
	BaseURL        string    `json:"base_url"`
	ExternalRepoID string    `json:"external_repo_id"`
	KeyVersion     int       `json:"key_version"`
	CreatedAt      time.Time `json:"created_at"`
}

type TaskGitLink struct {
	ID            uuid.UUID `json:"id"`
	TaskID        uuid.UUID `json:"task_id"`
	Provider      string    `json:"provider"`
	BranchName    string    `json:"branch_name"`
	PRNumber      int       `json:"pr_number"`
	PRTitle       string    `json:"pr_title"`
	PRURL         string    `json:"pr_url"`
	PRState       string    `json:"pr_state"`
	LastCommitSHA string    `json:"last_commit_sha"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type CIPipelineRun struct {
	ID                 uuid.UUID       `json:"id"`
	CIIntegrationID    uuid.UUID       `json:"ci_integration_id"`
	TaskID             *uuid.UUID      `json:"task_id"`
	ExternalPipelineID string          `json:"external_pipeline_id"`
	PipelineNumber     int             `json:"pipeline_number"`
	Branch             string          `json:"branch"`
	CommitSHA          string          `json:"commit_sha"`
	Event              string          `json:"event"`
	Status             string          `json:"status"`
	StepsJSON          json.RawMessage `json:"steps_json"`
	WebURL             string          `json:"web_url"`
	StartedAt          *time.Time      `json:"started_at"`
	FinishedAt         *time.Time      `json:"finished_at"`
	CreatedAt          time.Time       `json:"created_at"`
}

type Service struct {
	pool     *pgxpool.Pool
	rdb      *redis.Client
	cipher   *crypto.Cipher
	authSvc  *auth.Service
	notifSvc *notifications.Service
	hub      *realtime.Hub
}

func NewService(pool *pgxpool.Pool, rdb *redis.Client, cipher *crypto.Cipher, authSvc *auth.Service, notifSvc *notifications.Service, hub *realtime.Hub) *Service {
	return &Service{pool: pool, rdb: rdb, cipher: cipher, authSvc: authSvc, notifSvc: notifSvc, hub: hub}
}

func (s *Service) UpsertGitIntegration(ctx context.Context, projectID, userID uuid.UUID, provider, repoFullName, webhookSecret, accessToken string) (GitIntegration, error) {
	if err := auth.RequireSessionOrInternal(ctx); err != nil {
		return GitIntegration{}, err
	}
	if _, _, err := s.authSvc.RequireProjectRole(ctx, projectID, userID, "admin"); err != nil {
		return GitIntegration{}, err
	}
	encSecret, err := s.cipher.Encrypt(webhookSecret)
	if err != nil {
		return GitIntegration{}, err
	}
	encToken, err := s.cipher.Encrypt(accessToken)
	if err != nil {
		return GitIntegration{}, err
	}
	var gi GitIntegration
	err = s.pool.QueryRow(ctx, `
		INSERT INTO git_integrations (project_id, provider, repo_full_name, webhook_secret_encrypted, access_token_encrypted, key_version)
		VALUES ($1, $2, $3, $4, $5, 1)
		ON CONFLICT (project_id, provider, repo_full_name) DO UPDATE
		SET webhook_secret_encrypted = EXCLUDED.webhook_secret_encrypted,
		    access_token_encrypted = EXCLUDED.access_token_encrypted
		RETURNING id, project_id, provider, repo_full_name, key_version, created_at
	`, projectID, provider, repoFullName, encSecret, encToken).Scan(&gi.ID, &gi.ProjectID, &gi.Provider, &gi.RepoFullName, &gi.KeyVersion, &gi.CreatedAt)
	return gi, err
}

func (s *Service) UpsertCIIntegration(ctx context.Context, projectID, userID uuid.UUID, provider, baseURL, externalRepoID, apiToken, webhookSecret string) (CIIntegration, error) {
	if err := auth.RequireSessionOrInternal(ctx); err != nil {
		return CIIntegration{}, err
	}
	if _, _, err := s.authSvc.RequireProjectRole(ctx, projectID, userID, "admin"); err != nil {
		return CIIntegration{}, err
	}
	encToken, err := s.cipher.Encrypt(apiToken)
	if err != nil {
		return CIIntegration{}, err
	}
	encSecret, err := s.cipher.Encrypt(webhookSecret)
	if err != nil {
		return CIIntegration{}, err
	}
	var ciCfg CIIntegration
	err = s.pool.QueryRow(ctx, `
		INSERT INTO ci_integrations (project_id, provider, base_url, api_token_encrypted, webhook_secret_encrypted, key_version, external_repo_id)
		VALUES ($1, $2, $3, $4, $5, 1, $6)
		ON CONFLICT (project_id, provider, external_repo_id) DO UPDATE
		SET base_url = EXCLUDED.base_url,
		    api_token_encrypted = EXCLUDED.api_token_encrypted,
		    webhook_secret_encrypted = EXCLUDED.webhook_secret_encrypted
		RETURNING id, project_id, provider, base_url, external_repo_id, key_version, created_at
	`, projectID, provider, baseURL, encToken, encSecret, externalRepoID).Scan(&ciCfg.ID, &ciCfg.ProjectID, &ciCfg.Provider, &ciCfg.BaseURL, &ciCfg.ExternalRepoID, &ciCfg.KeyVersion, &ciCfg.CreatedAt)
	return ciCfg, err
}

func (s *Service) ListProjectIntegrations(ctx context.Context, projectID, userID uuid.UUID) ([]GitIntegration, []CIIntegration, error) {
	if err := auth.RequireAnyScope(ctx, auth.ScopeProjectsRead, auth.ScopeGitCIRead); err != nil {
		return nil, nil, err
	}
	if _, _, err := s.authSvc.RequireProjectRole(ctx, projectID, userID, "viewer"); err != nil {
		return nil, nil, err
	}
	gRows, err := s.pool.Query(ctx, `SELECT id, project_id, provider, repo_full_name, key_version, created_at FROM git_integrations WHERE project_id = $1`, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer gRows.Close()
	var gitList []GitIntegration
	for gRows.Next() {
		var gi GitIntegration
		if err := gRows.Scan(&gi.ID, &gi.ProjectID, &gi.Provider, &gi.RepoFullName, &gi.KeyVersion, &gi.CreatedAt); err != nil {
			return nil, nil, err
		}
		gitList = append(gitList, gi)
	}

	cRows, err := s.pool.Query(ctx, `SELECT id, project_id, provider, base_url, external_repo_id, key_version, created_at FROM ci_integrations WHERE project_id = $1`, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer cRows.Close()
	var ciList []CIIntegration
	for cRows.Next() {
		var ciCfg CIIntegration
		if err := cRows.Scan(&ciCfg.ID, &ciCfg.ProjectID, &ciCfg.Provider, &ciCfg.BaseURL, &ciCfg.ExternalRepoID, &ciCfg.KeyVersion, &ciCfg.CreatedAt); err != nil {
			return nil, nil, err
		}
		ciList = append(ciList, ciCfg)
	}
	return gitList, ciList, nil
}

// CheckWebhookIdempotency uses Redis SETNX with 24h TTL to prevent duplicate webhook processing.
func (s *Service) CheckWebhookIdempotency(ctx context.Context, provider, deliveryID string) (bool, error) {
	if deliveryID == "" || s.rdb == nil {
		return true, nil
	}
	key := fmt.Sprintf("webhook:idemp:%s:%s", provider, deliveryID)
	return s.rdb.SetNX(ctx, key, "1", 24*time.Hour).Result()
}

// ProcessGitWebhook verifies, deduplicates, links PRs/branches to tasks, and auto-transitions task status.
func (s *Service) ProcessGitWebhook(ctx context.Context, providerName string, req *http.Request) (int, error) {
	var p git.GitProvider
	switch providerName {
	case "github":
		p = &git.GitHubProvider{}
	case "gitlab":
		p = &git.GitLabProvider{}
	default:
		return 0, errors.New("provider git tidak didukung")
	}

	ev, err := p.ParseEvent(req)
	if err != nil {
		return 0, err
	}

	// Find integration for this repo
	var projectID, workspaceID uuid.UUID
	var encSecret string
	err = s.pool.QueryRow(ctx, `
		SELECT gi.project_id, pr.workspace_id, gi.webhook_secret_encrypted
		FROM git_integrations gi
		JOIN projects pr ON pr.id = gi.project_id
		WHERE gi.provider = $1 AND gi.repo_full_name = $2 AND pr.deleted_at IS NULL
		LIMIT 1
	`, providerName, ev.RepoFullName).Scan(&projectID, &workspaceID, &encSecret)
	if err != nil {
		return 0, auth.ErrNotFound
	}

	secret, err := s.cipher.Decrypt(encSecret)
	if err != nil {
		return 0, err
	}
	if err := p.VerifyWebhook(req, secret); err != nil {
		return 0, auth.ErrForbidden
	}

	ok, err := s.CheckWebhookIdempotency(ctx, providerName, ev.DeliveryID)
	if err == nil && !ok {
		return 0, nil // Duplicate delivery, ignore idempotently
	}

	linked := 0
	for _, code := range ev.TaskCodes {
		var taskID uuid.UUID
		err := s.pool.QueryRow(ctx, `
			SELECT id FROM tasks WHERE project_id = $1 AND UPPER(code) = UPPER($2) AND deleted_at IS NULL
		`, projectID, code).Scan(&taskID)
		if err != nil {
			continue
		}
		prState := ev.PRState
		if prState == "" {
			prState = "open"
		}
		_, err = s.pool.Exec(ctx, `
			INSERT INTO task_git_links (task_id, provider, branch_name, pr_number, pr_title, pr_url, pr_state, last_commit_sha, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (task_id, provider, branch_name, pr_number) DO UPDATE
			SET pr_title = EXCLUDED.pr_title, pr_url = EXCLUDED.pr_url, pr_state = EXCLUDED.pr_state,
			    last_commit_sha = EXCLUDED.last_commit_sha, updated_at = NOW()
		`, taskID, providerName, ev.BranchName, ev.PRNumber, ev.PRTitle, ev.PRURL, prState, ev.CommitSHA)
		if err == nil {
			linked++
			actJSON, _ := json.Marshal(map[string]any{
				"provider": providerName, "branch": ev.BranchName, "pr_number": ev.PRNumber, "pr_state": prState,
			})
			_, _ = s.pool.Exec(ctx, `INSERT INTO task_activities (task_id, action, new_value) VALUES ($1, 'pr_linked', $2)`, taskID, actJSON)

			// Auto-transition via project_statuses.category
			var targetCat string
			if ev.PRNumber > 0 && prState == "open" {
				targetCat = "in_review"
			} else if ev.PRNumber > 0 && prState == "merged" {
				targetCat = "done"
			}
			if targetCat != "" {
				var newStatusID uuid.UUID
				if err := s.pool.QueryRow(ctx, `
					SELECT id FROM project_statuses WHERE project_id = $1 AND category = $2 ORDER BY position ASC LIMIT 1
				`, projectID, targetCat).Scan(&newStatusID); err == nil {
					_, _ = s.pool.Exec(ctx, `UPDATE tasks SET status_id = $1, updated_at = NOW() WHERE id = $2`, newStatusID, taskID)
				}
			}

			if s.hub != nil {
				s.hub.Publish(ctx, realtime.Event{
					WorkspaceID: workspaceID,
					ProjectID:   projectID,
					Type:        "task.git_updated",
					Payload:     map[string]any{"task_id": taskID, "code": code, "pr_state": prState},
				})
			}
		}
	}
	return linked, nil
}

// ProcessWoodpeckerWebhook verifies, deduplicates, stores ci_pipeline_runs, and broadcasts updates.
func (s *Service) ProcessWoodpeckerWebhook(ctx context.Context, req *http.Request) error {
	wp := &ci.WoodpeckerProvider{}
	ev, err := wp.ParsePipelineEvent(req)
	if err != nil {
		return err
	}

	var ciID, projectID, workspaceID uuid.UUID
	var encSecret string
	err = s.pool.QueryRow(ctx, `
		SELECT ci.id, ci.project_id, pr.workspace_id, ci.webhook_secret_encrypted
		FROM ci_integrations ci
		JOIN projects pr ON pr.id = ci.project_id
		WHERE ci.provider = 'woodpecker' AND ci.external_repo_id = $1 AND pr.deleted_at IS NULL
		LIMIT 1
	`, ev.ExternalRepoID).Scan(&ciID, &projectID, &workspaceID, &encSecret)
	if err != nil {
		return auth.ErrNotFound
	}

	secret, err := s.cipher.Decrypt(encSecret)
	if err != nil {
		return err
	}
	if err := wp.VerifyWebhook(req, secret); err != nil {
		return auth.ErrForbidden
	}

	ok, err := s.CheckWebhookIdempotency(ctx, "woodpecker", ev.DeliveryID)
	if err == nil && !ok {
		return nil
	}

	var taskID *uuid.UUID
	var assigneeID *uuid.UUID
	codes := git.ExtractTaskCodes(ev.Branch)
	if len(codes) > 0 {
		var tid uuid.UUID
		if err := s.pool.QueryRow(ctx, `
			SELECT id, assignee_id FROM tasks WHERE project_id = $1 AND UPPER(code) = UPPER($2) AND deleted_at IS NULL
		`, projectID, codes[0]).Scan(&tid, &assigneeID); err == nil {
			taskID = &tid
		}
	}

	stepsJSON, _ := json.Marshal(ev.Steps)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO ci_pipeline_runs (ci_integration_id, task_id, external_pipeline_id, pipeline_number, branch, commit_sha, event, status, steps_json, web_url, started_at, finished_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (ci_integration_id, external_pipeline_id) DO UPDATE
		SET status = EXCLUDED.status, steps_json = EXCLUDED.steps_json, finished_at = EXCLUDED.finished_at, web_url = EXCLUDED.web_url
	`, ciID, taskID, ev.ExternalPipelineID, ev.PipelineNumber, ev.Branch, ev.CommitSHA, ev.Event, ev.Status, stepsJSON, ev.WebURL, ev.StartedAt, ev.FinishedAt)
	if err != nil {
		return err
	}

	if taskID != nil {
		actJSON, _ := json.Marshal(map[string]any{"pipeline": ev.PipelineNumber, "status": ev.Status, "web_url": ev.WebURL})
		_, _ = s.pool.Exec(ctx, `INSERT INTO task_activities (task_id, action, new_value) VALUES ($1, 'ci_status_updated', $2)`, *taskID, actJSON)

		if ev.Status == "failure" && assigneeID != nil && s.notifSvc != nil {
			_, _ = s.notifSvc.Create(ctx, workspaceID, *assigneeID, "ci_failed",
				fmt.Sprintf("Pipeline #%d gagal pada branch %s", ev.PipelineNumber, ev.Branch),
				ev.WebURL, "task", *taskID)
		}
	}

	if s.hub != nil {
		s.hub.Publish(ctx, realtime.Event{
			WorkspaceID: workspaceID,
			ProjectID:   projectID,
			Type:        "ci.pipeline_updated",
			Payload:     ev,
		})
	}
	return nil
}

func (s *Service) GetTaskGitAndCIByCode(ctx context.Context, workspaceID uuid.UUID, code string, userID uuid.UUID) (uuid.UUID, []TaskGitLink, []CIPipelineRun, error) {
	if err := auth.RequireAnyScope(ctx, auth.ScopeGitCIRead, auth.ScopeTasksRead); err != nil {
		return uuid.Nil, nil, nil, err
	}
	var taskID uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT t.id
		FROM tasks t
		JOIN projects p ON p.id = t.project_id
		WHERE p.workspace_id = $1 AND UPPER(t.code) = UPPER($2) AND t.deleted_at IS NULL AND p.deleted_at IS NULL
	`, workspaceID, code).Scan(&taskID)
	if err != nil {
		return uuid.Nil, nil, nil, auth.ErrNotFound
	}
	gitLinks, runs, err := s.GetTaskGitAndCI(ctx, taskID, userID)
	return taskID, gitLinks, runs, err
}

func (s *Service) GetTaskGitAndCI(ctx context.Context, taskID, userID uuid.UUID) ([]TaskGitLink, []CIPipelineRun, error) {
	if err := auth.RequireAnyScope(ctx, auth.ScopeGitCIRead, auth.ScopeTasksRead); err != nil {
		return nil, nil, err
	}
	var projID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT project_id FROM tasks WHERE id = $1`, taskID).Scan(&projID); err != nil {
		return nil, nil, auth.ErrNotFound
	}
	if _, _, err := s.authSvc.RequireProjectRole(ctx, projID, userID, "viewer"); err != nil {
		return nil, nil, err
	}

	gRows, err := s.pool.Query(ctx, `
		SELECT id, task_id, provider, branch_name, pr_number, pr_title, pr_url, pr_state, last_commit_sha, updated_at
		FROM task_git_links WHERE task_id = $1 ORDER BY updated_at DESC
	`, taskID)
	if err != nil {
		return nil, nil, err
	}
	defer gRows.Close()
	var gitLinks []TaskGitLink
	for gRows.Next() {
		var l TaskGitLink
		if err := gRows.Scan(&l.ID, &l.TaskID, &l.Provider, &l.BranchName, &l.PRNumber, &l.PRTitle, &l.PRURL, &l.PRState, &l.LastCommitSHA, &l.UpdatedAt); err != nil {
			return nil, nil, err
		}
		gitLinks = append(gitLinks, l)
	}

	cRows, err := s.pool.Query(ctx, `
		SELECT id, ci_integration_id, task_id, external_pipeline_id, pipeline_number, branch, commit_sha, event, status, steps_json, web_url, started_at, finished_at, created_at
		FROM ci_pipeline_runs WHERE task_id = $1 ORDER BY created_at DESC LIMIT 20
	`, taskID)
	if err != nil {
		return nil, nil, err
	}
	defer cRows.Close()
	var runs []CIPipelineRun
	for cRows.Next() {
		var r CIPipelineRun
		if err := cRows.Scan(&r.ID, &r.CIIntegrationID, &r.TaskID, &r.ExternalPipelineID, &r.PipelineNumber, &r.Branch, &r.CommitSHA, &r.Event, &r.Status, &r.StepsJSON, &r.WebURL, &r.StartedAt, &r.FinishedAt, &r.CreatedAt); err != nil {
			return nil, nil, err
		}
		runs = append(runs, r)
	}
	return gitLinks, runs, nil
}

func (s *Service) getWoodpeckerClient(ctx context.Context, runID, userID uuid.UUID, minRole string) (*ci.WoodpeckerProvider, string, string, error) {
	var projID uuid.UUID
	var baseURL, encToken, extRepoID, extPipelineID string
	err := s.pool.QueryRow(ctx, `
		SELECT ci.project_id, ci.base_url, ci.api_token_encrypted, ci.external_repo_id, r.external_pipeline_id
		FROM ci_pipeline_runs r
		JOIN ci_integrations ci ON ci.id = r.ci_integration_id
		WHERE r.id = $1
	`, runID).Scan(&projID, &baseURL, &encToken, &extRepoID, &extPipelineID)
	if err != nil {
		return nil, "", "", auth.ErrNotFound
	}
	if _, _, err := s.authSvc.RequireProjectRole(ctx, projID, userID, minRole); err != nil {
		return nil, "", "", err
	}
	token, err := s.cipher.Decrypt(encToken)
	if err != nil {
		return nil, "", "", err
	}
	return ci.NewWoodpeckerProvider(baseURL, token), extRepoID, extPipelineID, nil
}

func (s *Service) RerunPipeline(ctx context.Context, runID, userID uuid.UUID) error {
	if err := auth.RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	wp, repoID, pipeID, err := s.getWoodpeckerClient(ctx, runID, userID, "member")
	if err != nil {
		return err
	}
	return wp.RerunPipeline(ctx, repoID, pipeID)
}

func (s *Service) GetPipelineLogs(ctx context.Context, runID, userID uuid.UUID, stepID string) (io.ReadCloser, error) {
	if err := auth.RequireAnyScope(ctx, auth.ScopeGitCIRead, auth.ScopeTasksRead); err != nil {
		return nil, err
	}
	wp, repoID, pipeID, err := s.getWoodpeckerClient(ctx, runID, userID, "viewer")
	if err != nil {
		return nil, err
	}
	return wp.GetPipelineLogs(ctx, repoID, pipeID, stepID)
}
