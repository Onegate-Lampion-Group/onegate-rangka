CREATE TABLE git_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('github', 'gitlab', 'gitea')),
    repo_full_name TEXT NOT NULL,
    webhook_secret_encrypted TEXT NOT NULL,
    access_token_encrypted TEXT NOT NULL DEFAULT '',
    key_version INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, provider, repo_full_name)
);

CREATE TABLE ci_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('woodpecker', 'github_actions', 'gitlab_ci')),
    base_url TEXT NOT NULL,
    api_token_encrypted TEXT NOT NULL DEFAULT '',
    webhook_secret_encrypted TEXT NOT NULL DEFAULT '',
    key_version INT NOT NULL DEFAULT 1,
    external_repo_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, provider, external_repo_id)
);

CREATE TABLE task_git_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    branch_name TEXT NOT NULL DEFAULT '',
    pr_number INT NOT NULL DEFAULT 0,
    pr_title TEXT NOT NULL DEFAULT '',
    pr_url TEXT NOT NULL DEFAULT '',
    pr_state TEXT NOT NULL DEFAULT 'open' CHECK (pr_state IN ('open', 'merged', 'closed')),
    last_commit_sha TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, provider, branch_name, pr_number)
);

CREATE TABLE ci_pipeline_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ci_integration_id UUID NOT NULL REFERENCES ci_integrations(id) ON DELETE CASCADE,
    task_id UUID NULL REFERENCES tasks(id) ON DELETE SET NULL,
    external_pipeline_id TEXT NOT NULL,
    pipeline_number INT NOT NULL DEFAULT 0,
    branch TEXT NOT NULL DEFAULT '',
    commit_sha TEXT NOT NULL DEFAULT '',
    event TEXT NOT NULL DEFAULT 'push' CHECK (event IN ('push', 'pull_request', 'tag', 'manual')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'success', 'failure', 'killed')),
    steps_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    web_url TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NULL,
    finished_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ci_integration_id, external_pipeline_id)
);

CREATE INDEX idx_ci_pipeline_runs_task ON ci_pipeline_runs (task_id, created_at DESC);
