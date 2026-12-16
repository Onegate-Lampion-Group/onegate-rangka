import { useEffect, useState } from 'react';
import {
  AlertTriangle,
  Bot,
  Check,
  Copy,
  KeyRound,
  Plus,
  Settings2,
  Sparkles,
  Trash2,
  UserPlus,
  Users,
  X,
} from 'lucide-react';
import { ApiError } from '../../../lib/api';
import type { User, Workspace, WorkspaceRole } from '../../../types/global';
import {
  AI_PAT_PRESETS,
  PAT_EXPIRY_OPTIONS,
  PAT_SCOPE_OPTIONS,
  computePATExpiryISO,
} from '../mcpConfig';
import { useWorkspaceManagement } from '../Workspaces.hooks';
import type { PATExpiryOption, PATItem } from '../Workspaces.types';
import { MCPConnectionTab } from './MCPConnectionTab';

export interface WorkspaceSettingsViewProps {
  open: boolean;
  workspace: Workspace;
  currentUser: User;
  onClose: () => void;
  onWorkspaceUpdated: (workspace: Workspace) => void;
  onWorkspaceDeleted: (workspaceId: string) => void;
}

type SettingsTab = 'general' | 'members' | 'pat' | 'mcp';

const ROLE_LABELS: Record<WorkspaceRole, string> = {
  owner: 'Owner',
  admin: 'Admin',
  member: 'Member',
  viewer: 'Viewer',
};

function getErrorMsg(err: unknown, fallback: string): string {
  return err instanceof ApiError ? err.message : fallback;
}

