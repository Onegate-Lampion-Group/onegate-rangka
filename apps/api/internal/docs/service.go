package docs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rangka/api/internal/auth"
)

var (
	ErrVersionConflict = errors.New("konflik versi dokumen")
	ErrNotFound        = errors.New("dokumen tidak ditemukan")
)

type Document struct {
	ID             uuid.UUID       `json:"id"`
	WorkspaceID    uuid.UUID       `json:"workspace_id"`
	ProjectID      *uuid.UUID      `json:"project_id"`
	ParentID       *uuid.UUID      `json:"parent_id"`
	Title          string          `json:"title"`
	Slug           string          `json:"slug"`
	DocType        string          `json:"doc_type"`
	Status         string          `json:"status"`
	ContentJSON    json.RawMessage `json:"content_json"`
	ContentMD      string          `json:"content_md"`
	CurrentVersion int             `json:"current_version"`
	CreatedBy      uuid.UUID       `json:"created_by"`
	UpdatedBy      uuid.UUID       `json:"updated_by"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type DocumentVersion struct {
	ID            uuid.UUID       `json:"id"`
	DocumentID    uuid.UUID       `json:"document_id"`
	VersionNumber int             `json:"version_number"`
	VersionLabel  string          `json:"version_label"`
	ContentJSON   json.RawMessage `json:"content_json"`
	ContentMD     string          `json:"content_md"`
	ChangeSummary string          `json:"change_summary"`
	CreatedBy     uuid.UUID       `json:"created_by"`
	CreatedAt     time.Time       `json:"created_at"`
}

type DocumentComment struct {
	ID               uuid.UUID   `json:"id"`
	DocumentID       uuid.UUID   `json:"document_id"`
	ParentCommentID  *uuid.UUID  `json:"parent_comment_id"`
	BlockID          *uuid.UUID  `json:"block_id"`
	AuthorID         uuid.UUID   `json:"author_id"`
	AuthorName       string      `json:"author_name,omitempty"`
	Body             string      `json:"body"`
	MentionedUserIDs []uuid.UUID `json:"mentioned_user_ids"`
	ResolvedAt       *time.Time  `json:"resolved_at"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

type Service struct {
	pool    *pgxpool.Pool
	authSvc *auth.Service
}

func NewService(pool *pgxpool.Pool, authSvc *auth.Service) *Service {
	return &Service{pool: pool, authSvc: authSvc}
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID, projectID *uuid.UUID, userID uuid.UUID) ([]Document, error) {
	return s.ListFiltered(ctx, workspaceID, projectID, "", "", userID)
}

func (s *Service) ListFiltered(ctx context.Context, workspaceID uuid.UUID, projectID *uuid.UUID, docType, status string, userID uuid.UUID) ([]Document, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsRead); err != nil {
		return nil, err
	}
	if _, err := s.authSvc.RequireRole(ctx, workspaceID, userID, "viewer"); err != nil {
		return nil, err
	}

	var args []any
	args = append(args, workspaceID)
	var conds []string
	conds = append(conds, "workspace_id = $1", "deleted_at IS NULL")

	if projectID != nil {
		args = append(args, *projectID)
		conds = append(conds, fmt.Sprintf("(project_id = $%d OR project_id IS NULL)", len(args)))
	}
	if dt := strings.TrimSpace(docType); dt != "" {
		args = append(args, dt)
		conds = append(conds, fmt.Sprintf("doc_type = $%d", len(args)))
	}
	if st := strings.TrimSpace(status); st != "" {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}

	query := fmt.Sprintf(`
		SELECT id, workspace_id, project_id, parent_id, title, slug, doc_type, status,
		       content_json, content_md, current_version, created_by, updated_by, created_at, updated_at
		FROM documents
		WHERE %s
		ORDER BY updated_at DESC
	`, strings.Join(conds, " AND "))

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Document
	for rows.Next() {
		var d Document
		if err := rows.Scan(
			&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ParentID, &d.Title, &d.Slug, &d.DocType, &d.Status,
			&d.ContentJSON, &d.ContentMD, &d.CurrentVersion, &d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) GetBySlug(ctx context.Context, workspaceID uuid.UUID, slug string, userID uuid.UUID) (Document, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsRead); err != nil {
		return Document{}, err
	}
	if _, err := s.authSvc.RequireRole(ctx, workspaceID, userID, "viewer"); err != nil {
		return Document{}, err
	}
	var d Document
	err := s.pool.QueryRow(ctx, `
		SELECT id, workspace_id, project_id, parent_id, title, slug, doc_type, status,
		       content_json, content_md, current_version, created_by, updated_by, created_at, updated_at
		FROM documents
		WHERE workspace_id = $1 AND slug = $2 AND deleted_at IS NULL
		ORDER BY updated_at DESC
		LIMIT 1
	`, workspaceID, strings.TrimSpace(slug)).Scan(
		&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ParentID, &d.Title, &d.Slug, &d.DocType, &d.Status,
		&d.ContentJSON, &d.ContentMD, &d.CurrentVersion, &d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Document{}, ErrNotFound
		}
		return Document{}, err
	}
	return d, nil
}

