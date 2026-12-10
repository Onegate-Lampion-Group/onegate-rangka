import { useState } from 'react';
import { X } from 'lucide-react';
import { ApiError } from '../../../lib/api';
import type { Project, StoryPointScale } from '../../../types/global';
import type { ProjectFormInput } from '../Projects.types';

export interface CreateProjectModalProps {
  open: boolean;
  workspaceId: string;
  onClose: () => void;
  onCreate: (workspaceId: string, input: ProjectFormInput) => Promise<Project>;
  onCreated: (project: Project) => void;
}

function suggestKey(name: string): string {
  const words = name
    .trim()
    .toUpperCase()
    .replace(/[^A-Z0-9\s]/g, '')
    .split(/\s+/)
    .filter(Boolean);
  if (words.length === 0) return '';
  if (words.length === 1) return words[0].slice(0, 4);
  return words
    .map((w) => w[0])
    .join('')
    .slice(0, 5);
}

export function CreateProjectModal({
  open,
  workspaceId,
  onClose,
  onCreate,
  onCreated,
}: CreateProjectModalProps) {
  const [name, setName] = useState('');
  const [key, setKey] = useState('');
  const [keyEdited, setKeyEdited] = useState(false);
  const [scale, setScale] = useState<StoryPointScale>('fibonacci');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (!open) return null;

  const handleNameChange = (val: string) => {
    setName(val);
    if (!keyEdited) {
      setKey(suggestKey(val));
    }
  };

  const handleClose = () => {
    if (submitting) return;
    setName('');
    setKey('');
    setKeyEdited(false);
    setScale('fibonacci');
    setError(null);
    onClose();
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const cleanName = name.trim();
    const cleanKey = key.trim().toUpperCase().replace(/[^A-Z0-9]/g, '');
    if (!cleanName || !cleanKey) {
      setError('Nama proyek dan kode key wajib diisi.');
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const created = await onCreate(workspaceId, {
        name: cleanName,
        key: cleanKey,
        story_point_scale: scale,
      });
      setName('');
      setKey('');
      setKeyEdited(false);
      setScale('fibonacci');
      onCreated(created);
      onClose();
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : 'Gagal membuat proyek baru.',
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/60 p-4">
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="create-project-title"
        className="w-full max-w-md rounded-xl border border-slate-200 bg-white p-6 shadow-xl dark:border-slate-700 dark:bg-slate-900"
      >
        <div className="mb-4 flex items-center justify-between">
          <h2 id="create-project-title" className="text-base font-bold text-slate-900">
            Buat Proyek Baru
          </h2>
          <button
            type="button"
            onClick={handleClose}
            aria-label="Tutup"
            className="rounded-lg p-1 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
          <div>
            <label className="mb-1 block text-xs font-semibold text-slate-700">
              Nama Proyek
            </label>
            <input
              type="text"
              required
              value={name}
              onChange={(e) => handleNameChange(e.target.value)}
              placeholder="Contoh: Aplikasi Mobile"
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none"
            />
          </div>

          <div>
            <label className="mb-1 block text-xs font-semibold text-slate-700">
              Kode Key Proyek
            </label>
            <input
              type="text"
              required
              maxLength={10}
              value={key}
              onChange={(e) => {
                setKey(e.target.value.toUpperCase());
                setKeyEdited(true);
              }}
              placeholder="RGK"
              className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm uppercase focus:border-blue-500 focus:outline-none"
            />
            <p className="mt-1 text-[11px] text-slate-500">
              Digunakan sebagai awalan kode tugas (contoh: RGK-1, RGK-2).
            </p>
          </div>

          <div>
            <label className="mb-1 block text-xs font-semibold text-slate-700">
              Skala Story Point
            </label>
            <select
              value={scale}
              onChange={(e) => setScale(e.target.value as StoryPointScale)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none"
            >
              <option value="fibonacci">Fibonacci (1, 2, 3, 5, 8, 13)</option>
              <option value="tshirt">T-Shirt (XS, S, M, L, XL)</option>
              <option value="linear">Linear (1, 2, 3, 4, 5)</option>
            </select>
          </div>

          {error && (
            <div className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-300">
              {error}
            </div>
          )}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={handleClose}
              disabled={submitting}
              className="rounded-lg border border-slate-200 px-3.5 py-2 text-xs font-medium text-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            >
              Batal
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="rounded-lg bg-blue-600 px-4 py-2 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-60"
            >
              {submitting ? 'Menyimpan...' : 'Buat Proyek'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
