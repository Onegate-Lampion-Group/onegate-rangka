import { useCallback, useEffect, useState } from 'react';
import { BookOpen, Kanban, LogOut, Moon, Search, Settings, Sun, Timer } from 'lucide-react';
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
    if (!selectedWs) return;
    void apiFetch<Project[]>(`/api/v1/workspaces/${selectedWs.id}/projects`).then((list) => {
      setProjects(list);
      setSelectedProject(list[0] ?? null);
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
          <div className="flex items-center gap-3">
            <span className="text-lg font-extrabold tracking-tight text-slate-900">Rangka</span>

            <select
              value={selectedWs?.id ?? ''}
              onChange={(e) => {
                const found = workspaces.find((w) => w.id === e.target.value) ?? null;
                setSelectedWs(found);
              }}
              className="rounded-lg border border-slate-300 bg-slate-50 px-2.5 py-1.5 text-xs font-medium"
            >
              {workspaces.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </select>

            <select
              value={selectedProject?.id ?? ''}
              onChange={(e) => {
                const found = projects.find((p) => p.id === e.target.value) ?? null;
                setSelectedProject(found);
              }}
              className="rounded-lg border border-slate-300 bg-slate-50 px-2.5 py-1.5 text-xs font-medium"
            >
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.key} — {p.name}
                </option>
              ))}
            </select>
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
            Tidak ada workspace atau proyek yang tersedia.
          </div>
        )}
      </main>

      {selectedWs && (
        <QuickSearchModal
          workspaceId={selectedWs.id}
          open={searchOpen}
          onClose={() => setSearchOpen(false)}
          onNavigate={(kind) => setActiveTab(kind === 'doc' ? 'docs' : 'tasks')}
        />
      )}
    </div>
  );
}

export default App;
