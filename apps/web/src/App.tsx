import { useCallback, useEffect, useState } from 'react';
import {
  BookOpen,
  Kanban,
  LogOut,
  Moon,
  Plus,
  Search,
  Settings,
  SlidersHorizontal,
  Sun,
  Timer,
} from 'lucide-react';
import { apiFetch } from './lib/api';
import { useTheme } from './lib/theme';
import { connectWorkspaceWS } from './lib/ws';
import type { Project, User, Workspace } from './types/global';
import { AuthView } from './features/Auth/AuthView';
import { DocsWorkspace } from './features/Docs/DocsWorkspace';
import { KanbanBoard } from './features/Tasks/KanbanBoard';
import { SprintPanel } from './features/Sprints/SprintPanel';
import { IntegrationSettings } from './features/Integrations/IntegrationSettings';
import { QuickSearchModal } from './features/Search/QuickSearchModal';
import { NotificationBell } from './features/Notifications/NotificationBell';
import { CreateWorkspaceModal } from './features/Workspaces/components/CreateWorkspaceModal';
import { WorkspaceSettingsView } from './features/Workspaces/components/WorkspaceSettingsView';
import { CreateProjectModal } from './features/Projects/components/CreateProjectModal';
import { ProjectSettingsView } from './features/Projects/components/ProjectSettingsView';
import type { WorkspaceFormInput } from './features/Workspaces/Workspaces.types';
import type { ProjectFormInput } from './features/Projects/Projects.types';

type NavTab = 'docs' | 'tasks' | 'sprints' | 'integrations';

