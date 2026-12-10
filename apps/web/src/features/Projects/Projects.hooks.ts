import { useCallback, useEffect, useState } from 'react';
import { ApiError, apiFetch } from '../../lib/api';
import type { Project, ProjectStatus } from '../../types/global';
import type {
  ProjectFormInput,
  ProjectStatusFormInput,
  ProjectUpdateInput,
} from './Projects.types';

function extractErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return err.message;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}

export function useProjectManagement(projectId?: string) {
  const [statuses, setStatuses] = useState<ProjectStatus[]>([]);
  const [loadingStatuses, setLoadingStatuses] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const loadStatuses = useCallback(async () => {
    if (!projectId) {
      setStatuses([]);
      return;
    }
    setLoadingStatuses(true);
    setError(null);
    try {
      const list = await apiFetch<ProjectStatus[]>(
        `/api/v1/projects/${projectId}/statuses`,
      );
      setStatuses(list);
    } catch (err) {
      setError(extractErrorMessage(err, 'Gagal memuat status proyek'));
    } finally {
      setLoadingStatuses(false);
    }
  }, [projectId]);

  useEffect(() => {
    if (projectId) {
      void loadStatuses();
    }
  }, [projectId, loadStatuses]);

  const createProject = useCallback(
    async (workspaceId: string, input: ProjectFormInput): Promise<Project> => {
      return apiFetch<Project>(`/api/v1/workspaces/${workspaceId}/projects`, {
        method: 'POST',
        body: JSON.stringify(input),
      });
    },
    [],
  );

  const updateProject = useCallback(
    async (id: string, input: ProjectUpdateInput): Promise<Project> => {
      return apiFetch<Project>(`/api/v1/projects/${id}`, {
        method: 'PATCH',
        body: JSON.stringify(input),
      });
    },
    [],
  );

  const deleteProject = useCallback(async (id: string): Promise<void> => {
    await apiFetch<void>(`/api/v1/projects/${id}`, {
      method: 'DELETE',
    });
  }, []);

  const createStatus = useCallback(
    async (input: ProjectStatusFormInput): Promise<ProjectStatus> => {
      if (!projectId) {
        throw new Error('Proyek belum dipilih');
      }
      const created = await apiFetch<ProjectStatus>(
        `/api/v1/projects/${projectId}/statuses`,
        {
          method: 'POST',
          body: JSON.stringify(input),
        },
      );
      setStatuses((prev) => [...prev, created].sort((a, b) => a.position - b.position));
      return created;
    },
    [projectId],
  );

  const updateStatus = useCallback(
    async (
      statusId: string,
      input: Partial<ProjectStatusFormInput>,
    ): Promise<ProjectStatus> => {
      if (!projectId) {
        throw new Error('Proyek belum dipilih');
      }
      const updated = await apiFetch<ProjectStatus>(
        `/api/v1/projects/${projectId}/statuses/${statusId}`,
        {
          method: 'PATCH',
          body: JSON.stringify(input),
        },
      );
      setStatuses((prev) =>
        prev
          .map((st) => (st.id === statusId ? updated : st))
          .sort((a, b) => a.position - b.position),
      );
      return updated;
    },
    [projectId],
  );

  const reorderStatuses = useCallback(
    async (statusIds: string[]): Promise<ProjectStatus[]> => {
      if (!projectId) {
        throw new Error('Proyek belum dipilih');
      }
      const list = await apiFetch<ProjectStatus[]>(
        `/api/v1/projects/${projectId}/statuses/reorder`,
        {
          method: 'PATCH',
          body: JSON.stringify({ status_ids: statusIds }),
        },
      );
      setStatuses(list);
      return list;
    },
    [projectId],
  );

  const deleteStatus = useCallback(
    async (statusId: string): Promise<void> => {
      if (!projectId) {
        throw new Error('Proyek belum dipilih');
      }
      await apiFetch<void>(
        `/api/v1/projects/${projectId}/statuses/${statusId}`,
        { method: 'DELETE' },
      );
      setStatuses((prev) => prev.filter((st) => st.id !== statusId));
    },
    [projectId],
  );

  return {
    statuses,
    loadingStatuses,
    error,
    loadStatuses,
    createProject,
    updateProject,
    deleteProject,
    createStatus,
    updateStatus,
    reorderStatuses,
    deleteStatus,
  };
}