export function WorkspaceSettingsView({
  open,
  workspace,
  currentUser,
  onClose,
  onWorkspaceUpdated,
  onWorkspaceDeleted,
}: WorkspaceSettingsViewProps) {
  const [activeTab, setActiveTab] = useState<SettingsTab>('general');
  const {
    members,
    pats,
    mcpInfo,
    loadingMembers,
    loadingPats,
    loadingMcpInfo,
    testingMcp,
    togglingMcp,
    loadMcpInfo,
    updateWorkspace,
    deleteWorkspace,
    addMember,
    updateMemberRole,
    removeMember,
    createPAT,
    deletePAT,
    testMcpConnection,
    toggleMcpEnabled,
  } = useWorkspaceManagement(open ? workspace.id : undefined);

  // Tab Umum
  const [wsName, setWsName] = useState(workspace.name);
  const [wsSlug, setWsSlug] = useState(workspace.slug);
  const [confirmSlug, setConfirmSlug] = useState('');
  const [savingGeneral, setSavingGeneral] = useState(false);
  const [deletingWs, setDeletingWs] = useState(false);

  // Tab Anggota
  const [inviteEmail, setInviteEmail] = useState('');
  const [inviteRole, setInviteRole] = useState<WorkspaceRole>('member');
  const [addingMember, setAddingMember] = useState(false);

  // Tab PAT
  const [patName, setPatName] = useState('');
  const [patScopes, setPatScopes] = useState<string[]>(['docs:read', 'tasks:read']);
  const [patExpiry, setPatExpiry] = useState<PATExpiryOption>('90d');
  const [creatingPat, setCreatingPat] = useState(false);
  const [newPatToken, setNewPatToken] = useState<PATItem | null>(null);
  const [copiedToken, setCopiedToken] = useState(false);

  // Feedback
  const [feedback, setFeedback] = useState<{ type: 'success' | 'error'; message: string } | null>(
    null,
  );

  useEffect(() => {
    setWsName(workspace.name);
    setWsSlug(workspace.slug);
    setConfirmSlug('');
    setFeedback(null);
    setNewPatToken(null);
  }, [workspace]);

  if (!open) return null;

  const isOwner = workspace.role === 'owner';
  const canManage = workspace.role === 'owner' || workspace.role === 'admin';

  const handleSaveGeneral = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingGeneral(true);
    setFeedback(null);
    try {
      const updated = await updateWorkspace(workspace.id, {
        name: wsName.trim(),
        slug: wsSlug.trim().toLowerCase(),
      });
      onWorkspaceUpdated(updated);
      setFeedback({ type: 'success', message: 'Pengaturan workspace berhasil disimpan.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal memperbarui workspace.') });
    } finally {
      setSavingGeneral(false);
    }
  };

  const handleDeleteWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    if (confirmSlug.trim().toLowerCase() !== workspace.slug) {
      setFeedback({
        type: 'error',
        message: 'Konfirmasi slug tidak sesuai dengan slug workspace.',
      });
      return;
    }
    setDeletingWs(true);
    setFeedback(null);
    try {
      await deleteWorkspace(workspace.id, confirmSlug.trim().toLowerCase());
      onWorkspaceDeleted(workspace.id);
      onClose();
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menghapus workspace.') });
    } finally {
      setDeletingWs(false);
    }
  };

  const handleAddMember = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!inviteEmail.trim()) return;
    setAddingMember(true);
    setFeedback(null);
    try {
      await addMember(inviteEmail.trim(), inviteRole);
      setInviteEmail('');
      setFeedback({ type: 'success', message: 'Anggota berhasil ditambahkan.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menambahkan anggota.') });
    } finally {
      setAddingMember(false);
    }
  };

  const handleRoleChange = async (memberId: string, role: WorkspaceRole) => {
    setFeedback(null);
    try {
      await updateMemberRole(memberId, role);
      setFeedback({ type: 'success', message: 'Peran anggota berhasil diperbarui.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal mengubah peran anggota.') });
    }
  };

  const handleRemoveMember = async (memberId: string) => {
    setFeedback(null);
    try {
      await removeMember(memberId);
      setFeedback({ type: 'success', message: 'Anggota berhasil dihapus dari workspace.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal menghapus anggota.') });
    }
  };

  const toggleScope = (scope: string) => {
    setPatScopes((prev) =>
      prev.includes(scope) ? prev.filter((s) => s !== scope) : [...prev, scope],
    );
  };

  const handleCreatePAT = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!patName.trim()) return;
    setCreatingPat(true);
    setFeedback(null);
    try {
      const created = await createPAT({
        workspace_id: workspace.id,
        name: patName.trim(),
        scopes: patScopes.length > 0 ? patScopes : ['docs:read', 'tasks:read'],
        expires_at: computePATExpiryISO(patExpiry),
      });
      setPatName('');
      setNewPatToken(created);
      setCopiedToken(false);
      setFeedback({ type: 'success', message: 'Token akses baru berhasil dibuat.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal membuat token akses.') });
    } finally {
      setCreatingPat(false);
    }
  };

  const handleCopyToken = async (token: string) => {
    await navigator.clipboard.writeText(token);
    setCopiedToken(true);
    setTimeout(() => setCopiedToken(false), 2000);
  };

  const handleDeletePAT = async (patId: string) => {
    setFeedback(null);
    try {
      await deletePAT(patId);
      if (newPatToken?.id === patId) {
        setNewPatToken(null);
      }
      setFeedback({ type: 'success', message: 'Token akses berhasil dicabut.' });
    } catch (err) {
      setFeedback({ type: 'error', message: getErrorMsg(err, 'Gagal mencabut token akses.') });
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="ws-settings-title"
        className="flex max-h-[90vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl border border-slate-200 bg-white shadow-xl dark:border-slate-700 dark:bg-slate-900"
      >
        {/* Header */}
        <div className="flex items-center justify-between border-b border-slate-200 px-6 py-4">
          <div>
            <h2 id="ws-settings-title" className="text-base font-bold text-slate-900">
              Pengaturan Workspace — {workspace.name}
            </h2>
            <p className="text-xs text-slate-500">
              Peran Anda: <span className="font-semibold">{ROLE_LABELS[workspace.role ?? 'viewer']}</span>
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
              setActiveTab('members');
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === 'members'
                ? 'bg-white text-blue-700 shadow-xs dark:bg-slate-800 dark:text-blue-400'
                : 'text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Users className="h-3.5 w-3.5" />
            Anggota & Peran
          </button>
          <button
            type="button"
            onClick={() => {
              setActiveTab('pat');
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === 'pat'
                ? 'bg-white text-blue-700 shadow-xs dark:bg-slate-800 dark:text-blue-400'
                : 'text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <KeyRound className="h-3.5 w-3.5" />
            Token Akses (PAT)
          </button>
          <button
            type="button"
            onClick={() => {
              setActiveTab('mcp');
              setFeedback(null);
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              activeTab === 'mcp'
                ? 'bg-white text-blue-700 shadow-xs dark:bg-slate-800 dark:text-blue-400'
                : 'text-slate-600 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Bot className="h-3.5 w-3.5" />
            Koneksi AI (MCP)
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
                    Nama Workspace
                  </label>
                  <input
                    type="text"
                    required
                    disabled={!canManage}
                    value={wsName}
                    onChange={(e) => setWsName(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:opacity-60"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold text-slate-700">
                    Slug Workspace
                  </label>
                  <input
                    type="text"
                    required
                    disabled={!canManage}
                    value={wsSlug}
                    onChange={(e) => setWsSlug(e.target.value)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm disabled:opacity-60"
                  />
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

              {isOwner && (
                <div className="rounded-xl border border-red-200 bg-red-50/70 p-4 dark:border-red-900/60 dark:bg-red-950/30">
                  <div className="flex items-start gap-2.5">
                    <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-red-600 dark:text-red-400" />
                    <div className="flex-1">
                      <h3 className="text-xs font-bold uppercase tracking-wide text-red-800 dark:text-red-300">
                        Zona Bahaya
                      </h3>
                      <p className="mt-1 text-xs text-red-700 dark:text-red-300">
                        Menghapus workspace bersifat permanen bagi tim Anda. Ketik slug{' '}
                        <span className="font-mono font-bold">{workspace.slug}</span> untuk
                        konfirmasi.
                      </p>
                      <form
                        onSubmit={(e) => void handleDeleteWorkspace(e)}
                        className="mt-3 flex flex-wrap items-center gap-2"
                      >
                        <input
                          type="text"
                          value={confirmSlug}
                          onChange={(e) => setConfirmSlug(e.target.value)}
                          placeholder={`Ketik "${workspace.slug}"`}
                          className="min-w-[200px] flex-1 rounded-lg border border-red-300 bg-white px-3 py-1.5 font-mono text-xs"
                        />
                        <button
                          type="submit"
                          disabled={deletingWs || confirmSlug.trim().toLowerCase() !== workspace.slug}
                          className="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-50"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {deletingWs ? 'Menghapus...' : 'Hapus Workspace'}
                        </button>
                      </form>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}

          {activeTab === 'members' && (
            <div className="space-y-5">
              {canManage && (
                <form
                  onSubmit={(e) => void handleAddMember(e)}
                  className="flex flex-wrap items-end gap-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5"
                >
                  <div className="min-w-[200px] flex-1">
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Email Pengguna
                    </label>
                    <input
                      type="email"
                      required
                      value={inviteEmail}
                      onChange={(e) => setInviteEmail(e.target.value)}
                      placeholder="nama@perusahaan.com"
                      className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Peran
                    </label>
                    <select
                      value={inviteRole}
                      onChange={(e) => setInviteRole(e.target.value as WorkspaceRole)}
                      className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                    >
                      <option value="admin">Admin</option>
                      <option value="member">Member</option>
                      <option value="viewer">Viewer</option>
                    </select>
                  </div>
                  <button
                    type="submit"
                    disabled={addingMember}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-60"
                  >
                    <UserPlus className="h-3.5 w-3.5" />
                    {addingMember ? 'Menambah...' : 'Tambah Anggota'}
                  </button>
                </form>
              )}

              <div className="overflow-x-auto rounded-xl border border-slate-200">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 bg-slate-50 text-[11px] uppercase text-slate-500">
                    <tr>
                      <th className="px-4 py-2.5">Nama</th>
                      <th className="px-4 py-2.5">Email</th>
                      <th className="px-4 py-2.5">Peran</th>
                      <th className="px-4 py-2.5 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200">
                    {loadingMembers ? (
                      <tr>
                        <td colSpan={4} className="px-4 py-6 text-center text-slate-500">
                          Memuat daftar anggota...
                        </td>
                      </tr>
                    ) : members.length === 0 ? (
                      <tr>
                        <td colSpan={4} className="px-4 py-6 text-center text-slate-500">
                          Belum ada anggota.
                        </td>
                      </tr>
                    ) : (
                      members.map((m) => {
                        const isSelf = m.user_id === currentUser.id;
                        const canEditTarget =
                          canManage && (m.role !== 'owner' || isOwner) && !isSelf;
                        const canRemoveTarget =
                          (isSelf && m.role !== 'owner') ||
                          (canManage && !isSelf && (m.role !== 'owner' || isOwner));

                        return (
                          <tr key={m.user_id}>
                            <td className="px-4 py-2.5 font-medium text-slate-900">
                              {m.name} {isSelf && <span className="text-slate-500">(Anda)</span>}
                            </td>
                            <td className="px-4 py-2.5 text-slate-600">{m.email}</td>
                            <td className="px-4 py-2.5">
                              {canEditTarget ? (
                                <select
                                  value={m.role}
                                  onChange={(e) =>
                                    void handleRoleChange(m.user_id, e.target.value as WorkspaceRole)
                                  }
                                  className="rounded border border-slate-300 bg-white px-2 py-1 text-xs"
                                >
                                  {isOwner && <option value="owner">Owner (Transfer)</option>}
                                  <option value="admin">Admin</option>
                                  <option value="member">Member</option>
                                  <option value="viewer">Viewer</option>
                                </select>
                              ) : (
                                <span className="rounded bg-slate-100 px-2 py-0.5 font-medium text-slate-700">
                                  {ROLE_LABELS[m.role]}
                                </span>
                              )}
                            </td>
                            <td className="px-4 py-2.5 text-right">
                              {canRemoveTarget && (
                                <button
                                  type="button"
                                  onClick={() => void handleRemoveMember(m.user_id)}
                                  className="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-950/40"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                  {isSelf ? 'Keluar' : 'Keluarkan'}
                                </button>
                              )}
                            </td>
                          </tr>
                        );
                      })
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {activeTab === 'pat' && (
            <div className="space-y-5">
              <form
                onSubmit={(e) => void handleCreatePAT(e)}
                className="space-y-3 rounded-xl border border-slate-200 bg-slate-50 p-4"
              >
                <div className="flex flex-wrap items-end gap-2">
                  <div className="min-w-[200px] flex-1">
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Nama Token
                    </label>
                    <input
                      type="text"
                      required
                      value={patName}
                      onChange={(e) => setPatName(e.target.value)}
                      placeholder="Contoh: CLI Agen Lokal"
                      className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs"
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-xs font-semibold text-slate-700">
                      Masa Berlaku
                    </label>
                    <select
                      aria-label="Masa Berlaku Token"
                      value={patExpiry}
                      onChange={(e) => setPatExpiry(e.target.value as PATExpiryOption)}
                      className="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
                    >
                      {PAT_EXPIRY_OPTIONS.map((opt) => (
                        <option key={opt.value} value={opt.value}>
                          {opt.label}
                        </option>
                      ))}
                    </select>
                  </div>
                  <button
                    type="submit"
                    disabled={creatingPat}
                    className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-60"
                  >
                    <Plus className="h-3.5 w-3.5" />
                    {creatingPat ? 'Membuat...' : 'Buat Token'}
                  </button>
                </div>

                <div>
                  <span className="mb-1.5 flex items-center gap-1 text-[11px] font-semibold text-slate-600">
                    <Sparkles className="h-3 w-3 text-blue-600" />
                    Preset Scope AI
                  </span>
                  <div className="flex flex-wrap gap-2">
                    {AI_PAT_PRESETS.map((preset) => (
                      <button
                        key={preset.id}
                        type="button"
                        onClick={() => setPatScopes(preset.scopes)}
                        title={preset.description}
                        className="rounded-lg border border-blue-200 bg-blue-50/80 px-2.5 py-1 text-[11px] font-medium text-blue-700 hover:bg-blue-100 dark:border-blue-800 dark:bg-blue-950/40 dark:text-blue-300"
                      >
                        {preset.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <span className="mb-1.5 block text-[11px] font-semibold text-slate-600">
                    Izin Akses (Scopes)
                  </span>
                  <div className="flex flex-wrap gap-3">
                    {PAT_SCOPE_OPTIONS.map((sc) => (
                      <label key={sc.value} className="inline-flex items-center gap-1.5 text-xs text-slate-700">
                        <input
                          type="checkbox"
                          checked={patScopes.includes(sc.value)}
                          onChange={() => toggleScope(sc.value)}
                          className="rounded border-slate-300"
                        />
                        <span>{sc.label}</span>
                      </label>
                    ))}
                  </div>
                </div>
              </form>

              {newPatToken?.token && (
                <div className="rounded-xl border border-emerald-300 bg-emerald-50 p-4 dark:border-emerald-800 dark:bg-emerald-950/40">
                  <p className="text-xs font-semibold text-emerald-900 dark:text-emerald-200">
                    Salin token akses ini sekarang. Token tidak akan ditampilkan lagi setelah Anda
                    menutup panel ini.
                  </p>
                  <div className="mt-2 flex items-center gap-2">
                    <code className="flex-1 overflow-x-auto rounded-lg border border-emerald-200 bg-white px-3 py-2 font-mono text-xs text-slate-900 dark:border-emerald-800 dark:bg-slate-900 dark:text-slate-100">
                      {newPatToken.token}
                    </code>
                    <button
                      type="button"
                      onClick={() => void handleCopyToken(newPatToken.token ?? '')}
                      className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-2 text-xs font-semibold text-white hover:bg-emerald-700"
                    >
                      {copiedToken ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                      {copiedToken ? 'Tersalin' : 'Salin'}
                    </button>
                  </div>
                </div>
              )}

              <div className="overflow-x-auto rounded-xl border border-slate-200">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-slate-200 bg-slate-50 text-[11px] uppercase text-slate-500">
                    <tr>
                      <th className="px-4 py-2.5">Nama</th>
                      <th className="px-4 py-2.5">Prefix</th>
                      <th className="px-4 py-2.5">Scopes</th>
                      <th className="px-4 py-2.5">Kedaluwarsa</th>
                      <th className="px-4 py-2.5">Terakhir Dipakai</th>
                      <th className="px-4 py-2.5 text-right">Aksi</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-200">
                    {loadingPats ? (
                      <tr>
                        <td colSpan={6} className="px-4 py-6 text-center text-slate-500">
                          Memuat token akses...
                        </td>
                      </tr>
                    ) : pats.length === 0 ? (
                      <tr>
                        <td colSpan={6} className="px-4 py-6 text-center text-slate-500">
                          Belum ada token akses di workspace ini.
                        </td>
                      </tr>
                    ) : (
                      pats.map((p) => (
                        <tr key={p.id}>
                          <td className="px-4 py-2.5 font-medium text-slate-900">{p.name}</td>
                          <td className="px-4 py-2.5 font-mono text-slate-600">
                            {p.token_prefix}...
                          </td>
                          <td className="px-4 py-2.5 text-slate-600">
                            {p.scopes.join(', ')}
                          </td>
                          <td className="px-4 py-2.5 text-slate-500">
                            {p.expires_at
                              ? new Date(p.expires_at).toLocaleDateString('id-ID')
                              : 'Tanpa batas'}
                          </td>
                          <td className="px-4 py-2.5 text-slate-500">
                            {p.last_used_at
                              ? new Date(p.last_used_at).toLocaleDateString('id-ID')
                              : 'Belum pernah'}
                          </td>
                          <td className="px-4 py-2.5 text-right">
                            <button
                              type="button"
                              onClick={() => void handleDeletePAT(p.id)}
                              className="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-950/40"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              Cabut
                            </button>
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          )}

          {activeTab === 'mcp' && (
            <MCPConnectionTab
              mcpInfo={mcpInfo}
              loading={loadingMcpInfo}
              testing={testingMcp}
              toggling={togglingMcp}
              canManage={canManage}
              initialPreviewToken={newPatToken?.token}
              onRefresh={loadMcpInfo}
              onTestConnection={testMcpConnection}
              onToggleEnabled={async (enabled) => {
                setFeedback(null);
                try {
                  const updated = await toggleMcpEnabled(enabled);
                  onWorkspaceUpdated(updated);
                  setFeedback({
                    type: 'success',
                    message: enabled
                      ? 'Koneksi AI (MCP) diaktifkan untuk workspace ini.'
                      : 'Koneksi AI (MCP) dinonaktifkan untuk workspace ini.',
                  });
                } catch (err) {
                  setFeedback({
                    type: 'error',
                    message: getErrorMsg(err, 'Gagal mengubah status MCP workspace.'),
                  });
                }
              }}
              onGoToPatTab={() => setActiveTab('pat')}
            />
          )}
        </div>
      </div>
    </div>
  );
}
