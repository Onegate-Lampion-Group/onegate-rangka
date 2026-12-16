package mcpserver

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangka/api/internal/auth"
	"github.com/rangka/api/internal/httpx"
)

// ServeHTTP serves the Streamable HTTP MCP endpoint (/mcp).
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.deps.Enabled {
		httpx.WriteError(w, http.StatusServiceUnavailable, "Server MCP sedang dinonaktifkan oleh konfigurasi sistem", "mcp_disabled")
		return
	}
	if pat, ok := auth.PATFromContext(r.Context()); ok {
		wsEnabled, err := s.isWorkspaceMCPEnabled(r.Context(), pat.WorkspaceID)
		if err != nil {
			httpx.WriteError(w, http.StatusForbidden, "Workspace tidak ditemukan atau tidak dapat diakses", "forbidden")
			return
		}
		if !wsEnabled {
			httpx.WriteError(w, http.StatusForbidden, "Koneksi AI (MCP) dinonaktifkan pada pengaturan workspace ini", "workspace_mcp_disabled")
			return
		}
	}
	s.httpHandler.ServeHTTP(w, r)
}

func (s *Service) isWorkspaceMCPEnabled(ctx context.Context, workspaceID uuid.UUID) (bool, error) {
	var enabled bool
	err := s.deps.Pool.QueryRow(ctx, `
		SELECT mcp_enabled FROM workspaces WHERE id = $1 AND deleted_at IS NULL
	`, workspaceID).Scan(&enabled)
	return enabled, err
}

// GetInfo handles GET /api/v1/workspaces/{workspaceId}/mcp/info.
func (s *Service) GetInfo(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	role, err := s.deps.AuthSvc.RequireRole(r.Context(), wsID, au.ID, "viewer")
	if err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}

	var query string
	var args []any
	if auth.RoleRank(role) >= auth.RoleRank("admin") {
		query = `
			SELECT l.id, l.workspace_id, l.pat_id, COALESCE(p.name, ''), COALESCE(p.token_prefix, ''),
			       l.user_id, COALESCE(u.name, ''), l.method, l.tool_name, l.status, l.error_code, l.duration_ms, l.created_at
			FROM mcp_audit_logs l
			LEFT JOIN personal_access_tokens p ON p.id = l.pat_id
			LEFT JOIN users u ON u.id = l.user_id
			WHERE l.workspace_id = $1
			ORDER BY l.created_at DESC
			LIMIT 50
		`
		args = []any{wsID}
	} else {
		query = `
			SELECT l.id, l.workspace_id, l.pat_id, COALESCE(p.name, ''), COALESCE(p.token_prefix, ''),
			       l.user_id, COALESCE(u.name, ''), l.method, l.tool_name, l.status, l.error_code, l.duration_ms, l.created_at
			FROM mcp_audit_logs l
			LEFT JOIN personal_access_tokens p ON p.id = l.pat_id
			LEFT JOIN users u ON u.id = l.user_id
			WHERE l.workspace_id = $1 AND l.user_id = $2
			ORDER BY l.created_at DESC
			LIMIT 50
		`
		args = []any{wsID, au.ID}
	}

	rows, err := s.deps.Pool.Query(r.Context(), query, args...)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal memuat informasi MCP")
		return
	}
	defer rows.Close()

	logs := make([]AuditLogEntry, 0)
	for rows.Next() {
		var entry AuditLogEntry
		if err := rows.Scan(
			&entry.ID, &entry.WorkspaceID, &entry.PATID, &entry.TokenName, &entry.TokenPrefix,
			&entry.UserID, &entry.UserName, &entry.Method, &entry.ToolName, &entry.Status,
			&entry.ErrorCode, &entry.DurationMs, &entry.CreatedAt,
		); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Gagal membaca log audit MCP")
			return
		}
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal membaca log audit MCP")
		return
	}

	wsEnabled, err := s.isWorkspaceMCPEnabled(r.Context(), wsID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "Workspace tidak ditemukan")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"enabled":            s.deps.Enabled && wsEnabled,
		"server_enabled":     s.deps.Enabled,
		"workspace_enabled":  wsEnabled,
		"endpoint_path":      "/mcp",
		"rate_limit_per_min": s.deps.RateLimitPerMin,
		"tools":              s.ToolCatalog(),
		"audit_logs":         logs,
	})
}

