package ci

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWoodpeckerParsePipelineEvent(t *testing.T) {
	payload := `{
		"event": "pipeline",
		"repo": {"id": 99},
		"pipeline": {
			"id": 501,
			"number": 12,
			"status": "success",
			"event": "push",
			"branch": "feat/RGK-3-kanban",
			"commit": "cafebabe",
			"web_url": "https://ci.rangka.dev/repos/99/pipeline/12",
			"workflows": [
				{"children": [{"id": 1, "name": "test", "state": "success", "exit_code": 0}]}
			]
		}
	}`
	req := httptest.NewRequest("POST", "/api/v1/webhooks/woodpecker", strings.NewReader(payload))
	req.Header.Set("Authorization", "Bearer wp_secret")

	wp := &WoodpeckerProvider{}
	if err := wp.VerifyWebhook(req, "wp_secret"); err != nil {
		t.Fatalf("VerifyWebhook failed: %v", err)
	}
	ev, err := wp.ParsePipelineEvent(req)
	if err != nil {
		t.Fatalf("ParsePipelineEvent failed: %v", err)
	}
	if ev.ExternalRepoID != "99" || ev.PipelineNumber != 12 || ev.Status != "success" || len(ev.Steps) != 1 {
		t.Fatalf("unexpected Woodpecker event: %+v", ev)
	}
}
