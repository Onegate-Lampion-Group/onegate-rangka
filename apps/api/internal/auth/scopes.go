package auth

import (
	"context"
	"slices"
	"strings"
)

const (
	ScopeDocsRead     = "docs:read"
	ScopeDocsWrite    = "docs:write"
	ScopeTasksRead    = "tasks:read"
	ScopeTasksWrite   = "tasks:write"
	ScopeSearchRead   = "search:read"
	ScopeSprintsRead  = "sprints:read"
	ScopeSprintsWrite = "sprints:write"
	ScopeGitCIRead    = "git_ci:read"
	ScopeProjectsRead = "projects:read"
)

var validPATScopes = map[string]struct{}{
	ScopeDocsRead:     {},
	ScopeDocsWrite:    {},
	ScopeTasksRead:    {},
	ScopeTasksWrite:   {},
	ScopeSearchRead:   {},
	ScopeSprintsRead:  {},
	ScopeSprintsWrite: {},
	ScopeGitCIRead:    {},
	ScopeProjectsRead: {},
}

// AllPATScopes returns the canonical list of supported Personal Access Token scopes.
func AllPATScopes() []string {
	return []string{
		ScopeDocsRead,
		ScopeDocsWrite,
		ScopeTasksRead,
		ScopeTasksWrite,
		ScopeSearchRead,
		ScopeSprintsRead,
		ScopeSprintsWrite,
		ScopeGitCIRead,
		ScopeProjectsRead,
	}
}

// ValidateAndNormalizeScopes trims, deduplicates, and validates scopes against the whitelist.
func ValidateAndNormalizeScopes(scopes []string) ([]string, error) {
	if len(scopes) == 0 {
		return []string{ScopeDocsRead, ScopeTasksRead}, nil
	}
	seen := make(map[string]struct{}, len(scopes))
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		sc := strings.TrimSpace(raw)
		if _, ok := validPATScopes[sc]; !ok {
			return nil, ErrInvalidInput
		}
		if _, dup := seen[sc]; dup {
			continue
		}
		seen[sc] = struct{}{}
		out = append(out, sc)
	}
	return out, nil
}

// HasScope checks whether the request context satisfies the required scope.
// Session-authenticated requests and direct internal calls are always allowed.
func HasScope(ctx context.Context, required string) bool {
	if AuthModeFromContext(ctx) != "pat" {
		return true
	}
	pat, ok := PATFromContext(ctx)
	if !ok {
		return false
	}
	if slices.Contains(pat.Scopes, required) {
		return true
	}
	// Compatibility fallback: any workspace read scope satisfies projects:read.
	if required == ScopeProjectsRead {
		for _, readScope := range []string{
			ScopeDocsRead,
			ScopeTasksRead,
			ScopeSearchRead,
			ScopeSprintsRead,
			ScopeGitCIRead,
		} {
			if slices.Contains(pat.Scopes, readScope) {
				return true
			}
		}
	}
	return false
}

// RequireScope enforces that PAT-authenticated requests hold the given scope.
func RequireScope(ctx context.Context, required string) error {
	if !HasScope(ctx, required) {
		return ErrForbidden
	}
	return nil
}

// RequireAnyScope enforces that PAT-authenticated requests hold at least one of the provided scopes.
func RequireAnyScope(ctx context.Context, scopes ...string) error {
	if AuthModeFromContext(ctx) != "pat" {
		return nil
	}
	for _, sc := range scopes {
		if HasScope(ctx, sc) {
			return nil
		}
	}
	return ErrForbidden
}

// RequireSessionOrInternal blocks PAT-authenticated callers from workspace/token administration routes.
func RequireSessionOrInternal(ctx context.Context) error {
	if AuthModeFromContext(ctx) == "pat" {
		return ErrForbidden
	}
	return nil
}