func (s *Service) getByIDInternal(ctx context.Context, docID uuid.UUID) (Document, error) {
	var d Document
	err := s.pool.QueryRow(ctx, `
		SELECT id, workspace_id, project_id, parent_id, title, slug, doc_type, status,
		       content_json, content_md, current_version, created_by, updated_by, created_at, updated_at
		FROM documents
		WHERE id = $1 AND deleted_at IS NULL
	`, docID).Scan(
		&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ParentID, &d.Title, &d.Slug, &d.DocType, &d.Status,
		&d.ContentJSON, &d.ContentMD, &d.CurrentVersion, &d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Document{}, ErrNotFound
		}
		return Document{}, err
	}
	return d, nil
}

func (s *Service) GetByID(ctx context.Context, docID, userID uuid.UUID) (Document, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsRead); err != nil {
		return Document{}, err
	}
	d, err := s.getByIDInternal(ctx, docID)
	if err != nil {
		return Document{}, err
	}
	if _, err := s.authSvc.RequireRole(ctx, d.WorkspaceID, userID, "viewer"); err != nil {
		return Document{}, err
	}
	return d, nil
}

type CreateDocInput struct {
	WorkspaceID uuid.UUID
	ProjectID   *uuid.UUID
	ParentID    *uuid.UUID
	Title       string
	Slug        string
	DocType     string
	ContentJSON json.RawMessage
	ContentMD   string
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, in CreateDocInput) (Document, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsWrite); err != nil {
		return Document{}, err
	}
	if _, err := s.authSvc.RequireRole(ctx, in.WorkspaceID, userID, "member"); err != nil {
		return Document{}, err
	}
	if in.DocType == "" {
		in.DocType = "general"
	}
	if len(in.ContentJSON) == 0 {
		if strings.TrimSpace(in.ContentMD) != "" {
			generated, err := MarkdownToTiptap(in.ContentMD)
			if err != nil {
				return Document{}, err
			}
			in.ContentJSON = generated
		} else {
			in.ContentJSON = json.RawMessage(`{"type":"doc","content":[]}`)
		}
	}
	if in.Slug == "" {
		in.Slug = slugify(in.Title)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var d Document
	err = tx.QueryRow(ctx, `
		INSERT INTO documents (workspace_id, project_id, parent_id, title, slug, doc_type, status, content_json, content_md, current_version, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, 'draft', $7, $8, 1, $9, $9)
		RETURNING id, workspace_id, project_id, parent_id, title, slug, doc_type, status,
		          content_json, content_md, current_version, created_by, updated_by, created_at, updated_at
	`, in.WorkspaceID, in.ProjectID, in.ParentID, in.Title, in.Slug, in.DocType, in.ContentJSON, in.ContentMD, userID).Scan(
		&d.ID, &d.WorkspaceID, &d.ProjectID, &d.ParentID, &d.Title, &d.Slug, &d.DocType, &d.Status,
		&d.ContentJSON, &d.ContentMD, &d.CurrentVersion, &d.CreatedBy, &d.UpdatedBy, &d.CreatedAt, &d.UpdatedAt,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return Document{}, auth.ErrConflict
		}
		return Document{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO document_versions (document_id, version_number, version_label, content_json, content_md, change_summary, created_by)
		VALUES ($1, 1, 'Rev.0', $2, $3, 'Versi awal', $4)
	`, d.ID, d.ContentJSON, d.ContentMD, userID)
	if err != nil {
		return Document{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return d, nil
}

type UpdateDocInput struct {
	Title           *string
	DocType         *string
	Status          *string
	ContentJSON     json.RawMessage
	ContentMD       *string
	ExpectedVersion int
	ChangeSummary   string
}

func (s *Service) Update(ctx context.Context, docID, userID uuid.UUID, in UpdateDocInput) (Document, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsWrite); err != nil {
		return Document{}, err
	}
	existing, err := s.getByIDInternal(ctx, docID)
	if err != nil {
		return Document{}, err
	}
	if _, err := s.authSvc.RequireRole(ctx, existing.WorkspaceID, userID, "member"); err != nil {
		return Document{}, err
	}

	if in.ExpectedVersion > 0 && in.ExpectedVersion != existing.CurrentVersion {
		return Document{}, ErrVersionConflict
	}

	title := existing.Title
	if in.Title != nil {
		title = *in.Title
	}
	docType := existing.DocType
	if in.DocType != nil {
		docType = *in.DocType
	}
	status := existing.Status
	if in.Status != nil {
		status = *in.Status
	}
	contentJSON := existing.ContentJSON
	contentMD := existing.ContentMD
	if len(in.ContentJSON) > 0 {
		contentJSON = in.ContentJSON
		if in.ContentMD != nil {
			contentMD = *in.ContentMD
		}
	} else if in.ContentMD != nil {
		contentMD = *in.ContentMD
		newAST, err := MarkdownToTiptap(contentMD)
		if err != nil {
			return Document{}, err
		}
		matched, err := MatchBlocksTwoPass(existing.ContentJSON, newAST)
		if err != nil {
			return Document{}, err
		}
		contentJSON = matched
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var updated Document
	err = tx.QueryRow(ctx, `
		UPDATE documents
		SET title = $1, doc_type = $2, status = $3, content_json = $4, content_md = $5,
		    current_version = current_version + 1, updated_by = $6, updated_at = NOW()
		WHERE id = $7 AND current_version = $8 AND deleted_at IS NULL
		RETURNING id, workspace_id, project_id, parent_id, title, slug, doc_type, status,
		          content_json, content_md, current_version, created_by, updated_by, created_at, updated_at
	`, title, docType, status, contentJSON, contentMD, userID, docID, existing.CurrentVersion).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.ProjectID, &updated.ParentID, &updated.Title, &updated.Slug, &updated.DocType, &updated.Status,
		&updated.ContentJSON, &updated.ContentMD, &updated.CurrentVersion, &updated.CreatedBy, &updated.UpdatedBy, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Document{}, ErrVersionConflict
		}
		return Document{}, err
	}

	revLabel := fmt.Sprintf("Rev.%d", updated.CurrentVersion-1)
	summary := in.ChangeSummary
	if summary == "" {
		summary = "Pembaruan dokumen"
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO document_versions (document_id, version_number, version_label, content_json, content_md, change_summary, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, updated.ID, updated.CurrentVersion, revLabel, updated.ContentJSON, updated.ContentMD, summary, userID)
	if err != nil {
		return Document{}, err
	}

	// Sync task_doc_links block hashes and orphan status.
	if err := syncTaskDocLinks(ctx, tx, updated.ID, updated.ContentJSON); err != nil {
		return Document{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return updated, nil
}

func (s *Service) SoftDelete(ctx context.Context, docID, userID uuid.UUID) error {
	if err := auth.RequireScope(ctx, auth.ScopeDocsWrite); err != nil {
		return err
	}
	existing, err := s.getByIDInternal(ctx, docID)
	if err != nil {
		return err
	}
	if _, err := s.authSvc.RequireRole(ctx, existing.WorkspaceID, userID, "admin"); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE documents SET deleted_at = NOW() WHERE id = $1`, docID)
	return err
}

