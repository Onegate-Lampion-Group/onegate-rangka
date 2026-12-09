import { useEffect, useState } from 'react';
import { FileText, Search, CheckSquare, X } from 'lucide-react';
import { apiFetch } from '../../lib/api';

interface SearchResult {
  kind: 'doc' | 'task';
  id: string;
  code?: string;
  title: string;
  subtitle: string;
}

export interface QuickSearchModalProps {
  workspaceId: string;
  open: boolean;
  onClose: () => void;
  onNavigate: (kind: 'doc' | 'task') => void;
}

export function QuickSearchModal({
  workspaceId,
  open,
  onClose,
  onNavigate,
}: QuickSearchModalProps) {
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<SearchResult[]>([]);

  useEffect(() => {
    if (!open || !query.trim()) {
      setResults([]);
      return;
    }
    const timer = window.setTimeout(() => {
      void apiFetch<SearchResult[]>(
        `/api/v1/workspaces/${workspaceId}/search?q=${encodeURIComponent(query)}`,
      ).then(setResults);
    }, 200);
    return () => window.clearTimeout(timer);
  }, [open, query, workspaceId]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center bg-black/40 pt-24">
      <div className="w-full max-w-lg rounded-xl border border-slate-200 bg-white shadow-2xl">
        <div className="flex items-center gap-2 border-b px-4 py-3">
          <Search className="h-4 w-4 text-slate-400" />
          <input
            type="text"
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Cari dokumen atau task (mis. PRD, RGK-1)..."
            className="flex-1 text-sm focus:outline-none"
          />
          <button type="button" onClick={onClose}>
            <X className="h-4 w-4 text-slate-400" />
          </button>
        </div>

        <div className="max-h-72 overflow-y-auto p-2">
          {results.length === 0 && query.trim() && (
            <p className="p-4 text-center text-xs text-slate-400">
              Tidak ada hasil untuk &ldquo;{query}&rdquo;.
            </p>
          )}
          {results.map((r) => (
            <button
              key={`${r.kind}-${r.id}`}
              type="button"
              onClick={() => {
                onNavigate(r.kind);
                onClose();
              }}
              className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm hover:bg-slate-100"
            >
              {r.kind === 'doc' ? (
                <FileText className="h-4 w-4 text-blue-600" />
              ) : (
                <CheckSquare className="h-4 w-4 text-emerald-600" />
              )}
              <div className="flex-1 truncate">
                <div className="font-medium text-slate-900">
                  {r.code ? `${r.code} — ` : ''}
                  {r.title}
                </div>
                <div className="text-xs uppercase text-slate-500">{r.subtitle}</div>
              </div>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
