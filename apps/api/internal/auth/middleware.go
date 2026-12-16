package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rangka/api/internal/httpx"
	"github.com/redis/go-redis/v9"
)

type contextKey string

const (
	userContextKey contextKey = "rangka_user"
	authModeKey    contextKey = "rangka_auth_mode"
	patContextKey  contextKey = "rangka_pat"
)

// AuthUser represents the authenticated user attached to request context.
type AuthUser struct {
	ID    uuid.UUID
	Email string
	Name  string
}

// PATContext stores the workspace binding and granted scopes for a PAT-authenticated request.
type PATContext struct {
	TokenID     uuid.UUID
	WorkspaceID uuid.UUID
	Scopes      []string
}

// UserFromContext extracts the authenticated user from context.
func UserFromContext(ctx context.Context) (AuthUser, bool) {
	u, ok := ctx.Value(userContextKey).(AuthUser)
	return u, ok
}

// PATFromContext extracts PAT metadata from context when authenticated via a Personal Access Token.
func PATFromContext(ctx context.Context) (PATContext, bool) {
	p, ok := ctx.Value(patContextKey).(PATContext)
	return p, ok
}

// AuthModeFromContext returns the authentication mode ("pat", "session", or "").
func AuthModeFromContext(ctx context.Context) string {
	mode, _ := ctx.Value(authModeKey).(string)
	return mode
}

// WithUserAndPAT returns a derived context carrying user identity and optional PAT context.
func WithUserAndPAT(ctx context.Context, user AuthUser, pat *PATContext) context.Context {
	ctx = context.WithValue(ctx, userContextKey, user)
	if pat != nil {
		ctx = context.WithValue(ctx, authModeKey, "pat")
		ctx = context.WithValue(ctx, patContextKey, *pat)
	} else {
		ctx = context.WithValue(ctx, authModeKey, "session")
	}
	return ctx
}

// SessionCookieName is the HttpOnly session cookie name.
const SessionCookieName = "rangka_session"

