import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiFetch } from '../../lib/api';
import type { Workspace, WorkspaceRole } from '../../types/global';
import type {
  CreatePATInput,
  PATItem,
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
  const [loadingMembers, setLoadingMembers] = useState(false);
  const [loadingPats, setLoadingPats] = useState(false);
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

  useEffect(() => {
    if (workspaceId) {
      void loadMembers();
      void loadPats();
    }
  }, [workspaceId, loadMembers, loadPats]);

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

  return {
    members,
    pats,
    loadingMembers,
    loadingPats,
    error,
    loadMembers,
    loadPats,
    createWorkspace,
    updateWorkspace,
    deleteWorkspace,
    addMember,
    updateMemberRole,
    removeMember,
    createPAT,
    deletePAT,
  };
}