func (s *Service) ListVersions(ctx context.Context, docID, userID uuid.UUID) ([]DocumentVersion, error) {
	if _, err := s.GetByID(ctx, docID, userID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, document_id, version_number, version_label, content_json, content_md, change_summary, created_by, created_at
		FROM document_versions
		WHERE document_id = $1
		ORDER BY version_number DESC
	`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DocumentVersion
	for rows.Next() {
		var v DocumentVersion
		if err := rows.Scan(&v.ID, &v.DocumentID, &v.VersionNumber, &v.VersionLabel, &v.ContentJSON, &v.ContentMD, &v.ChangeSummary, &v.CreatedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) ListComments(ctx context.Context, docID, userID uuid.UUID) ([]DocumentComment, error) {
	if _, err := s.GetByID(ctx, docID, userID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT dc.id, dc.document_id, dc.parent_comment_id, dc.block_id, dc.author_id, u.name,
		       dc.body, dc.mentioned_user_ids, dc.resolved_at, dc.created_at, dc.updated_at
		FROM document_comments dc
		JOIN users u ON u.id = dc.author_id
		WHERE dc.document_id = $1 AND dc.deleted_at IS NULL
		ORDER BY dc.created_at ASC
	`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DocumentComment
	for rows.Next() {
		var c DocumentComment
		if err := rows.Scan(&c.ID, &c.DocumentID, &c.ParentCommentID, &c.BlockID, &c.AuthorID, &c.AuthorName, &c.Body, &c.MentionedUserIDs, &c.ResolvedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) AddComment(ctx context.Context, docID, userID uuid.UUID, blockID, parentID *uuid.UUID, body string, mentions []uuid.UUID) (DocumentComment, error) {
	if err := auth.RequireScope(ctx, auth.ScopeDocsWrite); err != nil {
		return DocumentComment{}, err
	}
	doc, err := s.getByIDInternal(ctx, docID)
	if err != nil {
		return DocumentComment{}, err
	}
	if _, err := s.authSvc.RequireRole(ctx, doc.WorkspaceID, userID, "member"); err != nil {
		return DocumentComment{}, err
	}
	if mentions == nil {
		mentions = []uuid.UUID{}
	}
	var c DocumentComment
	err = s.pool.QueryRow(ctx, `
		INSERT INTO document_comments (document_id, parent_comment_id, block_id, author_id, body, mentioned_user_ids)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, document_id, parent_comment_id, block_id, author_id, body, mentioned_user_ids, resolved_at, created_at, updated_at
	`, docID, parentID, blockID, userID, body, mentions).Scan(
		&c.ID, &c.DocumentID, &c.ParentCommentID, &c.BlockID, &c.AuthorID, &c.Body, &c.MentionedUserIDs, &c.ResolvedAt, &c.CreatedAt, &c.UpdatedAt,
	)
	return c, err
}

func (s *Service) ResolveComment(ctx context.Context, docID, commentID, userID uuid.UUID, resolved bool) error {
	if err := auth.RequireScope(ctx, auth.ScopeDocsWrite); err != nil {
		return err
	}
	doc, err := s.getByIDInternal(ctx, docID)
	if err != nil {
		return err
	}
	if _, err := s.authSvc.RequireRole(ctx, doc.WorkspaceID, userID, "member"); err != nil {
		return err
	}
	if resolved {
		_, err = s.pool.Exec(ctx, `UPDATE document_comments SET resolved_at = NOW(), updated_at = NOW() WHERE id = $1 AND document_id = $2`, commentID, docID)
	} else {
		_, err = s.pool.Exec(ctx, `UPDATE document_comments SET resolved_at = NULL, updated_at = NOW() WHERE id = $1 AND document_id = $2`, commentID, docID)
	}
	return err
}

// ExtractBlockHashes extracts block_id -> sha256(block text) from Tiptap JSON.
func ExtractBlockHashes(contentJSON json.RawMessage) map[string]string {
	hashes := make(map[string]string)
	var root map[string]any
	if err := json.Unmarshal(contentJSON, &root); err != nil {
		return hashes
	}
	walkBlocks(root, hashes)
	return hashes
}

func walkBlocks(node map[string]any, hashes map[string]string) {
	if attrs, ok := node["attrs"].(map[string]any); ok {
		if idStr, ok := attrs["id"].(string); ok && idStr != "" {
			text := extractNodeText(node)
			nodeType, _ := node["type"].(string)
			sum := sha256.Sum256([]byte(nodeType + ":" + strings.TrimSpace(text)))
			hashes[idStr] = hex.EncodeToString(sum[:])
		}
	}
	if children, ok := node["content"].([]any); ok {
		for _, ch := range children {
			if m, ok := ch.(map[string]any); ok {
				walkBlocks(m, hashes)
			}
		}
	}
}

func extractNodeText(node map[string]any) string {
	if txt, ok := node["text"].(string); ok {
		return txt
	}
	var sb strings.Builder
	if children, ok := node["content"].([]any); ok {
		for _, ch := range children {
			if m, ok := ch.(map[string]any); ok {
				sb.WriteString(extractNodeText(m))
			}
		}
	}
	return sb.String()
}

func syncTaskDocLinks(ctx context.Context, tx pgx.Tx, docID uuid.UUID, contentJSON json.RawMessage) error {
	hashes := ExtractBlockHashes(contentJSON)
	rows, err := tx.Query(ctx, `
		SELECT id, block_id, block_content_hash FROM task_doc_links
		WHERE document_id = $1 AND block_id IS NOT NULL
	`, docID)
	if err != nil {
		return err
	}
	type linkRow struct {
		id      uuid.UUID
		blockID uuid.UUID
		hash    *string
	}
	var links []linkRow
	for rows.Next() {
		var l linkRow
		if err := rows.Scan(&l.id, &l.blockID, &l.hash); err != nil {
			rows.Close()
			return err
		}
		links = append(links, l)
	}
	rows.Close()

	for _, l := range links {
		newHash, exists := hashes[l.blockID.String()]
		if !exists {
			if _, err := tx.Exec(ctx, `UPDATE task_doc_links SET is_orphaned = TRUE WHERE id = $1`, l.id); err != nil {
				return err
			}
			continue
		}
		outOfSync := l.hash != nil && *l.hash != newHash
		if _, err := tx.Exec(ctx, `UPDATE task_doc_links SET is_orphaned = FALSE, is_out_of_sync = $1 WHERE id = $2`, outOfSync, l.id); err != nil {
			return err
		}
	}
	return nil
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "dokumen"
	}
	return res
}
