import { useCallback, useEffect, useState } from 'react';
import { GitPullRequest, Play, RefreshCw, Terminal, X } from 'lucide-react';
import { apiFetch } from '../../lib/api';
import {
  FIBONACCI_OPTIONS,
  LINEAR_OPTIONS,
  TSHIRT_OPTIONS,
  formatStoryPoints,
  tshirtToNumeric,
} from '../../lib/storyPoints';
import type { ProjectStatus, StoryPointScale, TaskDocLink, TaskItem } from '../../types/global';

interface PipelineStep {
  id: string;
  name: string;
  state: string;
  exit_code: number;
}

interface CIPipelineRun {
  id: string;
  pipeline_number: number;
  branch: string;
  status: string;
  steps_json: PipelineStep[];
  web_url: string;
}

interface TaskGitLink {
  id: string;
  provider: string;
  branch_name: string;
  pr_number: number;
  pr_title: string;
  pr_url: string;
  pr_state: string;
}

interface TaskDetailResponse {
  task: TaskItem;
  doc_links: TaskDocLink[];
  activities: { id: string; actor_name: string; action: string; created_at: string }[];
  comments: { id: string; author_name: string; body: string; created_at: string }[];
}

export interface TaskDetailDrawerProps {
  task: TaskItem;
  scale: StoryPointScale;
  statuses: ProjectStatus[];
  onClose: () => void;
  onUpdated: (task: TaskItem) => void;
}

