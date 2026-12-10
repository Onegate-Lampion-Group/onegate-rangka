import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  Check,
  Columns3,
  Pencil,
  Plus,
  Settings2,
  Trash2,
  X,
} from 'lucide-react';
import { ApiError } from '../../../lib/api';
import type {
  Project,
  ProjectStatus,
  StatusCategory,
  StoryPointScale,
  WorkspaceRole,
} from '../../../types/global';
import { useProjectManagement } from '../Projects.hooks';

export interface ProjectSettingsViewProps {
  open: boolean;
  project: Project;
  userRole?: WorkspaceRole;
  onClose: () => void;
  onProjectUpdated: (project: Project) => void;
  onProjectDeleted: (projectId: string) => void;
  onStatusesChanged: () => void;
}

type ProjectTab = 'general' | 'statuses';

const CATEGORY_OPTIONS: { value: StatusCategory; label: string }[] = [
  { value: 'todo', label: 'Akan Dikerjakan (To Do)' },
  { value: 'in_progress', label: 'Sedang Dikerjakan (In Progress)' },
  { value: 'in_review', label: 'Peninjauan (In Review)' },
  { value: 'done', label: 'Selesai (Done)' },
  { value: 'canceled', label: 'Dibatalkan (Canceled)' },
];

const CATEGORY_BADGES: Record<StatusCategory, string> = {
  todo: 'To Do',
  in_progress: 'In Progress',
  in_review: 'In Review',
  done: 'Done',
  canceled: 'Canceled',
};

function getErrorMsg(err: unknown, fallback: string): string {
  return err instanceof ApiError ? err.message : fallback;
}

