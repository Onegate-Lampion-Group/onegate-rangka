package git

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var taskCodeRegex = regexp.MustCompile(`\b([A-Z][A-Z0-9]+-\d+)\b`)

// NormalizedGitEvent is a provider-agnostic representation of a Git webhook event.
type NormalizedGitEvent struct {
	Provider     string
	DeliveryID   string
	RepoFullName string
	BranchName   string
	PRNumber     int
	PRTitle      string
	PRURL        string
	PRState      string // open, merged, closed
	CommitSHA    string
	TaskCodes    []string
}

// GitProvider defines the adapter contract for GitHub, GitLab, and Gitea.
type GitProvider interface {
	VerifyWebhook(req *http.Request, secret string) error
	ParseEvent(req *http.Request) (*NormalizedGitEvent, error)
}

// ExtractTaskCodes finds all unique task codes (e.g. RGK-12) across arbitrary text inputs.
func ExtractTaskCodes(texts ...string) []string {
	seen := make(map[string]bool)
	var codes []string
	for _, txt := range texts {
		matches := taskCodeRegex.FindAllStringSubmatch(txt, -1)
		for _, m := range matches {
			if len(m) > 1 && !seen[m[1]] {
				seen[m[1]] = true
				codes = append(codes, m[1])
			}
		}
	}
	return codes
}

// GitHubProvider implements GitProvider for GitHub webhooks.
type GitHubProvider struct{}

func (g *GitHubProvider) VerifyWebhook(req *http.Request, secret string) error {
	sig := req.Header.Get("X-Hub-Signature-256")
	if !strings.HasPrefix(sig, "sha256=") {
		return errors.New("signature X-Hub-Signature-256 tidak ditemukan")
	}
	body, err := readAndRestoreBody(req)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return errors.New("signature webhook GitHub tidak valid")
	}
	return nil
}

func (g *GitHubProvider) ParseEvent(req *http.Request) (*NormalizedGitEvent, error) {
	body, err := readAndRestoreBody(req)
	if err != nil {
		return nil, err
	}
	eventType := req.Header.Get("X-GitHub-Event")
	deliveryID := req.Header.Get("X-GitHub-Delivery")

	var raw struct {
		Action     string `json:"action"`
		Ref        string `json:"ref"`
		After      string `json:"after"`
		Repository struct {
			FullName string `json:"full_name"`
		} `json:"repository"`
		PullRequest *struct {
			Number  int    `json:"number"`
			Title   string `json:"title"`
			HTMLURL string `json:"html_url"`
			State   string `json:"state"`
			Merged  bool   `json:"merged"`
			Head    struct {
				Ref string `json:"ref"`
				SHA string `json:"sha"`
			} `json:"head"`
		} `json:"pull_request"`
		Commits []struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"commits"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	ev := &NormalizedGitEvent{
		Provider:     "github",
		DeliveryID:   deliveryID,
		RepoFullName: raw.Repository.FullName,
	}

	if eventType == "pull_request" && raw.PullRequest != nil {
		pr := raw.PullRequest
		ev.BranchName = pr.Head.Ref
		ev.PRNumber = pr.Number
		ev.PRTitle = pr.Title
		ev.PRURL = pr.HTMLURL
		ev.CommitSHA = pr.Head.SHA
		if pr.Merged {
			ev.PRState = "merged"
		} else if pr.State == "closed" {
			ev.PRState = "closed"
		} else {
			ev.PRState = "open"
		}
		ev.TaskCodes = ExtractTaskCodes(ev.BranchName, ev.PRTitle)
		return ev, nil
	}

	ev.BranchName = strings.TrimPrefix(raw.Ref, "refs/heads/")
	ev.CommitSHA = raw.After
	var msgs []string
	msgs = append(msgs, ev.BranchName)
	for _, c := range raw.Commits {
		msgs = append(msgs, c.Message)
	}
	ev.TaskCodes = ExtractTaskCodes(msgs...)
	return ev, nil
}

// GitLabProvider implements GitProvider for GitLab webhooks.
type GitLabProvider struct{}

func (g *GitLabProvider) VerifyWebhook(req *http.Request, secret string) error {
	tok := req.Header.Get("X-Gitlab-Token")
	if tok == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(secret)) != 1 {
		return errors.New("token webhook GitLab tidak valid")
	}
	return nil
}

func (g *GitLabProvider) ParseEvent(req *http.Request) (*NormalizedGitEvent, error) {
	body, err := readAndRestoreBody(req)
	if err != nil {
		return nil, err
	}
	deliveryID := req.Header.Get("X-Gitlab-Event-UUID")

	var raw struct {
		ObjectKind string `json:"object_kind"`
		Ref        string `json:"ref"`
		After      string `json:"after"`
		Project    struct {
			PathWithNamespace string `json:"path_with_namespace"`
		} `json:"project"`
		ObjectAttributes *struct {
			IID          int    `json:"iid"`
			Title        string `json:"title"`
			URL          string `json:"url"`
			State        string `json:"state"`
			SourceBranch string `json:"source_branch"`
			LastCommit   struct {
				ID string `json:"id"`
			} `json:"last_commit"`
		} `json:"object_attributes"`
		Commits []struct {
			ID      string `json:"id"`
			Message string `json:"message"`
		} `json:"commits"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}

	ev := &NormalizedGitEvent{
		Provider:     "gitlab",
		DeliveryID:   deliveryID,
		RepoFullName: raw.Project.PathWithNamespace,
	}

	if raw.ObjectKind == "merge_request" && raw.ObjectAttributes != nil {
		mr := raw.ObjectAttributes
		ev.BranchName = mr.SourceBranch
		ev.PRNumber = mr.IID
		ev.PRTitle = mr.Title
		ev.PRURL = mr.URL
		ev.CommitSHA = mr.LastCommit.ID
		switch mr.State {
		case "merged":
			ev.PRState = "merged"
		case "closed":
			ev.PRState = "closed"
		default:
			ev.PRState = "open"
		}
		ev.TaskCodes = ExtractTaskCodes(ev.BranchName, ev.PRTitle)
		return ev, nil
	}

	ev.BranchName = strings.TrimPrefix(raw.Ref, "refs/heads/")
	ev.CommitSHA = raw.After
	msgs := []string{ev.BranchName}
	for _, c := range raw.Commits {
		msgs = append(msgs, c.Message)
	}
	ev.TaskCodes = ExtractTaskCodes(msgs...)
	return ev, nil
}

func readAndRestoreBody(req *http.Request) ([]byte, error) {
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
