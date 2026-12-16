package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrForbidden       = errors.New("akses ditolak")
	ErrNotFound        = errors.New("data tidak ditemukan")
	ErrConflict        = errors.New("data sudah ada")
	ErrInvalidInput    = errors.New("input tidak valid")
	ErrStatusHasTask   = errors.New("status masih memiliki task aktif")
	ErrLastOwner       = errors.New("tidak dapat mengubah atau menghapus owner terakhir")
	ErrConfirmMismatch = errors.New("konfirmasi slug tidak sesuai")
)

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type User struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	AvatarURL *string   `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

type Workspace struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Slug       string    `json:"slug"`
	Role       string    `json:"role,omitempty"`
	MCPEnabled bool      `json:"mcp_enabled"`
	CreatedAt  time.Time `json:"created_at"`
}

type Project struct {
	ID              uuid.UUID `json:"id"`
	WorkspaceID     uuid.UUID `json:"workspace_id"`
	Key             string    `json:"key"`
	Name            string    `json:"name"`
	StoryPointScale string    `json:"story_point_scale"`
	TaskSeq         int       `json:"task_seq"`
	CreatedAt       time.Time `json:"created_at"`
}

type ProjectStatus struct {
	ID        uuid.UUID `json:"id"`
	ProjectID uuid.UUID `json:"project_id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Category  string    `json:"category"`
	Position  int       `json:"position"`
	Color     string    `json:"color"`
}

type PAT struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	Scopes      []string   `json:"scopes"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at"`
	PlainToken  string     `json:"token,omitempty"`
}

func (s *Service) Register(ctx context.Context, email, name, password string) (User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	name = strings.TrimSpace(name)
	if email == "" || name == "" || len(password) < 8 {
		return User{}, "", ErrInvalidInput
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, "", err
	}

	var u User
	err = s.pool.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, email, name, avatar_url, created_at
	`, email, name, string(hash)).Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return User{}, "", ErrConflict
		}
		return User{}, "", err
	}

	sessionID, err := s.CreateSession(ctx, u.ID)
	return u, sessionID, err
}

func (s *Service) Login(ctx context.Context, email, password string) (User, string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	var u User
	var passHash string
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, password_hash, created_at
		FROM users WHERE email = $1
	`, email).Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &passHash, &u.CreatedAt)
	if err != nil {
		return User{}, "", errors.New("email atau kata sandi salah")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passHash), []byte(password)); err != nil {
		return User{}, "", errors.New("email atau kata sandi salah")
	}

	sessionID, err := s.CreateSession(ctx, u.ID)
	return u, sessionID, err
}

func (s *Service) CreateSession(ctx context.Context, userID uuid.UUID) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	sessionID := hex.EncodeToString(b)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, expires_at)
		VALUES ($1, $2, NOW() + INTERVAL '7 days')
	`, sessionID, userID)
	return sessionID, err
}

func (s *Service) DeleteSession(ctx context.Context, sessionID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sessionID)
	return err
}

func (s *Service) GetUserByID(ctx context.Context, userID uuid.UUID) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, created_at FROM users WHERE id = $1
	`, userID).Scan(&u.ID, &u.Email, &u.Name, &u.AvatarURL, &u.CreatedAt)
	return u, err
}

func (s *Service) CreatePAT(ctx context.Context, userID, workspaceID uuid.UUID, name string, scopes []string, expiresAt *time.Time) (PAT, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return PAT{}, err
	}
	if _, err := s.RequireRole(ctx, workspaceID, userID, "viewer"); err != nil {
		return PAT{}, err
	}
	normalizedScopes, err := ValidateAndNormalizeScopes(scopes)
	if err != nil {
		return PAT{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return PAT{}, ErrInvalidInput
	}
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return PAT{}, err
	}
	plainToken := "rgk_live_" + hex.EncodeToString(rawBytes)
	prefix := plainToken[:12]
	sum := sha256.Sum256([]byte(plainToken))
	hashHex := hex.EncodeToString(sum[:])

	var p PAT
	err = s.pool.QueryRow(ctx, `
		INSERT INTO personal_access_tokens (user_id, workspace_id, name, token_prefix, token_hash, scopes, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, workspace_id, name, token_prefix, scopes, expires_at, last_used_at, created_at
	`, userID, workspaceID, name, prefix, hashHex, normalizedScopes, expiresAt).Scan(
		&p.ID, &p.WorkspaceID, &p.Name, &p.TokenPrefix, &p.Scopes, &p.ExpiresAt, &p.LastUsedAt, &p.CreatedAt,
	)
	if err != nil {
		return PAT{}, err
	}
	p.PlainToken = plainToken
	return p, nil
}

