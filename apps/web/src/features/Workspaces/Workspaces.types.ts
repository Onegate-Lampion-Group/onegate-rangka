import type { WorkspaceRole } from '../../types/global';

export interface WorkspaceMember {
  user_id: string;
  email: string;
  name: string;
  role: WorkspaceRole;
  created_at: string;
}

export interface WorkspaceFormInput {
  name: string;
  slug: string;
  mcp_enabled?: boolean;
}

export type PATExpiryOption = '30d' | '90d' | '1y' | 'never';

export interface PATItem {
  id: string;
  workspace_id: string;
  name: string;
  token_prefix: string;
  scopes: string[];
  expires_at?: string | null;
  last_used_at?: string | null;
  created_at: string;
  token?: string;
}

export interface CreatePATInput {
  workspace_id: string;
  name: string;
  scopes: string[];
  expires_at?: string | null;
}

export type MCPToolMode = 'read' | 'write';

export type MCPAuditStatus = 'ok' | 'error' | 'denied';

export interface MCPToolInfo {
  name: string;
  description: string;
  required_scopes: string[];
  min_role: WorkspaceRole;
  mode: MCPToolMode;
}

export interface MCPAuditLogEntry {
  id: string;
  workspace_id: string;
  pat_id?: string | null;
  token_name: string;
  token_prefix: string;
  user_id?: string | null;
  user_name: string;
  method: string;
  tool_name: string;
  status: MCPAuditStatus;
  error_code: string;
  duration_ms: number;
  created_at: string;
}

export interface MCPInfoResponse {
  enabled: boolean;
  server_enabled?: boolean;
  workspace_enabled?: boolean;
  endpoint_path: string;
  rate_limit_per_min: number;
  tools: MCPToolInfo[];
  audit_logs: MCPAuditLogEntry[];
}

export interface TestMCPResponse {
  ok: boolean;
  server_name: string;
  server_version: string;
  protocol_version: string;
  tools_count: number;
  resources_count: number;
  prompts_count: number;
  message: string;
}

export type MCPClientPreset = 'streamable_http' | 'ide_json' | 'stdio_bridge';
