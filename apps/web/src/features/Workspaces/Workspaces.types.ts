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
}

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
}