func (s *Service) ListPATs(ctx context.Context, userID uuid.UUID) ([]PAT, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, name, token_prefix, scopes, expires_at, last_used_at, created_at
		FROM personal_access_tokens
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PAT
	for rows.Next() {
		var p PAT
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.TokenPrefix, &p.Scopes, &p.ExpiresAt, &p.LastUsedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) DeletePAT(ctx context.Context, userID, patID uuid.UUID) error {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	ct, err := s.pool.Exec(ctx, `DELETE FROM personal_access_tokens WHERE id = $1 AND user_id = $2`, patID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RoleRank returns numeric rank for RBAC comparisons.
func RoleRank(role string) int {
	switch role {
	case "owner":
		return 4
	case "admin":
		return 3
	case "member":
		return 2
	case "viewer":
		return 1
	default:
		return 0
	}
}

func (s *Service) RequireRole(ctx context.Context, workspaceID, userID uuid.UUID, minRole string) (string, error) {
	if pat, ok := PATFromContext(ctx); ok && pat.WorkspaceID != workspaceID {
		return "", ErrForbidden
	}
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, userID).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrForbidden
		}
		return "", err
	}
	if RoleRank(role) < RoleRank(minRole) {
		return "", ErrForbidden
	}
	return role, nil
}

func (s *Service) RequireProjectRole(ctx context.Context, projectID, userID uuid.UUID, minRole string) (uuid.UUID, string, error) {
	var wsID uuid.UUID
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT p.workspace_id, wm.role
		FROM projects p
		JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
		WHERE p.id = $1 AND p.deleted_at IS NULL AND wm.user_id = $2
	`, projectID, userID).Scan(&wsID, &role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, "", ErrForbidden
		}
		return uuid.Nil, "", err
	}
	if pat, ok := PATFromContext(ctx); ok && pat.WorkspaceID != wsID {
		return uuid.Nil, "", ErrForbidden
	}
	if RoleRank(role) < RoleRank(minRole) {
		return uuid.Nil, "", ErrForbidden
	}
	return wsID, role, nil
}

func (s *Service) ListWorkspaces(ctx context.Context, userID uuid.UUID) ([]Workspace, error) {
	pat, hasPAT := PATFromContext(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT w.id, w.name, w.slug, wm.role, w.mcp_enabled, w.created_at
		FROM workspaces w
		JOIN workspace_members wm ON wm.workspace_id = w.id
		WHERE wm.user_id = $1 AND w.deleted_at IS NULL
		ORDER BY w.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Workspace
	for rows.Next() {
		var w Workspace
		if err := rows.Scan(&w.ID, &w.Name, &w.Slug, &w.Role, &w.MCPEnabled, &w.CreatedAt); err != nil {
			return nil, err
		}
		if hasPAT && w.ID != pat.WorkspaceID {
			continue
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Service) CreateWorkspace(ctx context.Context, userID uuid.UUID, name, slug string) (Workspace, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return Workspace{}, err
	}
	name = strings.TrimSpace(name)
	slug = strings.TrimSpace(strings.ToLower(slug))
	if name == "" || slug == "" {
		return Workspace{}, ErrInvalidInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Workspace{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var w Workspace
	err = tx.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug)
		VALUES ($1, $2)
		RETURNING id, name, slug, mcp_enabled, created_at
	`, name, slug).Scan(&w.ID, &w.Name, &w.Slug, &w.MCPEnabled, &w.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return Workspace{}, ErrConflict
		}
		return Workspace{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, w.ID, userID)
	if err != nil {
		return Workspace{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Workspace{}, err
	}
	w.Role = "owner"
	return w, nil
}