export function TaskDetailDrawer({
  task,
  scale,
  statuses,
  onClose,
  onUpdated,
}: TaskDetailDrawerProps) {
  const [detail, setDetail] = useState<TaskDetailResponse | null>(null);
  const [gitLinks, setGitLinks] = useState<TaskGitLink[]>([]);
  const [runs, setRuns] = useState<CIPipelineRun[]>([]);
  const [commentBody, setCommentBody] = useState('');
  const [logText, setLogText] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    const [d, gc] = await Promise.all([
      apiFetch<TaskDetailResponse>(`/api/v1/tasks/${task.code}`),
      apiFetch<{ git_links: TaskGitLink[]; pipeline_runs: CIPipelineRun[] }>(
        `/api/v1/tasks/${task.id}/git-ci`,
      ),
    ]);
    setDetail(d);
    setGitLinks(gc.git_links);
    setRuns(gc.pipeline_runs);
  }, [task.code, task.id]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleUpdate = async (patch: Record<string, unknown>) => {
    const updated = await apiFetch<TaskItem>(`/api/v1/tasks/${task.id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
    onUpdated(updated);
    await loadAll();
  };

  const handleAddComment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!commentBody.trim()) return;
    await apiFetch(`/api/v1/tasks/${task.id}/comments`, {
      method: 'POST',
      body: JSON.stringify({ body: commentBody.trim() }),
    });
    setCommentBody('');
    await loadAll();
  };

  const handleViewLogs = async (runId: string, stepId: string) => {
    const txt = await apiFetch<string>(`/api/v1/ci/runs/${runId}/steps/${stepId}/logs`);
    setLogText(txt);
  };

  const handleRerun = async (runId: string) => {
    await apiFetch(`/api/v1/ci/runs/${runId}/rerun`, { method: 'POST' });
    await loadAll();
  };

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/30">
      <div className="flex h-full w-full max-w-xl flex-col overflow-y-auto bg-white p-6 shadow-xl">
        <div className="flex items-start justify-between border-b pb-4">
          <div>
            <span className="rounded bg-slate-100 px-2 py-0.5 text-xs font-semibold text-slate-700">
              {task.code}
            </span>
            <h2 className="mt-2 text-lg font-bold text-slate-900">{task.title}</h2>
          </div>
          <button type="button" onClick={onClose} className="rounded p-1 hover:bg-slate-100">
            <X className="h-5 w-5" />
          </button>
        </div>

        <div className="mt-4 grid grid-cols-2 gap-3 text-xs">
          <div>
            <label className="block font-medium text-slate-600">Status</label>
            <select
              value={task.status_id}
              onChange={(e) => void handleUpdate({ status_id: e.target.value })}
              className="mt-1 w-full rounded border border-slate-300 px-2 py-1.5"
            >
              {statuses.map((st) => (
                <option key={st.id} value={st.id}>
                  {st.name}
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block font-medium text-slate-600">
              Story Points ({formatStoryPoints(task.story_points, scale)})
            </label>
            {scale === 'tshirt' ? (
              <select
                value={task.story_points ?? ''}
                onChange={(e) => {
                  const val = tshirtToNumeric(e.target.value);
                  void handleUpdate(val ? { story_points: val } : { clear_points: true });
                }}
                className="mt-1 w-full rounded border border-slate-300 px-2 py-1.5"
              >
                <option value="">Belum diestimasi</option>
                {TSHIRT_OPTIONS.map((sz) => (
                  <option key={sz} value={sz}>
                    {sz} ({tshirtToNumeric(sz)} pt)
                  </option>
                ))}
              </select>
            ) : (
              <select
                value={task.story_points ?? ''}
                onChange={(e) => {
                  const n = Number(e.target.value);
                  void handleUpdate(n > 0 ? { story_points: n } : { clear_points: true });
                }}
                className="mt-1 w-full rounded border border-slate-300 px-2 py-1.5"
              >
                <option value="">Belum diestimasi</option>
                {(scale === 'fibonacci' ? FIBONACCI_OPTIONS : LINEAR_OPTIONS).map((pt) => (
                  <option key={pt} value={pt}>
                    {pt} pt
                  </option>
                ))}
              </select>
            )}
          </div>
        </div>

        {detail && detail.doc_links.length > 0 && (
          <div className="mt-5">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">
              Tautan Dokumen PRD
            </h3>
            <div className="mt-2 space-y-1.5">
              {detail.doc_links.map((l) => (
                <div key={l.id} className="flex items-center justify-between rounded border p-2 text-xs">
                  <span className="font-medium text-slate-800">{l.document_title}</span>
                  {l.is_orphaned ? (
                    <span className="rounded bg-red-100 px-2 py-0.5 text-red-700">
                      Blok referensi telah dihapus/berubah
                    </span>
                  ) : l.is_out_of_sync ? (
                    <span className="rounded bg-amber-100 px-2 py-0.5 text-amber-800">
                      Perlu Sinkronisasi
                    </span>
                  ) : (
                    <span className="rounded bg-emerald-100 px-2 py-0.5 text-emerald-700">
                      Sinkron
                    </span>
                  )}
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Git & Woodpecker CI */}
        {(gitLinks.length > 0 || runs.length > 0) && (
          <div className="mt-5 space-y-3">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">
              Integrasi Git &amp; Woodpecker CI
            </h3>
            {gitLinks.map((gl) => (
              <div key={gl.id} className="flex items-center justify-between rounded border p-2 text-xs">
                <span className="flex items-center gap-1.5">
                  <GitPullRequest className="h-4 w-4 text-slate-500" />
                  <a href={gl.pr_url || '#'} target="_blank" rel="noreferrer" className="font-medium text-blue-600 hover:underline">
                    {gl.pr_number > 0 ? `#${gl.pr_number} ${gl.pr_title}` : gl.branch_name}
                  </a>
                </span>
                <span className="rounded bg-slate-100 px-2 py-0.5 uppercase text-slate-700">
                  {gl.pr_state}
                </span>
              </div>
            ))}

            {runs.map((run) => (
              <div key={run.id} className="rounded border p-2.5 text-xs">
                <div className="flex items-center justify-between">
                  <span className="font-semibold">
                    Pipeline #{run.pipeline_number} ({run.branch})
                  </span>
                  <div className="flex items-center gap-2">
                    <span className="rounded bg-slate-100 px-2 py-0.5 uppercase">{run.status}</span>
                    <button
                      type="button"
                      onClick={() => void handleRerun(run.id)}
                      className="inline-flex items-center gap-1 rounded bg-blue-50 px-2 py-0.5 text-blue-700 hover:bg-blue-100"
                    >
                      <RefreshCw className="h-3 w-3" />
                      Jalankan Ulang
                    </button>
                  </div>
                </div>
                {run.steps_json && run.steps_json.length > 0 && (
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {run.steps_json.map((st) => (
                      <button
                        key={st.id}
                        type="button"
                        onClick={() => void handleViewLogs(run.id, st.id)}
                        className="inline-flex items-center gap-1 rounded border bg-slate-50 px-2 py-0.5 hover:bg-slate-100"
                      >
                        <Terminal className="h-3 w-3" />
                        {st.name}
                      </button>
                    ))}
                  </div>
                )}
              </div>
            ))}

            {logText !== null && (
              <pre className="max-h-48 overflow-auto rounded bg-slate-900 p-3 text-[11px] text-slate-100">
                {logText || 'Log kosong.'}
              </pre>
            )}
          </div>
        )}

        {/* Comments */}
        <div className="mt-6 border-t pt-4">
          <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">
            Komentar
          </h3>
          <form onSubmit={(e) => void handleAddComment(e)} className="mt-2 flex gap-2">
            <input
              type="text"
              value={commentBody}
              onChange={(e) => setCommentBody(e.target.value)}
              placeholder="Tulis komentar..."
              className="flex-1 rounded border border-slate-300 px-3 py-1.5 text-xs"
            />
            <button
              type="submit"
              className="inline-flex items-center gap-1 rounded bg-blue-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-blue-700"
            >
              <Play className="h-3 w-3" />
              Kirim
            </button>
          </form>
          <div className="mt-3 space-y-2">
            {detail?.comments.map((c) => (
              <div key={c.id} className="rounded bg-slate-50 p-2.5 text-xs">
                <div className="font-semibold text-slate-800">{c.author_name}</div>
                <p className="mt-0.5 text-slate-700">{c.body}</p>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