export function ProjectSettingsView({
  open,
  project,
  userRole,
  onClose,
  onProjectUpdated,
  onProjectDeleted,
  onStatusesChanged,
}: ProjectSettingsViewProps) {
  const [activeTab, setActiveTab] = useState<ProjectTab>('general');
  const {
    statuses,
    loadingStatuses,
    updateProject,
    deleteProject,
    createStatus,
    updateStatus,
    reorderStatuses,
    deleteStatus,
  } = useProjectManagement(open ? project.id : undefined);

  // Tab Umum
  const [name, setName] = useState(project.name);
  const [scale, setScale] = useState<StoryPointScale>(project.story_point_scale);
  const [savingGeneral, setSavingGeneral] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [deletingProject, setDeletingProject] = useState(false);

  // Tab Status - Create
  const [newName, setNewName] = useState('');
  const [newCategory, setNewCategory] = useState<StatusCategory>('in_progress');
  const [newColor, setNewColor] = useState('#3b82f6');
  const [addingStatus, setAddingStatus] = useState(false);

  // Tab Status - Inline Edit
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editName, setEditName] = useState('');
  const [editCategory, setEditCategory] = useState<StatusCategory>('todo');
  const [editColor, setEditColor] = useState('#64748b');

  // Feedback
  const [feedback, setFeedback] = useState<{ type: 'success' | 'error'; message: string } | null>(
    null,
  );

  useEffect(() => {
    setName(project.name);
    setScale(project.story_point_scale);
    setConfirmDelete(false);
    setEditingId(null);
    setFeedback(null);
  }, [project]);

  if (!open) return null;

  const canManage = userRole === 'owner' || userRole === 'admin';

  const handleSaveGeneral = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    setSavingGeneral(true);
    setFeedback(null);
    try {
      const updated = await updateProject(project.id, {
        name: name.trim(),
        story_point_scale: scale,
      });
      onProjectUpdated(updated);
      setFeedback({ type: 'success', message: 'Pengaturan proyek berhasil disimpan.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal memperbarui proyek.') });
    } finally {
      setSavingGeneral(false);
    }
  };

  const handleDeleteProject = async () => {
    setDeletingProject(true);
    setFeedback(null);
    try {
      await deleteProject(project.id);
      onProjectDeleted(project.id);
      onClose();
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menghapus proyek.') });
    } finally {
      setDeletingProject(false);
    }
  };

  const handleAddStatus = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newName.trim()) return;
    setAddingStatus(true);
    setFeedback(null);
    try {
      await createStatus({
        name: newName.trim(),
        category: newCategory,
        color: newColor,
      });
      setNewName('');
      onStatusesChanged();
      setFeedback({ type: 'success', message: 'Status Kanban baru berhasil ditambahkan.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menambahkan status.') });
    } finally {
      setAddingStatus(false);
    }
  };

  const startEditStatus = (st: ProjectStatus) => {
    setEditingId(st.id);
    setEditName(st.name);
    setEditCategory(st.category);
    setEditColor(st.color);
    setFeedback(null);
  };

  const handleSaveEditStatus = async (statusId: string) => {
    if (!editName.trim()) return;
    setFeedback(null);
    try {
      await updateStatus(statusId, {
        name: editName.trim(),
        category: editCategory,
        color: editColor,
      });
      setEditingId(null);
      onStatusesChanged();
      setFeedback({ type: 'success', message: 'Status berhasil diperbarui.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal memperbarui status.') });
    }
  };

  const handleMoveStatus = async (index: number, direction: -1 | 1) => {
    const targetIdx = index + direction;
    if (targetIdx < 0 || targetIdx >= statuses.length) return;
    const next = [...statuses];
    const [moved] = next.splice(index, 1);
    next.splice(targetIdx, 0, moved);
    setFeedback(null);
    try {
      await reorderStatuses(next.map((s) => s.id));
      onStatusesChanged();
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal mengubah urutan status.') });
    }
  };

  const handleDeleteStatus = async (statusId: string) => {
    setFeedback(null);
    try {
      await deleteStatus(statusId);
      onStatusesChanged();
      setFeedback({ type: 'success', message: 'Status berhasil dihapus.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menghapus status.') });
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="project-settings-title"
        className="flex max-h-[90vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xl dark:border-slate-700 dark:bg-slate-900"
      >
        {/* Header */}
        <div className="flex items-center justify-between border-b border-slate-200 px-6 py-4">
          <div>
            <h2 id="project-settings-title" className="text-base font-bold text-slate-900">
              Pengaturan Proyek — {project.key} ({project.name})
            </h2>
            <p className="text-xs text-slate-500">
              Kelola informasi proyek, skala estimasi, dan kolom papan Kanban.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup"
            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Tabs */}
        <div className="flex gap-1 border-b border-slate-200 bg-slate-50 px-6 py-2">
          <button
            type="button"
            onClick={() => {
              setActiveTab('general');
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === 'general'
                ? 'bg-white text-blue-700 shadow-xs dark:bg-slate-800 dark:text-blue-400'
                : 'text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Settings2 className="h-3.5 w-3.5" />
            Umum
          </button>
          <button
            type="button"
            onClick={() => {
              setActiveTab('statuses');
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === 'statuses'
                ? 'bg-white text-blue-700 shadow-xs dark:bg-slate-800 dark:text-blue-400'
                : 'text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Columns3 className="h-3.5 w-3.5" />
            Status & Kolom Kanban
          </button>
        </div>

        {/* Content */}
        <div className="flex-1 overflow-y-auto p-6">
          {feedback && (
            <div
              className={`mb-4 rounded-lg border px-3 py-2 text-xs ${
                feedback.type === 'success'
                  ? 'border-emerald-200 bg-emerald-50 text-emerald-800 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-300'
                  : 'border-red-200 bg-red-50 text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-300'
              }`}
            >
              {feedback.message}
            </div>
          )}

          {activeTab === 'general' && (
            <div className="space-y-6">
              <form onSubmit={(e) => void handleSaveGeneral(e)} className="space-y-4">
                <div>
                  <label className="mb-1 block text-xs font-semibold text-slate-700">
                    Kode Key Proyek
                  </label>
                  <input
                    type="text"
                    disabled
                    value={project.key}
                    className="w-full rounded-lg border border-slate-200 bg-slate-100 px-3 py-2 font-mono text-sm text-slate-500"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold text-slate-700">
                    Nama Proyek
                  </label>
                  <input
                    type="text"
                    required
                    disabled={!canManage}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:opacity-60"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold text-slate-700">
                    Skala Story Point
                  </label>
                  <select
                    disabled={!canManage}
                    value={scale}
                    onChange={(e) => setScale(e.target.value as StoryPointScale)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:opacity-60"
                  >
                    <option value="fibonacci">Fibonacci (1, 2, 3, 5, 8, 13)</option>
                    <option value="tshirt">T-Shirt (XS, S, M, L, XL)</option>
                    <option value="linear">Linear (1, 2, 3, 4, 5)</option>
                  </select>
                </div>
                {canManage && (
                  <div className="flex justify-end">
                    <button
                      type="submit"
                      disabled={savingGeneral}
                      className="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-60"
                    >
                      {savingGeneral ? 'Menyimpan...' : 'Simpan Perubahan'}
                    </button>
                  </div>
                )}
              </form>

              {canManage && (
                <div className="rounded-xl border border-red-200 bg-red-50/70 p-4 dark:border-red-900/60 dark:bg-red-950/30">
                  <div className="flex items-start gap-2.5">
                    <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-red-600 dark:text-red-400" />
                    <div className="flex-1">
                      <h3 className="text-xs font-bold uppercase tracking-wide text-red-800 dark:text-red-300">
                        Zona Bahaya
                      </h3>
                      <p className="mt-1 text-xs text-red-700 dark:text-red-300">
                        Menghapus proyek akan menyembunyikan seluruh tugas dan sprint di dalamnya.
                      </p>
                      <div className="mt-3 flex items-center gap-2">
                        {!confirmDelete ? (
                          <button
                            type="button"
                            onClick={() => setConfirmDelete(true)}
                            className="inline-flex items-center gap-1.5 rounded-lg border border-red-300 bg-white px-3.5 py-1.5 text-xs font-semibold text-red-600 hover:bg-red-50 dark:border-red-800 dark:bg-slate-900 dark:text-red-400"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                            Hapus Proyek
                          </button>
                        ) : (
                          <>
                            <button
                              type="button"
                              disabled={deletingProject}
                              onClick={() => void handleDeleteProject()}
                              className="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-60"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              {deletingProject ? 'Menghapus...' : 'Ya, Hapus Proyek Ini'}
                            </button>
                            <button
                              type="button"
                              disabled={deletingProject}
                              onClick={() => setConfirmDelete(false)}
                              className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-100 dark:bg-slate-800"
                            >
                              Batal
                            </button>
                          </>
                        )}
                      </div>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}

          {activeTab === 'statuses' && (
            <div className="space-y-5">
              {canManage && (
                <form
                  onSubmit={(e) => void handleAddStatus(e)}
                  className="flex flex-wrap items-end gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5"
                >
                  <div className="min-w-[160px] flex-1">
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Nama Status Baru
                    </label>
                    <input
                      type="text"
                      required
                      value={newName}
                      onChange={(e) => setNewName(e.target.value)}
                      placeholder="Contoh: QA Testing"
                      className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Kategori
                    </label>
                    <select
                      value={newCategory}
                      onChange={(e) => setNewCategory(e.target.value as StatusCategory)}
                      className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                    >
                      {CATEGORY_OPTIONS.map((opt) => (
                        <option key={opt.value} value={opt.value}>
                          {opt.label}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Warna
                    </label>
                    <input
                      type="color"
                      value={newColor}
                      onChange={(e) => setNewColor(e.target.value)}
                      className="h-8 w-12 cursor-pointer rounded border border-slate-300 bg-white p-0.5"
                    />
                  </div>
                  <button
                    type="submit"
                    disabled={addingStatus}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-60"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {addingStatus ? 'Menambah...' : 'Tambah Status'}
                  </button>
                </form>
              )}

              <div className="divide-y divide-slate-200 rounded-xl border border-slate-200">
                {loadingStatuses ? (
                  <div className="px-4 py-6 text-center text-xs text-slate-500">
                    Memuat daftar status...
                  </div>
                ) : statuses.length === 0 ? (
                  <div className="px-4 py-6 text-center text-xs text-slate-500">
                    Belum ada status Kanban.
                  </div>
                ) : (
                  statuses.map((st, index) => {
                    const isEditing = editingId === st.id;
                    return (
                      <div
                        key={st.id}
                        className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-xs"
                      >
                        {isEditing ? (
                          <div className="flex flex-1 flex-wrap items-center gap-2">
                            <input
                              type="color"
                              value={editColor}
                              onChange={(e) => setEditColor(e.target.value)}
                              className="h-7 w-10 cursor-pointer rounded border border-slate-300 bg-white p-0.5"
                            />
                            <input
                              type="text"
                              value={editName}
                              onChange={(e) => setEditName(e.target.value)}
                              className="min-w-[140px] flex-1 rounded border border-slate-300 px-2.5 py-1 text-xs"
                            />
                            <select
                              value={editCategory}
                              onChange={(e) => setEditCategory(e.target.value as StatusCategory)}
                              className="rounded border border-slate-300 px-2 py-1 text-xs"
                            >
                              {CATEGORY_OPTIONS.map((opt) => (
                                <option key={opt.value} value={opt.value}>
                                  {opt.label}
                                </option>
                              ))}
                            </select>
                            <button
                              type="button"
                              onClick={() => void handleSaveEditStatus(st.id)}
                              className="inline-flex items-center gap-1 rounded bg-emerald-600 px-2.5 py-1 font-semibold text-white hover:bg-emerald-700"
                            >
                              <Check className="h-3.5 w-3.5" />
                              Simpan
                            </button>
                            <button
                              type="button"
                              onClick={() => setEditingId(null)}
                              className="rounded border border-slate-200 px-2.5 py-1 text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800"
                            >
                              Batal
                            </button>
                          </div>
                        ) : (
                          <>
                            <div className="flex items-center gap-2.5">
                              <span
                                className="h-3 w-3 shrink-0 rounded-full"
                                style={{ backgroundColor: st.color }}
                              />
                              <span className="font-semibold text-slate-900">{st.name}</span>
                              <span className="rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600">
                                {CATEGORY_BADGES[st.category]}
                              </span>
                            </div>

                            {canManage && (
                              <div className="flex items-center gap-1">
                                <button
                                  type="button"
                                  disabled={index === 0}
                                  onClick={() => void handleMoveStatus(index, -1)}
                                  title="Naikkan urutan"
                                  aria-label={`Naikkan ${st.name}`}
                                  className="rounded p-1 text-slate-500 hover:bg-slate-100 disabled:opacity-30 dark:hover:bg-slate-800"
                                >
                                  <ArrowUp className="h-3.5 w-3.5" />
                                </button>
                                <button
                                  type="button"
                                  disabled={index === statuses.length - 1}
                                  onClick={() => void handleMoveStatus(index, 1)}
                                  title="Turunkan urutan"
                                  aria-label={`Turunkan ${st.name}`}
                                  className="rounded p-1 text-slate-500 hover:bg-slate-100 disabled:opacity-30 dark:hover:bg-slate-800"
                                >
                                  <ArrowDown className="h-3.5 w-3.5" />
                                </button>
                                <button
                                  type="button"
                                  onClick={() => startEditStatus(st)}
                                  title="Ubah status"
                                  aria-label={`Ubah ${st.name}`}
                                  className="rounded p-1 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
                                >
                                  <Pencil className="h-3.5 w-3.5" />
                                </button>
                                <button
                                  type="button"
                                  onClick={() => void handleDeleteStatus(st.id)}
                                  title="Hapus status"
                                  aria-label={`Hapus ${st.name}`}
                                  className="rounded p-1 text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-950/40"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                </button>
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    );
                  })
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