type WorkspaceMember struct {
	UserID    uuid.UUID `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type WorkspaceContextProject struct {
	Project  Project         `json:"project"`
	Statuses []ProjectStatus `json:"statuses"`
}

type WorkspaceContextMember struct {
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Role   string    `json:"role"`
}

type WorkspaceContextData struct {
	Workspace Workspace                 `json:"workspace"`
	Projects  []WorkspaceContextProject `json:"projects"`
	Members   []WorkspaceContextMember  `json:"members"`
}

// GetWorkspaceContext returns workspace metadata, projects with statuses, and members for any valid workspace viewer.
func (s *Service) GetWorkspaceContext(ctx context.Context, workspaceID, userID uuid.UUID) (WorkspaceContextData, error) {
	role, err := s.RequireRole(ctx, workspaceID, userID, "viewer")
	if err != nil {
		return WorkspaceContextData{}, err
	}

	var ws Workspace
	err = s.pool.QueryRow(ctx, `
		SELECT id, name, slug, mcp_enabled, created_at FROM workspaces WHERE id = $1 AND deleted_at IS NULL
	`, workspaceID).Scan(&ws.ID, &ws.Name, &ws.Slug, &ws.MCPEnabled, &ws.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WorkspaceContextData{}, ErrNotFound
		}
		return WorkspaceContextData{}, err
	}
	ws.Role = role

	pRows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, key, name, story_point_scale, task_seq, created_at
		FROM projects
		WHERE workspace_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC
	`, workspaceID)
	if err != nil {
		return WorkspaceContextData{}, err
	}
	defer pRows.Close()

	var projects []Project
	for pRows.Next() {
		var p Project
		if err := pRows.Scan(&p.ID, &p.WorkspaceID, &p.Key, &p.Name, &p.StoryPointScale, &p.TaskSeq, &p.CreatedAt); err != nil {
			return WorkspaceContextData{}, err
		}
		projects = append(projects, p)
	}
	if err := pRows.Err(); err != nil {
		return WorkspaceContextData{}, err
	}

	ctxProjects := make([]WorkspaceContextProject, 0, len(projects))
	for _, p := range projects {
		stRows, err := s.pool.Query(ctx, `
			SELECT id, project_id, name, slug, category, position, color
			FROM project_statuses
			WHERE project_id = $1
			ORDER BY position ASC
		`, p.ID)
		if err != nil {
			return WorkspaceContextData{}, err
		}
		statuses := make([]ProjectStatus, 0)
		for stRows.Next() {
			var st ProjectStatus
			if err := stRows.Scan(&st.ID, &st.ProjectID, &st.Name, &st.Slug, &st.Category, &st.Position, &st.Color); err != nil {
				stRows.Close()
				return WorkspaceContextData{}, err
			}
			statuses = append(statuses, st)
		}
		if err := stRows.Err(); err != nil {
			stRows.Close()
			return WorkspaceContextData{}, err
		}
		stRows.Close()
		ctxProjects = append(ctxProjects, WorkspaceContextProject{
			Project:  p,
			Statuses: statuses,
		})
	}

	mRows, err := s.pool.Query(ctx, `
		SELECT u.id, u.name, wm.role
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		ORDER BY wm.created_at ASC
	`, workspaceID)
	if err != nil {
		return WorkspaceContextData{}, err
	}
	defer mRows.Close()

	members := make([]WorkspaceContextMember, 0)
	for mRows.Next() {
		var m WorkspaceContextMember
		if err := mRows.Scan(&m.UserID, &m.Name, &m.Role); err != nil {
			return WorkspaceContextData{}, err
		}
		members = append(members, m)
	}
	if err := mRows.Err(); err != nil {
		return WorkspaceContextData{}, err
	}

	return WorkspaceContextData{
		Workspace: ws,
		Projects:  ctxProjects,
		Members:   members,
	}, nil
}

