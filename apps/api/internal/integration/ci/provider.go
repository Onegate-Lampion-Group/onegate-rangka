package ci

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// PipelineStep represents a step inside a CI pipeline run.
type PipelineStep struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	ExitCode int    `json:"exit_code"`
}

// NormalizedPipelineEvent is a provider-agnostic CI pipeline webhook event.
type NormalizedPipelineEvent struct {
	Provider           string
	DeliveryID         string
	ExternalRepoID     string
	ExternalPipelineID string
	PipelineNumber     int
	Branch             string
	CommitSHA          string
	Event              string // push, pull_request, tag, manual
	Status             string // pending, running, success, failure, killed
	Steps              []PipelineStep
	WebURL             string
	StartedAt          *time.Time
	FinishedAt         *time.Time
}

// CIProvider defines the adapter contract for CI systems (Woodpecker, GH Actions, GL CI).
type CIProvider interface {
	VerifyWebhook(req *http.Request, secret string) error
	ParsePipelineEvent(req *http.Request) (*NormalizedPipelineEvent, error)
	RerunPipeline(ctx context.Context, repoID string, pipelineID string) error
	TriggerPipeline(ctx context.Context, repoID string, branch string, vars map[string]string) error
	GetPipelineLogs(ctx context.Context, repoID string, pipelineID string, stepID string) (io.ReadCloser, error)
}

// WoodpeckerProvider implements CIProvider for Woodpecker CI.
type WoodpeckerProvider struct {
	BaseURL    string
	APIToken   string
	HTTPClient *http.Client
}

func NewWoodpeckerProvider(baseURL, apiToken string) *WoodpeckerProvider {
	return &WoodpeckerProvider{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIToken:   apiToken,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (w *WoodpeckerProvider) VerifyWebhook(req *http.Request, secret string) error {
	if secret == "" {
		return nil
	}
	if sig := req.Header.Get("X-Woodpecker-Signature"); sig != "" {
		body, err := readAndRestore(req)
		if err != nil {
			return err
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		expected := hex.EncodeToString(mac.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(sig, "sha256=")), []byte(expected)) == 1 {
			return nil
		}
		return errors.New("signature Woodpecker tidak valid")
	}
	if tok := req.Header.Get("Authorization"); tok != "" {
		if subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(tok, "Bearer ")), []byte(secret)) == 1 {
			return nil
		}
	}
	return errors.New("autentikasi webhook Woodpecker tidak valid")
}

func (w *WoodpeckerProvider) ParsePipelineEvent(req *http.Request) (*NormalizedPipelineEvent, error) {
	body, err := readAndRestore(req)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Event    string `json:"event"`
		Repo     struct {
			ID int64 `json:"id"`
		} `json:"repo"`
		Pipeline struct {
			ID        int64  `json:"id"`
			Number    int    `json:"number"`
			Status    string `json:"status"`
			Event     string `json:"event"`
			Branch    string `json:"branch"`
			Commit    string `json:"commit"`
			WebURL    string `json:"web_url"`
			Started   int64  `json:"started"`
			Finished  int64  `json:"finished"`
			Workflows []struct {
				Children []struct {
					ID       int64  `json:"id"`
					Name     string `json:"name"`
					State    string `json:"state"`
					ExitCode int    `json:"exit_code"`
				} `json:"children"`
			} `json:"workflows"`
		} `json:"pipeline"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	ev := &NormalizedPipelineEvent{
		Provider:           "woodpecker",
		DeliveryID:         fmt.Sprintf("wp-%d-%d-%s", raw.Repo.ID, raw.Pipeline.ID, raw.Pipeline.Status),
		ExternalRepoID:     strconv.FormatInt(raw.Repo.ID, 10),
		ExternalPipelineID: strconv.FormatInt(raw.Pipeline.ID, 10),
		PipelineNumber:     raw.Pipeline.Number,
		Branch:             raw.Pipeline.Branch,
		CommitSHA:          raw.Pipeline.Commit,
		Event:              normalizeEvent(raw.Pipeline.Event),
		Status:             normalizeStatus(raw.Pipeline.Status),
		WebURL:             raw.Pipeline.WebURL,
	}
	if raw.Pipeline.Started > 0 {
		t := time.Unix(raw.Pipeline.Started, 0).UTC()
		ev.StartedAt = &t
	}
	if raw.Pipeline.Finished > 0 {
		t := time.Unix(raw.Pipeline.Finished, 0).UTC()
		ev.FinishedAt = &t
	}
	for _, wf := range raw.Pipeline.Workflows {
		for _, ch := range wf.Children {
			ev.Steps = append(ev.Steps, PipelineStep{
				ID:       strconv.FormatInt(ch.ID, 10),
				Name:     ch.Name,
				State:    ch.State,
				ExitCode: ch.ExitCode,
			})
		}
	}
	return ev, nil
}

func (w *WoodpeckerProvider) RerunPipeline(ctx context.Context, repoID, pipelineID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/api/repos/%s/pipelines/%s", w.BaseURL, repoID, pipelineID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+w.APIToken)
	resp, err := w.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("woodpecker rerun gagal: status %d", resp.StatusCode)
	}
	return nil
}

func (w *WoodpeckerProvider) TriggerPipeline(ctx context.Context, repoID, branch string, vars map[string]string) error {
	payload, _ := json.Marshal(map[string]any{
		"branch":    branch,
		"variables": vars,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/api/repos/%s/pipelines", w.BaseURL, repoID), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+w.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("woodpecker trigger gagal: status %d", resp.StatusCode)
	}
	return nil
}

func (w *WoodpeckerProvider) GetPipelineLogs(ctx context.Context, repoID, pipelineID, stepID string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/api/repos/%s/logs/%s/%s", w.BaseURL, repoID, pipelineID, stepID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+w.APIToken)
	resp, err := w.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("woodpecker logs gagal: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func normalizeEvent(ev string) string {
	switch ev {
	case "pull_request", "tag", "manual":
		return ev
	default:
		return "push"
	}
}

func normalizeStatus(st string) string {
	switch st {
	case "pending", "running", "success", "failure", "killed":
		return st
	case "error":
		return "failure"
	default:
		return "pending"
	}
}

func readAndRestore(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		return nil, nil
	}
	b, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(b))
	return b, nil
}
