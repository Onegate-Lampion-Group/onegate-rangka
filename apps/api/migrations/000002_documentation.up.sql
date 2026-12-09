CREATE TABLE documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    project_id UUID NULL REFERENCES projects(id) ON DELETE CASCADE,
    parent_id UUID NULL REFERENCES documents(id) ON DELETE SET NULL,
    title TEXT NOT NULL,
    slug TEXT NOT NULL,
    doc_type TEXT NOT NULL DEFAULT 'general' CHECK (doc_type IN ('prd', 'code_convention', 'rfc', 'adr', 'runbook', 'general')),
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_review', 'approved', 'deprecated')),
    content_json JSONB NOT NULL DEFAULT '{"type":"doc","content":[]}'::jsonb,
    content_md TEXT NOT NULL DEFAULT '',
    search_vector TSVECTOR GENERATED ALWAYS AS (
        setweight(to_tsvector('simple', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(content_md, '')), 'B')
    ) STORED,
    current_version INT NOT NULL DEFAULT 1,
    created_by UUID NOT NULL REFERENCES users(id),
    updated_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE UNIQUE INDEX uq_documents_project_slug_active
    ON documents (workspace_id, project_id, slug) NULLS NOT DISTINCT
    WHERE deleted_at IS NULL;

CREATE INDEX idx_documents_search_vector ON documents USING GIN (search_vector);

CREATE TABLE document_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    version_number INT NOT NULL,
    version_label TEXT NOT NULL,
    content_json JSONB NOT NULL,
    content_md TEXT NOT NULL,
    change_summary TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (document_id, version_number)
);

CREATE TABLE document_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    parent_comment_id UUID NULL REFERENCES document_comments(id) ON DELETE CASCADE,
    block_id UUID NULL,
    author_id UUID NOT NULL REFERENCES users(id),
    body TEXT NOT NULL,
    mentioned_user_ids UUID[] NOT NULL DEFAULT '{}',
    resolved_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_document_comments_doc_resolved ON document_comments (document_id, resolved_at);
