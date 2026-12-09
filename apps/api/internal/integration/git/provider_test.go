package git

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubWebhookVerifyAndParse(t *testing.T) {
	payload := `{
		"action": "opened",
		"repository": {"full_name": "rangka/platform"},
		"pull_request": {
			"number": 42,
			"title": "feat: implement RGK-10 and RGK-11",
			"html_url": "https://github.com/rangka/platform/pull/42",
			"state": "open",
			"merged": false,
			"head": {"ref": "feat/RGK-10-auth", "sha": "abc123"}
		}
	}`
	secret := "gh_secret"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest("POST", "/api/v1/webhooks/github", strings.NewReader(payload))
	req.Header.Set("X-GitHub-Event", "pull_request")
	req.Header.Set("X-GitHub-Delivery", "deliv-1")
	req.Header.Set("X-Hub-Signature-256", sig)

	p := &GitHubProvider{}
	if err := p.VerifyWebhook(req, secret); err != nil {
		t.Fatalf("VerifyWebhook failed: %v", err)
	}
	ev, err := p.ParseEvent(req)
	if err != nil {
		t.Fatalf("ParseEvent failed: %v", err)
	}
	if ev.PRNumber != 42 || ev.PRState != "open" || len(ev.TaskCodes) != 2 {
		t.Fatalf("unexpected parsed event: %+v", ev)
	}
}

func TestGitLabWebhookVerifyAndParse(t *testing.T) {
	payload := `{
		"object_kind": "merge_request",
		"project": {"path_with_namespace": "rangka/api"},
		"object_attributes": {
			"iid": 7,
			"title": "fix(RGK-5): handle 409 conflict",
			"url": "https://gitlab.com/rangka/api/-/merge_requests/7",
			"state": "merged",
			"source_branch": "fix/RGK-5",
			"last_commit": {"id": "deadbeef"}
		}
	}`
	req := httptest.NewRequest("POST", "/api/v1/webhooks/gitlab", strings.NewReader(payload))
	req.Header.Set("X-Gitlab-Token", "gl_secret")
	req.Header.Set("X-Gitlab-Event-UUID", "uuid-1")

	p := &GitLabProvider{}
	if err := p.VerifyWebhook(req, "gl_secret"); err != nil {
		t.Fatalf("VerifyWebhook failed: %v", err)
	}
	ev, err := p.ParseEvent(req)
	if err != nil {
		t.Fatalf("ParseEvent failed: %v", err)
	}
	if ev.PRNumber != 7 || ev.PRState != "merged" || len(ev.TaskCodes) != 1 || ev.TaskCodes[0] != "RGK-5" {
		t.Fatalf("unexpected parsed GitLab event: %+v", ev)
	}
}