// TestConnection handles POST /api/v1/workspaces/{workspaceId}/mcp/test.
// It validates optional PAT credentials (without persisting them) and runs an in-process MCP handshake + list check.
func (s *Service) TestConnection(w http.ResponseWriter, r *http.Request) {
	au, _ := auth.UserFromContext(r.Context())
	wsID, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ID workspace tidak valid")
		return
	}
	if _, err := s.deps.AuthSvc.RequireRole(r.Context(), wsID, au.ID, "viewer"); err != nil {
		httpx.WriteError(w, http.StatusForbidden, "Akses ditolak")
		return
	}
	if !s.deps.Enabled {
		httpx.WriteError(w, http.StatusServiceUnavailable, "Server MCP sedang dinonaktifkan", "mcp_disabled")
		return
	}
	wsEnabled, err := s.isWorkspaceMCPEnabled(r.Context(), wsID)
	if err != nil || !wsEnabled {
		httpx.WriteError(w, http.StatusForbidden, "Koneksi AI (MCP) dinonaktifkan pada pengaturan workspace ini", "workspace_mcp_disabled")
		return
	}

	var req struct {
		PAT string `json:"pat"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil && !errors.Is(err, io.EOF) {
		httpx.WriteError(w, http.StatusBadRequest, "Format JSON tidak valid")
		return
	}

	probeUser := au
	probePAT := auth.PATContext{
		WorkspaceID: wsID,
		Scopes:      auth.AllPATScopes(),
	}
	if req.PAT != "" {
		patUser, verifiedPAT, ok := auth.VerifyPATToken(r.Context(), s.deps.Pool, req.PAT)
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Token PAT uji tidak valid atau sudah kedaluwarsa", "unauthorized")
			return
		}
		if verifiedPAT.WorkspaceID != wsID {
			httpx.WriteError(w, http.StatusForbidden, "Token PAT uji tidak terikat pada workspace ini", "forbidden")
			return
		}
		if _, err := s.deps.AuthSvc.RequireRole(r.Context(), wsID, patUser.ID, "viewer"); err != nil {
			httpx.WriteError(w, http.StatusForbidden, "Pemilik PAT tidak memiliki akses ke workspace ini", "forbidden")
			return
		}
		probeUser = patUser
		probePAT = verifiedPAT
	}

	probeCtx := withSkipAudit(auth.WithUserAndPAT(r.Context(), probeUser, &probePAT))
	serverTransport, clientTransport := mcp.NewInMemoryTransports()

	serverSession, err := s.mcpServer.Connect(probeCtx, serverTransport, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal memulai sesi uji MCP server")
		return
	}
	defer func() { _ = serverSession.Close() }()

	client := mcp.NewClient(&mcp.Implementation{Name: "rangka-mcp-probe", Version: "0.1.0"}, nil)
	clientSession, err := client.Connect(probeCtx, clientTransport, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Handshake in-process MCP gagal")
		return
	}
	defer func() { _ = clientSession.Close() }()

	toolsRes, err := clientSession.ListTools(probeCtx, nil)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "Gagal memeriksa daftar tools MCP")
		return
	}
	resourcesRes, _ := clientSession.ListResources(probeCtx, nil)
	promptsRes, _ := clientSession.ListPrompts(probeCtx, nil)

	initRes := clientSession.InitializeResult()
	serverName := "rangka-mcp"
	serverVersion := "0.1.0"
	protocolVersion := ""
	if initRes != nil {
		protocolVersion = initRes.ProtocolVersion
		if initRes.ServerInfo != nil {
			serverName = initRes.ServerInfo.Name
			serverVersion = initRes.ServerInfo.Version
		}
	}

	resourcesCount := 0
	if resourcesRes != nil {
		resourcesCount = len(resourcesRes.Resources)
	}
	promptsCount := 0
	if promptsRes != nil {
		promptsCount = len(promptsRes.Prompts)
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"server_name":      serverName,
		"server_version":   serverVersion,
		"protocol_version": protocolVersion,
		"tools_count":      len(toolsRes.Tools),
		"resources_count":  resourcesCount,
		"prompts_count":    promptsCount,
		"message":          "Handshake MCP berhasil dan seluruh tool siap digunakan.",
	})
}
