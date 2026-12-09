import { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, FileText, History, MessageSquare, Plus } from 'lucide-react';
import { apiFetch, ApiError } from '../../lib/api';
import { RangkaEditor } from '../../components/Editor/RangkaEditor';
import type { DocStatus, DocType, DocumentItem, TaskDocLink, TiptapNode } from '../../types/global';

interface DocVersion {
  id: string;
  version_number: number;
  version_label: string;
  change_summary: string;
  created_at: string;
}

interface DocComment {
  id: string;
  block_id?: string | null;
  author_name?: string;
  body: string;
  resolved_at?: string | null;
  created_at: string;
}

export interface DocsWorkspaceProps {
  workspaceId: string;
  projectId: string;
  onConvertBlockToTask: (docId: string, blockId: string, blockText: string) => void;
}

const DOC_STATUS_LABELS: Record<DocStatus, string> = {
  draft: 'Draf',
  in_review: 'Dalam Tinjauan',
  approved: 'Disetujui',
  deprecated: 'Kedaluwarsa',
};

const DOC_TYPE_LABELS: Record<DocType, string> = {
  prd: 'PRD',
  code_convention: 'Konvensi Kode',
  rfc: 'RFC',
  adr: 'ADR',
  runbook: 'Runbook',
  general: 'Umum',
};

