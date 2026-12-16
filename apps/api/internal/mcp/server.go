package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/docs"
	"github.com/rangka/api/internal/integration"
	"github.com/rangka/api/internal/search"
	"github.com/rangka/api/internal/tasks"
)

type contextKey string

const (
	auditOutcomeKey contextKey = "rangka_mcp_audit_outcome"
	skipAuditKey    contextKey = "rangka_mcp_skip_audit"
)

type auditOutcome struct {
	status    string
	errorCode string
}

// Dependencies bundles backend services required by the Rangka MCP server.
type Dependencies struct {
	Pool            *pgxpool.Pool
	AuthSvc         *auth.Service
	DocsSvc         *docs.Service
	TasksSvc        *tasks.Service
	IntSvc          *integration.Service
	SearchSvc       *search.Service
	Enabled         bool
	RateLimitPerMin int
}

// ToolInfo describes an exposed MCP tool and its required Rangka permissions for UI/API discovery.
type ToolInfo struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	RequiredScopes []string `json:"required_scopes"`
	MinRole        string   `json:"min_role"`
	Mode           string   `json:"mode"` // read | write
}

// AuditLogEntry represents a row from mcp_audit_logs enriched with token & user labels.
type AuditLogEntry struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	PATID       *uuid.UUID `json:"pat_id"`
	TokenName   string     `json:"token_name"`
	TokenPrefix string     `json:"token_prefix"`
	UserID      *uuid.UUID `json:"user_id"`
	UserName    string     `json:"user_name"`
	Method      string     `json:"method"`
	ToolName    string     `json:"tool_name"`
	Status      string     `json:"status"`
	ErrorCode   string     `json:"error_code"`
	DurationMs  int        `json:"duration_ms"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Service wraps the official MCP Server, Streamable HTTP handler, and REST inspection helpers.
type Service struct {
	deps        Dependencies
	mcpServer   *mcp.Server
	httpHandler http.Handler
	tools       []ToolInfo
}

// NewService constructs and registers the Rangka MCP Server with Streamable HTTP transport.
func NewService(deps Dependencies) *Service {
	srv := mcp.NewServer(
		&mcp.Implementation{
			Name:    "rangka-mcp",
			Version: "0.1.0",
		},
		&mcp.ServerOptions{
			SchemaCache: mcp.NewSchemaCache(),
			Instructions: "Server MCP Rangka terhubung ke satu workspace yang dikunci pada Personal Access Token (PAT). " +
				"Panggil get_workspace_context terlebih dahulu untuk mengetahui daftar proyek, status task, dan anggota. " +
				"Gunakan expected_version dari get_document saat memanggil update_document.",
		},
	)

	s := &Service{
		deps:      deps,
		mcpServer: srv,
	}

	srv.AddReceivingMiddleware(s.auditMiddleware())

	s.registerReadTools()
	s.registerWriteTools()
	s.registerResourcesAndPrompts()

	s.httpHandler = mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return s.mcpServer
	}, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		DisableLocalhostProtection: true,
	})

	return s
}

// ToolCatalog returns metadata of all registered MCP tools.
func (s *Service) ToolCatalog() []ToolInfo {
	out := make([]ToolInfo, len(s.tools))
	copy(out, s.tools)
	return out
}

func (s *Service) auditMiddleware() mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if !shouldAuditMethod(method) || shouldSkipAudit(ctx) {
				return next(ctx, method, req)
			}

			start := time.Now()
			outcome := &auditOutcome{}
			ctx = context.WithValue(ctx, auditOutcomeKey, outcome)

			res, err := next(ctx, method, req)
			durationMs := int(time.Since(start).Milliseconds())

			toolName := extractAuditSubject(method, req)
			status, errorCode := resolveAuditStatus(outcome, res, err)

			if pat, ok := auth.PATFromContext(ctx); ok && s.deps.Pool != nil {
				var userID *uuid.UUID
				if u, okUser := auth.UserFromContext(ctx); okUser {
					uid := u.ID
					userID = &uid
				}
				var patID *uuid.UUID
				if pat.TokenID != uuid.Nil {
					pid := pat.TokenID
					patID = &pid
				}
				writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
				_, _ = s.deps.Pool.Exec(writeCtx, `
					INSERT INTO mcp_audit_logs (workspace_id, pat_id, user_id, method, tool_name, status, error_code, duration_ms)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				`, pat.WorkspaceID, patID, userID, method, toolName, status, errorCode, durationMs)
				cancel()
			}

			return res, err
		}
	}
}

func shouldAuditMethod(method string) bool {
	switch method {
	case "initialize", "tools/call", "resources/read", "prompts/get":
		return true
	default:
		return false
	}
}

func shouldSkipAudit(ctx context.Context) bool {
	skip, _ := ctx.Value(skipAuditKey).(bool)
	return skip
}

func withSkipAudit(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipAuditKey, true)
}

func setAuditOutcome(ctx context.Context, status, errorCode string) {
	if outcome, ok := ctx.Value(auditOutcomeKey).(*auditOutcome); ok && outcome != nil {
		outcome.status = status
		outcome.errorCode = errorCode
	}
}

func extractAuditSubject(method string, req mcp.Request) string {
	switch method {
	case "tools/call":
		if r, ok := req.(*mcp.CallToolRequest); ok && r.Params != nil {
			return r.Params.Name
		}
	case "resources/read":
		if r, ok := req.(*mcp.ReadResourceRequest); ok && r.Params != nil {
			return r.Params.URI
		}
	case "prompts/get":
		if r, ok := req.(*mcp.GetPromptRequest); ok && r.Params != nil {
			return r.Params.Name
		}
	}
	return ""
}

func resolveAuditStatus(outcome *auditOutcome, res mcp.Result, err error) (string, string) {
	if outcome != nil && outcome.status != "" {
		return outcome.status, outcome.errorCode
	}
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			return "denied", "forbidden"
		}
		if errors.Is(err, auth.ErrNotFound) || errors.Is(err, docs.ErrNotFound) || errors.Is(err, tasks.ErrNotFound) {
			return "error", "not_found"
		}
		return "error", "internal_error"
	}
	if ctr, ok := res.(*mcp.CallToolResult); ok && ctr != nil && ctr.IsError {
		return "error", "tool_error"
	}
	return "ok", ""
}

func requireMCPAuth(ctx context.Context) (auth.AuthUser, auth.PATContext, error) {
	user, okUser := auth.UserFromContext(ctx)
	pat, okPAT := auth.PATFromContext(ctx)
	if !okUser || !okPAT || pat.WorkspaceID == uuid.Nil {
		setAuditOutcome(ctx, "denied", "unauthorized")
		return auth.AuthUser{}, auth.PATContext{}, auth.ErrForbidden
	}
	return user, pat, nil
}

func toolJSONResult(v any) (*mcp.CallToolResult, any, error) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(raw)},
		},
	}, nil, nil
}

func toolErrorResult(ctx context.Context, status, errorCode, message string) (*mcp.CallToolResult, any, error) {
	setAuditOutcome(ctx, status, errorCode)
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{
			&mcp.TextContent{Text: message},
		},
	}, nil, nil
}

func handleToolServiceError(ctx context.Context, err error) (*mcp.CallToolResult, any, error) {
	switch {
	case errors.Is(err, auth.ErrForbidden):
		return toolErrorResult(ctx, "denied", "insufficient_scope", "Akses ditolak: token PAT tidak memiliki scope atau izin role yang diperlukan di workspace ini.")
	case errors.Is(err, docs.ErrVersionConflict):
		return toolErrorResult(ctx, "error", "version_conflict", "Konflik versi (409): dokumen telah diubah oleh pengguna lain. Panggil get_document terlebih dahulu untuk mengambil current_version terbaru sebelum mencoba ulang.")
	case errors.Is(err, docs.ErrNotFound), errors.Is(err, tasks.ErrNotFound), errors.Is(err, auth.ErrNotFound):
		return toolErrorResult(ctx, "error", "not_found", err.Error())
	case errors.Is(err, auth.ErrConflict):
		return toolErrorResult(ctx, "error", "conflict", "Data sudah ada atau terjadi konflik slug.")
	case errors.Is(err, auth.ErrInvalidInput):
		return toolErrorResult(ctx, "error", "invalid_input", "Parameter input tidak valid.")
	default:
		return toolErrorResult(ctx, "error", "internal_error", err.Error())
	}
}