// CORSMiddleware enforces strict origin-based CORS for API/session endpoints and
// exposes MCP headers for Streamable HTTP clients on /mcp.
func CORSMiddleware(appOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			isMCPPath := r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/")
			if origin != "" && origin == appOrigin {
				w.Header().Set("Access-Control-Allow-Origin", appOrigin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, If-Match, Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID, Accept")
				w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Vary", "Origin")
			} else if isMCPPath && origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID, Accept")
				w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
				w.Header().Set("Vary", "Origin")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitMiddleware limits requests per client IP using Redis INCR + EXPIRE.
func RateLimitMiddleware(rdb *redis.Client, prefix string, maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb != nil {
				ip := clientIP(r)
				key := "rl:" + prefix + ":" + ip
				count, err := rdb.Incr(r.Context(), key).Result()
				if err == nil {
					if count == 1 {
						_ = rdb.Expire(r.Context(), key, window).Err()
					}
					if count > int64(maxRequests) {
						httpx.WriteError(w, http.StatusTooManyRequests, "Terlalu banyak permintaan, coba lagi nanti", "rate_limited")
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// MCPRateLimitMiddleware limits MCP HTTP requests per Bearer token prefix (or client IP fallback).
func MCPRateLimitMiddleware(rdb *redis.Client, prefix string, maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rdb != nil && maxRequests > 0 {
				subject := clientIP(r)
				if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
					raw := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
					if len(raw) >= 12 {
						subject = raw[:12]
					}
				}
				key := "rl:" + prefix + ":" + subject
				count, err := rdb.Incr(r.Context(), key).Result()
				if err == nil {
					if count == 1 {
						_ = rdb.Expire(r.Context(), key, window).Err()
					}
					if count > int64(maxRequests) {
						httpx.WriteError(w, http.StatusTooManyRequests, "Batas permintaan MCP tercapai, coba lagi nanti", "rate_limited")
						return
					}
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		parts := strings.Split(fwd, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// AuthenticatePATOnlyMiddleware strictly requires a valid Bearer PAT and rejects browser session cookies.
func AuthenticatePATOnlyMiddleware(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				w.Header().Set("WWW-Authenticate", "Bearer")
				httpx.WriteError(w, http.StatusUnauthorized, "Token Bearer PAT diperlukan untuk mengakses MCP", "unauthorized")
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			user, patCtx, ok := verifyPAT(r.Context(), pool, token)
			if !ok {
				w.Header().Set("WWW-Authenticate", "Bearer")
				httpx.WriteError(w, http.StatusUnauthorized, "Token PAT tidak valid atau sudah kedaluwarsa", "unauthorized")
				return
			}
			ctx := WithUserAndPAT(r.Context(), user, &patCtx)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// AuthenticateMiddleware authenticates via Bearer PAT or HttpOnly session cookie,
// and enforces X-Requested-With CSRF protection on cookie-authenticated mutating requests.
func AuthenticateMiddleware(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if strings.HasPrefix(authHeader, "Bearer ") {
				token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
				user, patCtx, ok := verifyPAT(r.Context(), pool, token)
				if !ok {
					httpx.WriteError(w, http.StatusUnauthorized, "Token PAT tidak valid atau sudah kedaluwarsa", "unauthorized")
					return
				}
				ctx := WithUserAndPAT(r.Context(), user, &patCtx)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}

			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				httpx.WriteError(w, http.StatusUnauthorized, "Autentikasi diperlukan", "unauthorized")
				return
			}

			// Enforce CSRF header on mutating browser cookie requests.
			if isMutatingMethod(r.Method) && r.Header.Get("X-Requested-With") == "" {
				httpx.WriteError(w, http.StatusForbidden, "Header CSRF X-Requested-With diperlukan", "csrf_failed")
				return
			}

			var user AuthUser
			err = pool.QueryRow(r.Context(), `
				SELECT u.id, u.email, u.name
				FROM sessions s
				JOIN users u ON u.id = s.user_id
				WHERE s.id = $1 AND s.expires_at > NOW()
			`, cookie.Value).Scan(&user.ID, &user.Email, &user.Name)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Sesi tidak valid atau telah berakhir", "unauthorized")
				return
			}

			ctx := WithUserAndPAT(r.Context(), user, nil)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isMutatingMethod(method string) bool {
	return method == http.MethodPost ||
		method == http.MethodPut ||
		method == http.MethodPatch ||
		method == http.MethodDelete
}

// VerifyPATToken validates a raw Personal Access Token and returns the owning user and PAT metadata.
func VerifyPATToken(ctx context.Context, pool *pgxpool.Pool, rawToken string) (AuthUser, PATContext, bool) {
	return verifyPAT(ctx, pool, strings.TrimSpace(rawToken))
}

func verifyPAT(ctx context.Context, pool *pgxpool.Pool, rawToken string) (AuthUser, PATContext, bool) {
	if !strings.HasPrefix(rawToken, "rgk_live_") {
		return AuthUser{}, PATContext{}, false
	}
	sum := sha256.Sum256([]byte(rawToken))
	hashHex := hex.EncodeToString(sum[:])

	var user AuthUser
	var pat PATContext
	err := pool.QueryRow(ctx, `
		SELECT p.id, p.workspace_id, p.scopes, u.id, u.email, u.name
		FROM personal_access_tokens p
		JOIN users u ON u.id = p.user_id
		WHERE p.token_hash = $1 AND (p.expires_at IS NULL OR p.expires_at > NOW())
	`, hashHex).Scan(&pat.TokenID, &pat.WorkspaceID, &pat.Scopes, &user.ID, &user.Email, &user.Name)
	if err != nil {
		return AuthUser{}, PATContext{}, false
	}
	_, _ = pool.Exec(ctx, `UPDATE personal_access_tokens SET last_used_at = NOW() WHERE id = $1`, pat.TokenID)
	return user, pat, true
}