export function DocsWorkspace({
  workspaceId,
  projectId,
  onConvertBlockToTask,
}: DocsWorkspaceProps) {
  const [docs, setDocs] = useState<DocumentItem[]>([]);
  const [selectedDoc, setSelectedDoc] = useState<DocumentItem | null>(null);
  const [taskLinks, setTaskLinks] = useState<TaskDocLink[]>([]);
  const [versions, setVersions] = useState<DocVersion[]>([]);
  const [comments, setComments] = useState<DocComment[]>([]);
  const [sideTab, setSideTab] = useState<'links' | 'comments' | 'versions'>('links');
  const [saving, setSaving] = useState(false);
  const [conflictError, setConflictError] = useState(false);
  const [newTitle, setNewTitle] = useState('');
  const [newType, setNewType] = useState<DocType>('prd');
  const [showNewForm, setShowNewForm] = useState(false);
  const [commentBody, setCommentBody] = useState('');
  const [commentBlockId, setCommentBlockId] = useState<string | null>(null);

  const loadDocs = useCallback(async () => {
    const list = await apiFetch<DocumentItem[]>(
      `/api/v1/workspaces/${workspaceId}/docs?project_id=${projectId}`,
    );
    setDocs(list);
    if (list.length > 0 && !selectedDoc) {
      setSelectedDoc(list[0]);
    }
  }, [workspaceId, projectId, selectedDoc]);

  const loadDocDetails = useCallback(async (docId: string) => {
    const [links, vers, comms] = await Promise.all([
      apiFetch<TaskDocLink[]>(`/api/v1/docs/${docId}/task-links`),
      apiFetch<DocVersion[]>(`/api/v1/docs/${docId}/versions`),
      apiFetch<DocComment[]>(`/api/v1/docs/${docId}/comments`),
    ]);
    setTaskLinks(links);
    setVersions(vers);
    setComments(comms);
  }, []);

  useEffect(() => {
    void loadDocs();
  }, [loadDocs]);

  useEffect(() => {
    if (selectedDoc) {
      void loadDocDetails(selectedDoc.id);
    }
  }, [selectedDoc, loadDocDetails]);

  const handleCreateDoc = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTitle.trim()) return;
    const created = await apiFetch<DocumentItem>(`/api/v1/workspaces/${workspaceId}/docs`, {
      method: 'POST',
      body: JSON.stringify({
        project_id: projectId,
        title: newTitle.trim(),
        doc_type: newType,
      }),
    });
    setDocs((prev) => [created, ...prev]);
    setSelectedDoc(created);
    setNewTitle('');
    setShowNewForm(false);
  };

  const handleSaveDoc = async (contentJson: TiptapNode, contentMd: string) => {
    if (!selectedDoc) return;
    setSaving(true);
    setConflictError(false);
    try {
      const updated = await apiFetch<DocumentItem>(`/api/v1/docs/${selectedDoc.id}`, {
        method: 'PUT',
        headers: { 'If-Match': String(selectedDoc.current_version) },
        body: JSON.stringify({
          content_json: contentJson,
          content_md: contentMd,
          expected_version: selectedDoc.current_version,
        }),
      });
      setSelectedDoc(updated);
      setDocs((prev) => prev.map((d) => (d.id === updated.id ? updated : d)));
      await loadDocDetails(updated.id);
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setConflictError(true);
      }
    } finally {
      setSaving(false);
    }
  };

  const handleStatusChange = async (status: DocStatus) => {
    if (!selectedDoc) return;
    const updated = await apiFetch<DocumentItem>(`/api/v1/docs/${selectedDoc.id}`, {
      method: 'PUT',
      body: JSON.stringify({
        status,
        expected_version: selectedDoc.current_version,
        change_summary: `Status diubah menjadi ${DOC_STATUS_LABELS[status]}`,
      }),
    });
    setSelectedDoc(updated);
    setDocs((prev) => prev.map((d) => (d.id === updated.id ? updated : d)));
  };

  const handleReloadLatest = async () => {
    if (!selectedDoc) return;
    const fresh = await apiFetch<DocumentItem>(`/api/v1/docs/${selectedDoc.id}`);
    setSelectedDoc(fresh);
    setConflictError(false);
  };

  const handleAddComment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedDoc || !commentBody.trim()) return;
    await apiFetch(`/api/v1/docs/${selectedDoc.id}/comments`, {
      method: 'POST',
      body: JSON.stringify({
        block_id: commentBlockId,
        body: commentBody.trim(),
      }),
    });
    setCommentBody('');
    setCommentBlockId(null);
    await loadDocDetails(selectedDoc.id);
  };

  const handleResolveComment = async (commentId: string, resolved: boolean) => {
    if (!selectedDoc) return;
    await apiFetch(`/api/v1/docs/${selectedDoc.id}/comments/${commentId}/resolve`, {
      method: 'POST',
      body: JSON.stringify({ resolved }),
    });
    await loadDocDetails(selectedDoc.id);
  };

  const linkedBlockIds = taskLinks
    .map((l) => l.block_id)
    .filter((id): id is string => Boolean(id));

  return (
    <div className="grid grid-cols-1 gap-4 lg:grid-cols-12">
      {/* Sidebar Dokumen */}
      <div className="rounded-lg border border-slate-200 bg-white p-3 lg:col-span-3">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-sm font-semibold text-slate-800">Daftar Dokumen</h2>
          <button
            type="button"
            onClick={() => setShowNewForm((v) => !v)}
            className="inline-flex items-center gap-1 rounded bg-blue-50 px-2 py-1 text-xs font-medium text-blue-700 hover:bg-blue-100"
          >
            <Plus className="h-3.5 w-3.5" />
            Buat
          </button>
        </div>

        {showNewForm && (
          <form onSubmit={(e) => void handleCreateDoc(e)} className="mb-3 space-y-2 rounded border bg-slate-50 p-2">
            <input
              type="text"
              required
              placeholder="Judul dokumen..."
              value={newTitle}
              onChange={(e) => setNewTitle(e.target.value)}
              className="w-full rounded border border-slate-300 px-2 py-1 text-xs"
            />
            <select
              value={newType}
              onChange={(e) => setNewType(e.target.value as DocType)}
              className="w-full rounded border border-slate-300 px-2 py-1 text-xs"
            >
              {Object.entries(DOC_TYPE_LABELS).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </select>
            <button
              type="submit"
              className="w-full rounded bg-blue-600 py-1 text-xs font-medium text-white hover:bg-blue-700"
            >
              Simpan Dokumen Baru
            </button>
          </form>
        )}

        <div className="space-y-1">
          {docs.length === 0 && (
            <p className="text-xs text-slate-400">Belum ada dokumen di proyek ini.</p>
          )}
          {docs.map((doc) => (
            <button
              key={doc.id}
              type="button"
              onClick={() => {
                setSelectedDoc(doc);
                setConflictError(false);
              }}
              className={`flex w-full items-center justify-between rounded-md px-2.5 py-2 text-left text-xs ${
                selectedDoc?.id === doc.id
                  ? 'bg-blue-50 font-medium text-blue-800'
                  : 'text-slate-700 hover:bg-slate-100'
              }`}
            >
              <span className="flex items-center gap-2 truncate">
                <FileText className="h-3.5 w-3.5 shrink-0" />
                <span className="truncate">{doc.title}</span>
              </span>
              <span className="ml-2 shrink-0 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] uppercase text-slate-600">
                {DOC_TYPE_LABELS[doc.doc_type]}
              </span>
            </button>
          ))}
        </div>
      </div>

      {/* Editor Area */}
      <div className="space-y-3 lg:col-span-6">
        {selectedDoc ? (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-white px-4 py-3">
              <div>
                <h1 className="text-lg font-bold text-slate-900">{selectedDoc.title}</h1>
                <p className="text-xs text-slate-500">
                  Versi {selectedDoc.current_version} • {DOC_TYPE_LABELS[selectedDoc.doc_type]}
                </p>
              </div>
              <select
                value={selectedDoc.status}
                onChange={(e) => void handleStatusChange(e.target.value as DocStatus)}
                className="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-xs font-medium text-slate-700"
              >
                {Object.entries(DOC_STATUS_LABELS).map(([k, label]) => (
                  <option key={k} value={k}>
                    {label}
                  </option>
                ))}
              </select>
            </div>

            {conflictError && (
              <div className="flex items-center justify-between rounded-lg border border-red-200 bg-red-50 px-4 py-2.5 text-sm text-red-800">
                <span>
                  Konflik versi (409): Dokumen telah diperbarui oleh pengguna lain.
                </span>
                <button
                  type="button"
                  onClick={() => void handleReloadLatest()}
                  className="rounded bg-red-600 px-3 py-1 text-xs font-medium text-white hover:bg-red-700"
                >
                  Muat Ulang
                </button>
              </div>
            )}

            <RangkaEditor
              docId={selectedDoc.id}
              initialContent={selectedDoc.content_json}
              linkedBlockIds={linkedBlockIds}
              onSave={handleSaveDoc}
              onConvertToTask={(blockId, blockText) =>
                onConvertBlockToTask(selectedDoc.id, blockId, blockText)
              }
              onAddBlockComment={(blockId) => {
                setCommentBlockId(blockId);
                setSideTab('comments');
              }}
              saving={saving}
            />
          </>
        ) : (
          <div className="rounded-lg border border-dashed border-slate-300 bg-white p-12 text-center text-sm text-slate-500">
            Pilih atau buat dokumen baru untuk mulai menulis PRD atau Konvensi Kode.
          </div>
        )}
      </div>

      {/* Right Side Panel: Traceability, Comments, Versions */}
      <div className="rounded-lg border border-slate-200 bg-white p-3 lg:col-span-3">
        <div className="mb-3 flex gap-1 border-b border-slate-200 pb-2 text-xs font-medium">
          <button
            type="button"
            onClick={() => setSideTab('links')}
            className={`rounded px-2 py-1 ${sideTab === 'links' ? 'bg-blue-50 text-blue-700' : 'text-slate-600'}`}
          >
            Tautan Task ({taskLinks.length})
          </button>
          <button
            type="button"
            onClick={() => setSideTab('comments')}
            className={`inline-flex items-center gap-1 rounded px-2 py-1 ${sideTab === 'comments' ? 'bg-blue-50 text-blue-700' : 'text-slate-600'}`}
          >
            <MessageSquare className="h-3 w-3" />
            Komentar ({comments.length})
          </button>
          <button
            type="button"
            onClick={() => setSideTab('versions')}
            className={`inline-flex items-center gap-1 rounded px-2 py-1 ${sideTab === 'versions' ? 'bg-blue-50 text-blue-700' : 'text-slate-600'}`}
          >
            <History className="h-3 w-3" />
            Versi
          </button>
        </div>

        {sideTab === 'links' && (
          <div className="space-y-2">
            {taskLinks.length === 0 && (
              <p className="text-xs text-slate-400">
                Pilih blok di editor lalu klik &ldquo;Jadikan Task&rdquo; untuk menautkan requirement.
              </p>
            )}
            {taskLinks.map((link) => (
              <div key={link.id} className="rounded border border-slate-200 p-2 text-xs">
                <div className="flex items-center justify-between font-semibold text-slate-800">
                  <span>{link.task_code}</span>
                  {link.is_orphaned ? (
                    <span className="inline-flex items-center gap-1 rounded bg-red-100 px-1.5 py-0.5 text-[10px] text-red-700">
                      <AlertTriangle className="h-3 w-3" />
                      Blok dihapus
                    </span>
                  ) : link.is_out_of_sync ? (
                    <span className="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] text-amber-800">
                      Tidak Sinkron
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] text-emerald-700">
                      <CheckCircle2 className="h-3 w-3" />
                      Sinkron
                    </span>
                  )}
                </div>
                <p className="mt-1 text-slate-600">{link.task_title}</p>
                {link.is_orphaned && (
                  <p className="mt-1 text-[11px] italic text-red-600">
                    Blok referensi telah dihapus/berubah
                  </p>
                )}
              </div>
            ))}
          </div>
        )}

        {sideTab === 'comments' && (
          <div className="space-y-3">
            {selectedDoc && (
              <form onSubmit={(e) => void handleAddComment(e)} className="space-y-2">
                {commentBlockId && (
                  <div className="flex items-center justify-between rounded bg-blue-50 px-2 py-1 text-[11px] text-blue-700">
                    <span>Blok: {commentBlockId.slice(0, 8)}</span>
                    <button type="button" onClick={() => setCommentBlockId(null)}>
                      Hapus
                    </button>
                  </div>
                )}
                <textarea
                  rows={2}
                  value={commentBody}
                  onChange={(e) => setCommentBody(e.target.value)}
                  placeholder="Tulis komentar inline..."
                  className="w-full rounded border border-slate-300 p-2 text-xs"
                />
                <button
                  type="submit"
                  className="w-full rounded bg-blue-600 py-1 text-xs font-medium text-white hover:bg-blue-700"
                >
                  Kirim Komentar
                </button>
              </form>
            )}
            <div className="space-y-2">
              {comments.map((c) => (
                <div key={c.id} className="rounded border border-slate-200 p-2 text-xs">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-slate-800">{c.author_name ?? 'Anggota'}</span>
                    <button
                      type="button"
                      onClick={() => void handleResolveComment(c.id, !c.resolved_at)}
                      className="text-[11px] text-blue-600 hover:underline"
                    >
                      {c.resolved_at ? 'Buka Lagi' : 'Selesaikan'}
                    </button>
                  </div>
                  <p className={`mt-1 ${c.resolved_at ? 'text-slate-400 line-through' : 'text-slate-700'}`}>
                    {c.body}
                  </p>
                </div>
              ))}
            </div>
          </div>
        )}

        {sideTab === 'versions' && (
          <div className="space-y-2">
            {versions.map((v) => (
              <div key={v.id} className="rounded border border-slate-200 p-2 text-xs">
                <div className="font-semibold text-slate-800">{v.version_label}</div>
                <div className="text-slate-600">{v.change_summary}</div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
