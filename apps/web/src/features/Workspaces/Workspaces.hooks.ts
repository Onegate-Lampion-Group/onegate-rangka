import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiFetch } from '../../lib/api';
import type { Workspace, WorkspaceRole } from '../../types/global';
import type {
  CreatePATInput,
  MCPInfoResponse,
  PATItem,
  TestMCPResponse,
  WorkspaceFormInput,
  WorkspaceMember,
} from './Workspaces.types';

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return err.message;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}

export function useWorkspaceManagement(workspaceId?: string) {
  const [members, setMembers] = useState<WorkspaceMember[]>([]);
  const [pats, setPats] = useState<PATItem[]>([]);
  const [mcpInfo, setMcpInfo] = useState<MCPInfoResponse | null>(null);
  const [loadingMembers, setLoadingMembers] = useState(false);
  const [loadingPats, setLoadingPats] = useState(false);
  const [loadingMcpInfo, setLoadingMcpInfo] = useState(false);
  const [testingMcp, setTestingMcp] = useState(false);
  const [togglingMcp, setTogglingMcp] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadMembers = useCallback(async () => {
    if (!workspaceId) {
      setMembers([]);
      return;
    }
    setLoadingMembers(true);
    setError(null);
    try {
      const list = await apiFetch<WorkspaceMember[]>(
        `/api/v1/workspaces/${workspaceId}/members`,
      );
      setMembers(list);
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal memuat daftar anggota'));
    } finally {
      setLoadingMembers(false);
    }
  }, [workspaceId]);

  const loadPats = useCallback(async () => {
    setLoadingPats(true);
    setError(null);
    try {
      const list = await apiFetch<PATItem[]>('/api/v1/auth/pat');
      setPats(
        workspaceId ? list.filter((item) => item.workspace_id === workspaceId) : list,
      );
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal memuat daftar token akses'));
    } finally {
      setLoadingPats(false);
    }
  }, [workspaceId]);

  const loadMcpInfo = useCallback(async () => {
    if (!workspaceId) {
      setMcpInfo(null);
      return;
    }
    setLoadingMcpInfo(true);
    setError(null);
    try {
      const info = await apiFetch<MCPInfoResponse>(
        `/api/v1/workspaces/${workspaceId}/mcp/info`,
      );
      setMcpInfo(info);
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal memuat informasi koneksi MCP'));
    } finally {
      setLoadingMcpInfo(false);
    }
  }, [workspaceId]);

  useEffect(() => {
    if (workspaceId) {
      void loadMembers();
      void loadPats();
      void loadMcpInfo();
    }
  }, [workspaceId, loadMembers, loadPats, loadMcpInfo]);

  const createWorkspace = useCallback(async (input: WorkspaceFormInput): Promise<Workspace> => {
    return apiFetch<Workspace>('/api/v1/workspaces', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  }, []);

  const updateWorkspace = useCallback(
    async (id: string, input: Partial<WorkspaceFormInput>): Promise<Workspace> => {
      return apiFetch<Workspace>(`/api/v1/workspaces/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(input),
      });
    },
    [],
  );

  const deleteWorkspace = useCallback(async (id: string, confirmSlug: string): Promise<void> => {
    await apiFetch<void>(`/api/v1/workspaces/${id}`, {
      method: 'DELETE',
      body: JSON.stringify({ confirm_slug: confirmSlug }),
    });
  }, []);

  const addMember = useCallback(
    async (email: string, role: WorkspaceRole): Promise<WorkspaceMember> => {
      if (!workspaceId) {
        throw new Error('Workspace belum dipilih');
      }
      const created = await apiFetch<WorkspaceMember>(
        `/api/v1/workspaces/${workspaceId}/members`,
        {
          method: 'POST',
          body: JSON.stringify({ email, role }),
        },
      );
      await loadMembers();
      return created;
    },
    [workspaceId, loadMembers],
  );

  const updateMemberRole = useCallback(
    async (memberId: string, role: WorkspaceRole): Promise<WorkspaceMember> => {
      if (!workspaceId) {
        throw new Error('Workspace belum dipilih');
      }
      const updated = await apiFetch<WorkspaceMember>(
        `/api/v1/workspaces/${workspaceId}/members/${memberId}`,
        {
          method: 'PATCH',
          body: JSON.stringify({ role }),
        },
      );
      setMembers((prev) =>
        prev.map((m) => (m.user_id === memberId ? updated : m)),
      );
      return updated;
    },
    [workspaceId],
  );

  const removeMember = useCallback(
    async (memberId: string): Promise<void> => {
      if (!workspaceId) {
        throw new Error('Workspace belum dipilih');
      }
      await apiFetch<void>(`/api/v1/workspaces/${workspaceId}/members/${memberId}`, {
        method: 'DELETE',
      });
      setMembers((prev) => prev.filter((m) => m.user_id !== memberId));
    },
    [workspaceId],
  );

  const createPAT = useCallback(
    async (input: CreatePATInput): Promise<PATItem> => {
      const created = await apiFetch<PATItem>('/api/v1/auth/pat', {
        method: 'POST',
        body: JSON.stringify(input),
      });
      setPats((prev) => [created, ...prev]);
      return created;
    },
    [],
  );

  const deletePAT = useCallback(async (patId: string): Promise<void> => {
    await apiFetch<void>(`/api/v1/auth/pat/${patId}`, {
      method: 'DELETE',
    });
    setPats((prev) => prev.filter((p) => p.id !== patId));
  }, []);

  const testMcpConnection = useCallback(
    async (pat?: string): Promise<TestMCPResponse> => {
      if (!workspaceId) {
        throw new Error('Workspace belum dipilih');
      }
      setTestingMcp(true);
      try {
        return await apiFetch<TestMCPResponse>(
          `/api/v1/workspaces/${workspaceId}/mcp/test`,
          {
            method: 'POST',
            body: JSON.stringify(pat?.trim() ? { pat: pat.trim() } : {}),
          },
        );
      } finally {
        setTestingMcp(false);
      }
    },
    [workspaceId],
  );

  const toggleMcpEnabled = useCallback(
    async (enabled: boolean): Promise<Workspace> => {
      if (!workspaceId) {
        throw new Error('Workspace belum dipilih');
      }
      setTogglingMcp(true);
      try {
        const updated = await updateWorkspace(workspaceId, { mcp_enabled: enabled });
        setMcpInfo((prev) =>
          prev
            ? {
                ...prev,
                workspace_enabled: updated.mcp_enabled ?? enabled,
                enabled: (prev.server_enabled ?? true) && (updated.mcp_enabled ?? enabled),
              }
            : prev,
        );
        return updated;
      } finally {
        setTogglingMcp(false);
      }
    },
    [workspaceId, updateWorkspace],
  );

  return {
    members,
    pats,
    mcpInfo,
    loadingMembers,
    loadingPats,
    loadingMcpInfo,
    testingMcp,
    togglingMcp,
    error,
    loadMembers,
    loadPats,
    loadMcpInfo,
    createWorkspace,
    updateWorkspace,
    deleteWorkspace,
    addMember,
    updateMemberRole,
    removeMember,
    createPAT,
    deletePAT,
    testMcpConnection,
    toggleMcpEnabled,
  };
}