export function App() {
  const { theme, toggleTheme } = useTheme();
  const [user, setUser] = useState<User | null>(null);
  const [checkingAuth, setCheckingAuth] = useState(true);
  const [workspaces, setWorkspaces] = useState<Workspace[]>([]);
  const [selectedWs, setSelectedWs] = useState<Workspace | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [selectedProject, setSelectedProject] = useState<Project | null>(null);
  const [activeTab, setActiveTab] = useState<NavTab>('tasks');
  const [searchOpen, setSearchOpen] = useState(false);
  const [notifSignal, setNotifSignal] = useState(0);
  const [statusRefreshSignal, setStatusRefreshSignal] = useState(0);
  const [createWsOpen, setCreateWsOpen] = useState(false);
  const [wsSettingsOpen, setWsSettingsOpen] = useState(false);
  const [createProjOpen, setCreateProjOpen] = useState(false);
  const [projSettingsOpen, setProjSettingsOpen] = useState(false);
  const [pendingDocLink, setPendingDocLink] = useState<{
    docId: string;
    blockId: string;
    blockText: string;
  } | null>(null);

  useEffect(() => {
    apiFetch<User>('/api/v1/auth/me')
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => setCheckingAuth(false));
  }, []);

  const loadWorkspaces = useCallback(async () => {
    const wsList = await apiFetch<Workspace[]>('/api/v1/workspaces');
    setWorkspaces(wsList);
    if (wsList.length > 0) {
      setSelectedWs((prev) => prev ?? wsList[0]);
    }
  }, []);

  useEffect(() => {
    if (user) {
      void loadWorkspaces();
    }
  }, [user, loadWorkspaces]);

  useEffect(() => {
    if (!selectedWs) {
      setProjects([]);
      setSelectedProject(null);
      return;
    }
    void apiFetch<Project[]>(`/api/v1/workspaces/${selectedWs.id}/projects`).then((list) => {
      setProjects(list);
      setSelectedProject((prev) =>
        prev && list.some((p) => p.id === prev.id) ? prev : (list[0] ?? null),
      );
    });
  }, [selectedWs]);

  // Real-time WebSocket subscription
  useEffect(() => {
    if (!selectedWs) return;
    return connectWorkspaceWS(selectedWs.id, (ev) => {
      if (ev.type === 'notification.created') {
        setNotifSignal((n) => n + 1);
      }
    });
  }, [selectedWs]);

  // Cmd+K / Ctrl+K shortcut for Quick Search
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setSearchOpen((v) => !v);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const handleCreateWorkspace = async (input: WorkspaceFormInput): Promise<Workspace> => {
    return apiFetch<Workspace>('/api/v1/workspaces', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  };

  const handleCreateProject = async (
    workspaceId: string,
    input: ProjectFormInput,
  ): Promise<Project> => {
    return apiFetch<Project>(`/api/v1/workspaces/${workspaceId}/projects`, {
      method: 'POST',
      body: JSON.stringify(input),
    });
  };

  const handleLogout = async () => {
    await apiFetch('/api/v1/auth/logout', { method: 'POST' });
    setUser(null);
    setWorkspaces([]);
    setSelectedWs(null);
    setProjects([]);
    setSelectedProject(null);
  };

  if (checkingAuth) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-slate-500">
        Memuat Rangka...
      </div>
    );
  }

  if (!user) {
    return (
      <div className="relative">
        <button
          type="button"
          onClick={toggleTheme}
          aria-label={theme === 'dark' ? 'Aktifkan mode siang' : 'Aktifkan mode malam'}
          title={theme === 'dark' ? 'Mode Siang' : 'Mode Malam'}
          className="fixed right-4 top-4 z-50 inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-100"
        >
          {theme === 'dark' ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4" />}
          <span>{theme === 'dark' ? 'Mode Siang' : 'Mode Malam'}</span>
        </button>
        <AuthView onAuthenticated={setUser} />
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-50">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="mr-1 text-lg font-extrabold tracking-tight text-slate-900">Rangka</span>

            <div className="flex items-center gap-1">
              <select
                aria-label="Pilih Workspace"
                value={selectedWs?.id ?? ''}
                onChange={(e) => {
                  const found = workspaces.find((w) => w.id === e.target.value) ?? null;
                  setSelectedWs(found);
                }}
                className="rounded-lg border border-slate-300 bg-slate-50 px-2.5 py-1.5 text-xs font-medium"
              >
                {workspaces.length === 0 && <option value="">Belum ada workspace</option>}
                {workspaces.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </select>
              <button
                type="button"
                onClick={() => setCreateWsOpen(true)}
                title="Buat Workspace Baru"
                aria-label="Buat Workspace Baru"
                className="rounded-lg border border-slate-200 bg-slate-50 p-1.5 text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800"
              >
                <Plus className="h-3.5 w-3.5" />
              </button>
              {selectedWs && (
                <button
                  type="button"
                  onClick={() => setWsSettingsOpen(true)}
                  title="Kelola Workspace"
                  aria-label="Kelola Workspace"
                  className="rounded-lg border border-slate-200 bg-slate-50 p-1.5 text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  <SlidersHorizontal className="h-3.5 w-3.5" />
                </button>
              )}
            </div>

            {selectedWs && (
              <div className="flex items-center gap-1">
                <select
                  aria-label="Pilih Proyek"
                  value={selectedProject?.id ?? ''}
                  onChange={(e) => {
                    const found = projects.find((p) => p.id === e.target.value) ?? null;
                    setSelectedProject(found);
                  }}
                  className="rounded-lg border border-slate-300 bg-slate-50 px-2.5 py-1.5 text-xs font-medium"
                >
                  {projects.length === 0 && <option value="">Belum ada proyek</option>}
                  {projects.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.key} — {p.name}
                    </option>
                  ))}
                </select>
                {(selectedWs.role === 'owner' || selectedWs.role === 'admin') && (
                  <button
                    type="button"
                    onClick={() => setCreateProjOpen(true)}
                    title="Buat Proyek Baru"
                    aria-label="Buat Proyek Baru"
                    className="rounded-lg border border-slate-200 bg-slate-50 p-1.5 text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800"
                  >
                    <Plus className="h-3.5 w-3.5" />
                  </button>
                )}
                {selectedProject && (
                  <button
                    type="button"
                    onClick={() => setProjSettingsOpen(true)}
                    title="Kelola Proyek"
                    aria-label="Kelola Proyek"
                    className="rounded-lg border border-slate-200 bg-slate-50 p-1.5 text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800"
                  >
                    <SlidersHorizontal className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            )}
          </div>

          <nav className="flex items-center gap-1">
            <button
              type="button"
              onClick={() => setActiveTab('docs')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
                activeTab === 'docs'
                  ? 'bg-blue-50 text-blue-700'
                  : 'text-slate-600 hover:bg-slate-100'
              }`}
            >
              <BookOpen className="h-3.5 w-3.5" />
              Dokumentasi
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('tasks')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
                activeTab === 'tasks'
                  ? 'bg-blue-50 text-blue-700'
                  : 'text-slate-600 hover:bg-slate-100'
              }`}
            >
              <Kanban className="h-3.5 w-3.5" />
              Papan Tugas
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('sprints')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
                activeTab === 'sprints'
                  ? 'bg-blue-50 text-blue-700'
                  : 'text-slate-600 hover:bg-slate-100'
              }`}
            >
              <Timer className="h-3.5 w-3.5" />
              Sprint
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('integrations')}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
                activeTab === 'integrations'
                  ? 'bg-blue-50 text-blue-700'
                  : 'text-slate-600 hover:bg-slate-100'
              }`}
            >
              <Settings className="h-3.5 w-3.5" />
              Integrasi
            </button>
          </nav>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setSearchOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs text-slate-600 hover:bg-slate-100"
            >
              <Search className="h-3.5 w-3.5" />
              <span>Cari (Ctrl+K)</span>
            </button>
            <NotificationBell refreshSignal={notifSignal} />
            <button
              type="button"
              onClick={toggleTheme}
              aria-label={theme === 'dark' ? 'Aktifkan mode siang' : 'Aktifkan mode malam'}
              title={theme === 'dark' ? 'Mode Siang' : 'Mode Malam'}
              className="rounded-lg border border-slate-200 bg-slate-50 p-1.5 text-slate-700 hover:bg-slate-100"
            >
              {theme === 'dark' ? <Sun className="h-4 w-4 text-amber-400" /> : <Moon className="h-4 w-4" />}
            </button>
            <span className="text-xs font-medium text-slate-700">{user.name}</span>
            <button
              type="button"
              onClick={() => void handleLogout()}
              className="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100"
              title="Keluar"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-4 py-6">
        {selectedWs && selectedProject ? (
          <>
            {activeTab === 'docs' && (
              <DocsWorkspace
                workspaceId={selectedWs.id}
                projectId={selectedProject.id}
                onConvertBlockToTask={(docId, blockId, blockText) => {
                  setPendingDocLink({ docId, blockId, blockText });
                  setActiveTab('tasks');
                }}
              />
            )}
            {activeTab === 'tasks' && (
              <KanbanBoard
                project={selectedProject}
                statusRefreshSignal={statusRefreshSignal}
                pendingDocLink={pendingDocLink}
                onClearPendingDocLink={() => setPendingDocLink(null)}
              />
            )}
            {activeTab === 'sprints' && <SprintPanel projectId={selectedProject.id} />}
            {activeTab === 'integrations' && (
              <IntegrationSettings projectId={selectedProject.id} />
            )}
          </>
        ) : (
          <div className="rounded-xl border border-dashed border-slate-300 bg-white p-12 text-center text-sm text-slate-500">
            <p>
              {!selectedWs
                ? 'Anda belum memiliki workspace. Buat workspace baru untuk memulai.'
                : 'Workspace ini belum memiliki proyek. Buat proyek baru untuk mulai mengelola tugas.'}
            </p>
            <div className="mt-4 flex justify-center gap-2">
              {!selectedWs ? (
                <button
                  type="button"
                  onClick={() => setCreateWsOpen(true)}
                  className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700"
                >
                  <Plus className="h-3.5 w-3.5" />
                  Buat Workspace
                </button>
              ) : (
                (selectedWs.role === 'owner' || selectedWs.role === 'admin') && (
                  <button
                    type="button"
                    onClick={() => setCreateProjOpen(true)}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    Buat Proyek
                  </button>
                )
              )}
            </div>
          </div>
        )}
      </main>

      <CreateWorkspaceModal
        open={createWsOpen}
        onClose={() => setCreateWsOpen(false)}
        onCreate={handleCreateWorkspace}
        onCreated={(ws) => {
          setWorkspaces((prev) => [...prev, ws]);
          setSelectedWs(ws);
        }}
      />

      {selectedWs && (
        <>
          <WorkspaceSettingsView
            open={wsSettingsOpen}
            workspace={selectedWs}
            currentUser={user}
            onClose={() => setWsSettingsOpen(false)}
            onWorkspaceUpdated={(updated) => {
              setWorkspaces((prev) =>
                prev.map((w) => (w.id === updated.id ? updated : w)),
              );
              setSelectedWs(updated);
            }}
            onWorkspaceDeleted={(deletedId) => {
              setWorkspaces((prev) => {
                const next = prev.filter((w) => w.id !== deletedId);
                setSelectedWs(next[0] ?? null);
                return next;
              });
            }}
          />

          <CreateProjectModal
            open={createProjOpen}
            workspaceId={selectedWs.id}
            onClose={() => setCreateProjOpen(false)}
            onCreate={handleCreateProject}
            onCreated={(proj) => {
              setProjects((prev) => [...prev, proj]);
              setSelectedProject(proj);
            }}
          />

          <QuickSearchModal
            workspaceId={selectedWs.id}
            open={searchOpen}
            onClose={() => setSearchOpen(false)}
            onNavigate={(kind) => setActiveTab(kind === 'doc' ? 'docs' : 'tasks')}
          />
        </>
      )}

      {selectedProject && (
        <ProjectSettingsView
          open={projSettingsOpen}
          project={selectedProject}
          userRole={selectedWs?.role}
          onClose={() => setProjSettingsOpen(false)}
          onProjectUpdated={(updated) => {
            setProjects((prev) =>
              prev.map((p) => (p.id === updated.id ? updated : p)),
            );
            setSelectedProject(updated);
          }}
          onProjectDeleted={(deletedId) => {
            setProjects((prev) => {
              const next = prev.filter((p) => p.id !== deletedId);
              setSelectedProject(next[0] ?? null);
              return next;
            });
          }}
          onStatusesChanged={() => setStatusRefreshSignal((n) => n + 1)}
        />
      )}
    </div>
  );
}

export default App;