func (s *Service) ListWorkspaceMembers(ctx context.Context, workspaceID, actorID uuid.UUID) ([]WorkspaceMember, error) {
	if err := RequireScope(ctx, ScopeProjectsRead); err != nil {
		return nil, err
	}
	if _, err := s.RequireRole(ctx, workspaceID, actorID, "viewer"); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.name, wm.role, wm.created_at
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1
		ORDER BY wm.created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkspaceMember
	for rows.Next() {
		var m WorkspaceMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) AddWorkspaceMember(ctx context.Context, workspaceID, actorID uuid.UUID, email, role string) (WorkspaceMember, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return WorkspaceMember{}, err
	}
	if _, err := s.RequireRole(ctx, workspaceID, actorID, "admin"); err != nil {
		return WorkspaceMember{}, err
	}
	if RoleRank(role) == 0 || role == "owner" {
		return WorkspaceMember{}, ErrInvalidInput
	}
	var target User
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, name, avatar_url, created_at FROM users WHERE email = $1
	`, strings.TrimSpace(strings.ToLower(email))).Scan(&target.ID, &target.Email, &target.Name, &target.AvatarURL, &target.CreatedAt)
	if err != nil {
		return WorkspaceMember{}, ErrNotFound
	}
	var createdAt time.Time
	err = s.pool.QueryRow(ctx, `
		INSERT INTO workspace_members (workspace_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role
		RETURNING created_at
	`, workspaceID, target.ID, role).Scan(&createdAt)
	if err != nil {
		return WorkspaceMember{}, err
	}
	return WorkspaceMember{
		UserID:    target.ID,
		Email:     target.Email,
		Name:      target.Name,
		Role:      role,
		CreatedAt: createdAt,
	}, nil
}

func (s *Service) UpdateWorkspace(ctx context.Context, workspaceID, actorID uuid.UUID, name, slug string, mcpEnabled *bool) (Workspace, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return Workspace{}, err
	}
	role, err := s.RequireRole(ctx, workspaceID, actorID, "admin")
	if err != nil {
		return Workspace{}, err
	}
	name = strings.TrimSpace(name)
	slug = strings.TrimSpace(strings.ToLower(slug))
	if name == "" && slug == "" && mcpEnabled == nil {
		return Workspace{}, ErrInvalidInput
	}

	var curName, curSlug string
	var curMCPEnabled bool
	err = s.pool.QueryRow(ctx, `
		SELECT name, slug, mcp_enabled FROM workspaces WHERE id = $1 AND deleted_at IS NULL
	`, workspaceID).Scan(&curName, &curSlug, &curMCPEnabled)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Workspace{}, ErrNotFound
		}
		return Workspace{}, err
	}

	if name == "" {
		name = curName
	}
	if slug == "" {
		slug = curSlug
	}
	nextMCPEnabled := curMCPEnabled
	if mcpEnabled != nil {
		nextMCPEnabled = *mcpEnabled
	}

	var w Workspace
	err = s.pool.QueryRow(ctx, `
		UPDATE workspaces
		SET name = $2, slug = $3, mcp_enabled = $4
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, name, slug, mcp_enabled, created_at
	`, workspaceID, name, slug, nextMCPEnabled).Scan(&w.ID, &w.Name, &w.Slug, &w.MCPEnabled, &w.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return Workspace{}, ErrConflict
		}
		return Workspace{}, err
	}
	w.Role = role
	return w, nil
}

func (s *Service) DeleteWorkspace(ctx context.Context, workspaceID, actorID uuid.UUID, confirmSlug string) error {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	if _, err := s.RequireRole(ctx, workspaceID, actorID, "owner"); err != nil {
		return err
	}
	var currentSlug string
	err := s.pool.QueryRow(ctx, `
		SELECT slug FROM workspaces WHERE id = $1 AND deleted_at IS NULL
	`, workspaceID).Scan(&currentSlug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if strings.TrimSpace(strings.ToLower(confirmSlug)) != currentSlug {
		return ErrConfirmMismatch
	}
	ct, err := s.pool.Exec(ctx, `
		UPDATE workspaces SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL
	`, workspaceID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) UpdateWorkspaceMember(ctx context.Context, workspaceID, actorID, targetUserID uuid.UUID, newRole string) (WorkspaceMember, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return WorkspaceMember{}, err
	}
	actorRole, err := s.RequireRole(ctx, workspaceID, actorID, "admin")
	if err != nil {
		return WorkspaceMember{}, err
	}
	if RoleRank(newRole) == 0 {
		return WorkspaceMember{}, ErrInvalidInput
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WorkspaceMember{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentRole string
	var m WorkspaceMember
	err = tx.QueryRow(ctx, `
		SELECT u.id, u.email, u.name, wm.role, wm.created_at
		FROM workspace_members wm
		JOIN users u ON u.id = wm.user_id
		WHERE wm.workspace_id = $1 AND wm.user_id = $2
	`, workspaceID, targetUserID).Scan(&m.UserID, &m.Email, &m.Name, &currentRole, &m.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WorkspaceMember{}, ErrNotFound
		}
		return WorkspaceMember{}, err
	}

	if currentRole == "owner" && newRole != "owner" {
		if actorRole != "owner" {
			return WorkspaceMember{}, ErrForbidden
		}
		var ownerCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM workspace_members WHERE workspace_id = $1 AND role = 'owner'
		`, workspaceID).Scan(&ownerCount); err != nil {
			return WorkspaceMember{}, err
		}
		if ownerCount <= 1 {
			return WorkspaceMember{}, ErrLastOwner
		}
	}

	if newRole == "owner" && currentRole != "owner" {
		if actorRole != "owner" {
			return WorkspaceMember{}, ErrForbidden
		}
		if _, err := tx.Exec(ctx, `
			UPDATE workspace_members SET role = 'admin' WHERE workspace_id = $1 AND user_id = $2
		`, workspaceID, actorID); err != nil {
			return WorkspaceMember{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE workspace_members SET role = $3 WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, targetUserID, newRole); err != nil {
		return WorkspaceMember{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return WorkspaceMember{}, err
	}
	m.Role = newRole
	return m, nil
}

func (s *Service) RemoveWorkspaceMember(ctx context.Context, workspaceID, actorID, targetUserID uuid.UUID) error {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	minRole := "admin"
	if actorID == targetUserID {
		minRole = "viewer"
	}
	actorRole, err := s.RequireRole(ctx, workspaceID, actorID, minRole)
	if err != nil {
		return err
	}

	var targetRole string
	err = s.pool.QueryRow(ctx, `
		SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, targetUserID).Scan(&targetRole)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if targetRole == "owner" {
		if actorID != targetUserID && actorRole != "owner" {
			return ErrForbidden
		}
		var ownerCount int
		if err := s.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM workspace_members WHERE workspace_id = $1 AND role = 'owner'
		`, workspaceID).Scan(&ownerCount); err != nil {
			return err
		}
		if ownerCount <= 1 {
			return ErrLastOwner
		}
	}

	ct, err := s.pool.Exec(ctx, `
		DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2
	`, workspaceID, targetUserID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) ListProjects(ctx context.Context, workspaceID, userID uuid.UUID) ([]Project, error) {
	if err := RequireScope(ctx, ScopeProjectsRead); err != nil {
		return nil, err
	}
	if _, err := s.RequireRole(ctx, workspaceID, userID, "viewer"); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, workspace_id, key, name, story_point_scale, task_seq, created_at
		FROM projects
		WHERE workspace_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.Key, &p.Name, &p.StoryPointScale, &p.TaskSeq, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

var defaultStatuses = []struct {
	Name     string
	Slug     string
	Category string
	Position int
	Color    string
}{
	{"Backlog", "backlog", "todo", 0, "#64748b"},
	{"To Do", "todo", "todo", 1, "#3b82f6"},
	{"In Progress", "in-progress", "in_progress", 2, "#f59e0b"},
	{"In Review", "in-review", "in_review", 3, "#8b5cf6"},
	{"Done", "done", "done", 4, "#10b981"},
	{"Canceled", "canceled", "canceled", 5, "#ef4444"},
}

func (s *Service) CreateProject(ctx context.Context, workspaceID, userID uuid.UUID, key, name, scale string) (Project, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return Project{}, err
	}
	if _, err := s.RequireRole(ctx, workspaceID, userID, "admin"); err != nil {
		return Project{}, err
	}
	key = strings.ToUpper(strings.TrimSpace(key))
	name = strings.TrimSpace(name)
	if key == "" || name == "" {
		return Project{}, ErrInvalidInput
	}
	if scale == "" {
		scale = "fibonacci"
	} else if !isValidScale(scale) {
		return Project{}, ErrInvalidInput
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Project{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var p Project
	err = tx.QueryRow(ctx, `
		INSERT INTO projects (workspace_id, key, name, story_point_scale)
		VALUES ($1, $2, $3, $4)
		RETURNING id, workspace_id, key, name, story_point_scale, task_seq, created_at
	`, workspaceID, key, name, scale).Scan(&p.ID, &p.WorkspaceID, &p.Key, &p.Name, &p.StoryPointScale, &p.TaskSeq, &p.CreatedAt)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return Project{}, ErrConflict
		}
		return Project{}, err
	}

	for _, st := range defaultStatuses {
		_, err = tx.Exec(ctx, `
			INSERT INTO project_statuses (project_id, name, slug, category, position, color)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, p.ID, st.Name, st.Slug, st.Category, st.Position, st.Color)
		if err != nil {
			return Project{}, fmt.Errorf("insert default status %s: %w", st.Slug, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Project{}, err
	}
	return p, nil
}

func (s *Service) ListProjectStatuses(ctx context.Context, projectID, userID uuid.UUID) ([]ProjectStatus, error) {
	if err := RequireScope(ctx, ScopeProjectsRead); err != nil {
		return nil, err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, userID, "viewer"); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, project_id, name, slug, category, position, color
		FROM project_statuses
		WHERE project_id = $1
		ORDER BY position ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectStatus
	for rows.Next() {
		var st ProjectStatus
		if err := rows.Scan(&st.ID, &st.ProjectID, &st.Name, &st.Slug, &st.Category, &st.Position, &st.Color); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) DeleteProjectStatus(ctx context.Context, projectID, statusID, userID uuid.UUID) error {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, userID, "admin"); err != nil {
		return err
	}
	var count int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM tasks WHERE project_id = $1 AND status_id = $2 AND deleted_at IS NULL
	`, projectID, statusID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrStatusHasTask
	}
	ct, err := s.pool.Exec(ctx, `DELETE FROM project_statuses WHERE id = $1 AND project_id = $2`, statusID, projectID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func isValidScale(scale string) bool {
	return scale == "fibonacci" || scale == "tshirt" || scale == "linear"
}

func isValidStatusCategory(cat string) bool {
	return cat == "todo" || cat == "in_progress" || cat == "in_review" || cat == "done" || cat == "canceled"
}

func slugify(input string) string {
	input = strings.TrimSpace(strings.ToLower(input))
	var b strings.Builder
	prevDash := false
	for _, r := range input {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func (s *Service) UpdateProject(ctx context.Context, projectID, actorID uuid.UUID, name, scale string) (Project, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return Project{}, err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, actorID, "admin"); err != nil {
		return Project{}, err
	}
	name = strings.TrimSpace(name)
	scale = strings.TrimSpace(strings.ToLower(scale))
	if name == "" && scale == "" {
		return Project{}, ErrInvalidInput
	}
	if scale != "" && !isValidScale(scale) {
		return Project{}, ErrInvalidInput
	}

	var cur Project
	err := s.pool.QueryRow(ctx, `
		SELECT id, workspace_id, key, name, story_point_scale, task_seq, created_at
		FROM projects WHERE id = $1 AND deleted_at IS NULL
	`, projectID).Scan(&cur.ID, &cur.WorkspaceID, &cur.Key, &cur.Name, &cur.StoryPointScale, &cur.TaskSeq, &cur.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Project{}, ErrNotFound
		}
		return Project{}, err
	}

	if name != "" {
		cur.Name = name
	}
	if scale != "" {
		cur.StoryPointScale = scale
	}

	var updated Project
	err = s.pool.QueryRow(ctx, `
		UPDATE projects
		SET name = $2, story_point_scale = $3
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, workspace_id, key, name, story_point_scale, task_seq, created_at
	`, projectID, cur.Name, cur.StoryPointScale).Scan(
		&updated.ID, &updated.WorkspaceID, &updated.Key, &updated.Name,
		&updated.StoryPointScale, &updated.TaskSeq, &updated.CreatedAt,
	)
	if err != nil {
		return Project{}, err
	}
	return updated, nil
}

func (s *Service) DeleteProject(ctx context.Context, projectID, actorID uuid.UUID) error {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, actorID, "admin"); err != nil {
		return err
	}
	ct, err := s.pool.Exec(ctx, `
		UPDATE projects SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL
	`, projectID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) CreateProjectStatus(ctx context.Context, projectID, actorID uuid.UUID, name, slug, category, color string, position *int) (ProjectStatus, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return ProjectStatus{}, err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, actorID, "admin"); err != nil {
		return ProjectStatus{}, err
	}
	name = strings.TrimSpace(name)
	category = strings.TrimSpace(strings.ToLower(category))
	color = strings.TrimSpace(color)
	if name == "" || !isValidStatusCategory(category) {
		return ProjectStatus{}, ErrInvalidInput
	}
	if slug == "" {
		slug = slugify(name)
	} else {
		slug = slugify(slug)
	}
	if slug == "" {
		return ProjectStatus{}, ErrInvalidInput
	}
	if color == "" {
		color = "#64748b"
	}

	pos := 0
	if position != nil && *position >= 0 {
		pos = *position
	} else {
		if err := s.pool.QueryRow(ctx, `
			SELECT COALESCE(MAX(position), -1) + 1 FROM project_statuses WHERE project_id = $1
		`, projectID).Scan(&pos); err != nil {
			return ProjectStatus{}, err
		}
	}

	var st ProjectStatus
	err := s.pool.QueryRow(ctx, `
		INSERT INTO project_statuses (project_id, name, slug, category, position, color)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, project_id, name, slug, category, position, color
	`, projectID, name, slug, category, pos, color).Scan(
		&st.ID, &st.ProjectID, &st.Name, &st.Slug, &st.Category, &st.Position, &st.Color,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return ProjectStatus{}, ErrConflict
		}
		return ProjectStatus{}, err
	}
	return st, nil
}

func (s *Service) UpdateProjectStatus(ctx context.Context, projectID, statusID, actorID uuid.UUID, name, category, color *string, position *int) (ProjectStatus, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return ProjectStatus{}, err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, actorID, "admin"); err != nil {
		return ProjectStatus{}, err
	}
	var cur ProjectStatus
	err := s.pool.QueryRow(ctx, `
		SELECT id, project_id, name, slug, category, position, color
		FROM project_statuses WHERE id = $1 AND project_id = $2
	`, statusID, projectID).Scan(&cur.ID, &cur.ProjectID, &cur.Name, &cur.Slug, &cur.Category, &cur.Position, &cur.Color)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectStatus{}, ErrNotFound
		}
		return ProjectStatus{}, err
	}

	if name != nil {
		trimmed := strings.TrimSpace(*name)
		if trimmed == "" {
			return ProjectStatus{}, ErrInvalidInput
		}
		cur.Name = trimmed
	}
	if category != nil {
		cat := strings.TrimSpace(strings.ToLower(*category))
		if !isValidStatusCategory(cat) {
			return ProjectStatus{}, ErrInvalidInput
		}
		cur.Category = cat
	}
	if color != nil {
		c := strings.TrimSpace(*color)
		if c == "" {
			return ProjectStatus{}, ErrInvalidInput
		}
		cur.Color = c
	}
	if position != nil {
		if *position < 0 {
			return ProjectStatus{}, ErrInvalidInput
		}
		cur.Position = *position
	}

	var updated ProjectStatus
	err = s.pool.QueryRow(ctx, `
		UPDATE project_statuses
		SET name = $3, category = $4, color = $5, position = $6
		WHERE id = $1 AND project_id = $2
		RETURNING id, project_id, name, slug, category, position, color
	`, statusID, projectID, cur.Name, cur.Category, cur.Color, cur.Position).Scan(
		&updated.ID, &updated.ProjectID, &updated.Name, &updated.Slug, &updated.Category, &updated.Position, &updated.Color,
	)
	if err != nil {
		return ProjectStatus{}, err
	}
	return updated, nil
}

func (s *Service) ReorderProjectStatuses(ctx context.Context, projectID, actorID uuid.UUID, statusIDs []uuid.UUID) ([]ProjectStatus, error) {
	if err := RequireSessionOrInternal(ctx); err != nil {
		return nil, err
	}
	if _, _, err := s.RequireProjectRole(ctx, projectID, actorID, "admin"); err != nil {
		return nil, err
	}
	if len(statusIDs) == 0 {
		return nil, ErrInvalidInput
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for idx, id := range statusIDs {
		ct, err := tx.Exec(ctx, `
			UPDATE project_statuses SET position = $3 WHERE id = $1 AND project_id = $2
		`, id, projectID, idx)
		if err != nil {
			return nil, err
		}
		if ct.RowsAffected() == 0 {
			return nil, ErrNotFound
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListProjectStatuses(ctx, projectID, actorID)
}
