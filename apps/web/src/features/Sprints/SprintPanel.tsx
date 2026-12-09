import { useCallback, useEffect, useState } from 'react';
import { CheckCircle, Play, Plus } from 'lucide-react';
import { apiFetch } from '../../lib/api';
import type { SprintItem } from '../../types/global';

interface Snapshot {
  id: string;
  snapshot_date: string;
  remaining_points: number;
  completed_points: number;
}

export interface SprintPanelProps {
  projectId: string;
}

export function SprintPanel({ projectId }: SprintPanelProps) {
  const [sprints, setSprints] = useState<SprintItem[]>([]);
  const [name, setName] = useState('');
  const [goal, setGoal] = useState('');
  const [capacity, setCapacity] = useState('20');
  const [lastVelocity, setLastVelocity] = useState<number | null>(null);
  const [snapshots, setSnapshots] = useState<Snapshot[]>([]);

  const loadSprints = useCallback(async () => {
    const list = await apiFetch<SprintItem[]>(`/api/v1/projects/${projectId}/sprints`);
    setSprints(list);
    const active = list.find((s) => s.status === 'active');
    if (active) {
      const snaps = await apiFetch<Snapshot[]>(`/api/v1/sprints/${active.id}/snapshots`);
      setSnapshots(snaps);
    }
  }, [projectId]);

  useEffect(() => {
    void loadSprints();
  }, [loadSprints]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    await apiFetch(`/api/v1/projects/${projectId}/sprints`, {
      method: 'POST',
      body: JSON.stringify({
        name: name.trim(),
        goal: goal.trim(),
        capacity_points: Number(capacity) || 0,
      }),
    });
    setName('');
    setGoal('');
    await loadSprints();
  };

  const handleStart = async (sprintId: string) => {
    await apiFetch(`/api/v1/sprints/${sprintId}/start`, { method: 'POST' });
    await loadSprints();
  };

  const handleComplete = async (sprintId: string) => {
    const res = await apiFetch<{ velocity: number }>(`/api/v1/sprints/${sprintId}/complete`, {
      method: 'POST',
      body: JSON.stringify({}),
    });
    setLastVelocity(res.velocity);
    await loadSprints();
  };

  return (
    <div className="space-y-6">
      <form
        onSubmit={(e) => void handleCreate(e)}
        className="grid grid-cols-1 gap-3 rounded-xl border border-slate-200 bg-white p-4 sm:grid-cols-4"
      >
        <input
          type="text"
          required
          placeholder="Nama sprint (mis. Sprint 1)"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm"
        />
        <input
          type="text"
          placeholder="Tujuan sprint..."
          value={goal}
          onChange={(e) => setGoal(e.target.value)}
          className="rounded-lg border border-slate-300 px-3 py-2 text-sm sm:col-span-2"
        />
        <div className="flex gap-2">
          <input
            type="number"
            min={0}
            value={capacity}
            onChange={(e) => setCapacity(e.target.value)}
            placeholder="Kapasitas"
            className="w-24 rounded-lg border border-slate-300 px-3 py-2 text-sm"
          />
          <button
            type="submit"
            className="inline-flex flex-1 items-center justify-center gap-1 rounded-lg bg-blue-600 px-3 py-2 text-sm font-medium text-white hover:bg-blue-700"
          >
            <Plus className="h-4 w-4" />
            Buat
          </button>
        </div>
      </form>

      {lastVelocity !== null && (
        <div className="rounded-lg border border-emerald-200 bg-emerald-50 p-3 text-sm text-emerald-800">
          Sprint selesai! Velocity tercatat: <strong>{lastVelocity} poin</strong>. Task yang belum selesai dipindahkan ke Backlog.
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        {sprints.map((sp) => (
          <div key={sp.id} className="rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-slate-900">{sp.name}</h3>
              <span className="rounded bg-slate-100 px-2 py-0.5 text-xs uppercase text-slate-700">
                {sp.status}
              </span>
            </div>
            <p className="mt-1 text-xs text-slate-600">{sp.goal || 'Tidak ada catatan tujuan.'}</p>
            <div className="mt-3 flex items-center justify-between text-xs text-slate-500">
              <span>Kapasitas: {sp.capacity_points} pt</span>
              {sp.status === 'planned' && (
                <button
                  type="button"
                  onClick={() => void handleStart(sp.id)}
                  className="inline-flex items-center gap-1 rounded bg-blue-600 px-2.5 py-1 font-medium text-white hover:bg-blue-700"
                >
                  <Play className="h-3 w-3" />
                  Mulai Sprint
                </button>
              )}
              {sp.status === 'active' && (
                <button
                  type="button"
                  onClick={() => void handleComplete(sp.id)}
                  className="inline-flex items-center gap-1 rounded bg-emerald-600 px-2.5 py-1 font-medium text-white hover:bg-emerald-700"
                >
                  <CheckCircle className="h-3 w-3" />
                  Selesaikan Sprint
                </button>
              )}
            </div>
          </div>
        ))}
      </div>

      {snapshots.length > 0 && (
        <div className="rounded-xl border border-slate-200 bg-white p-4">
          <h3 className="mb-3 text-sm font-bold text-slate-800">Burndown Harian Sprint Aktif</h3>
          <div className="space-y-1 text-xs">
            {snapshots.map((sn) => (
              <div key={sn.id} className="flex items-center justify-between border-b py-1.5">
                <span>{sn.snapshot_date}</span>
                <span>
                  Tersisa: <strong>{sn.remaining_points} pt</strong> &bull; Selesai:{' '}
                  <strong>{sn.completed_points} pt</strong>
                </span>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
