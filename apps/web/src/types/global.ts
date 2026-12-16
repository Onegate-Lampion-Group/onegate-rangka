export type WorkspaceRole = 'owner' | 'admin' | 'member' | 'viewer';
export type StoryPointScale = 'fibonacci' | 'tshirt' | 'linear';
export type StatusCategory = 'todo' | 'in_progress' | 'in_review' | 'done' | 'canceled';
export type DocType = 'prd' | 'code_convention' | 'rfc' | 'adr' | 'runbook' | 'general';
export type DocStatus = 'draft' | 'in_review' | 'approved' | 'deprecated';
export type TaskPriority = 'urgent' | 'high' | 'medium' | 'low';

export interface User {
  id: string;
  email: string;
  name: string;
  avatar_url?: string | null;
  created_at: string;
}

export interface Workspace {
  id: string;
  name: string;
  slug: string;
  role?: WorkspaceRole;
  mcp_enabled?: boolean;
  created_at: string;
}

export interface Project {
  id: string;
  workspace_id: string;
  key: string;
  name: string;
  story_point_scale: StoryPointScale;
  task_seq: number;
  created_at: string;
}

export interface ProjectStatus {
  id: string;
  project_id: string;
  name: string;
  slug: string;
  category: StatusCategory;
  position: number;
  color: string;
}

export interface TiptapNode {
  type: string;
  attrs?: Record<string, unknown>;
  content?: TiptapNode[];
  text?: string;
}

export interface DocumentItem {
  id: string;
  workspace_id: string;
  project_id?: string | null;
  parent_id?: string | null;
  title: string;
  slug: string;
  doc_type: DocType;
  status: DocStatus;
  content_json: TiptapNode;
  content_md: string;
  current_version: number;
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
}

export interface TaskItem {
  id: string;
  project_id: string;
  sprint_id?: string | null;
  parent_task_id?: string | null;
  code: string;
  title: string;
  description_json: TiptapNode;
  description_text: string;
  status_id: string;
  priority: TaskPriority;
  story_points?: number | null;
  position: number;
  assignee_id?: string | null;
  reporter_id: string;
  due_date?: string | null;
  created_at: string;
  updated_at: string;
  subtask_points?: number;
}

export interface TaskDocLink {
  id: string;
  task_id: string;
  task_code?: string;
  task_title?: string;
  document_id: string;
  document_title?: string;
  block_id?: string | null;
  block_content_hash?: string | null;
  is_out_of_sync: boolean;
  is_orphaned: boolean;
  created_at: string;
}

export interface SprintItem {
  id: string;
  project_id: string;
  name: string;
  goal: string;
  start_date?: string | null;
  end_date?: string | null;
  status: 'planned' | 'active' | 'completed';
  capacity_points: number;
  created_at: string;
}

export interface NotificationItem {
  id: string;
  workspace_id: string;
  user_id: string;
  type: 'mention' | 'task_assigned' | 'doc_review' | 'ci_failed';
  title: string;
  body: string;
  entity_type: string;
  entity_id: string;
  is_read: boolean;
  created_at: string;
}
