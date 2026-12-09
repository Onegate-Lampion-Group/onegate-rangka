import { useCallback, useEffect, useState } from 'react';
import { Bell } from 'lucide-react';
import { apiFetch } from '../../lib/api';
import type { NotificationItem } from '../../types/global';

export interface NotificationBellProps {
  refreshSignal: number;
}

export function NotificationBell({ refreshSignal }: NotificationBellProps) {
  const [items, setItems] = useState<NotificationItem[]>([]);
  const [open, setOpen] = useState(false);

  const load = useCallback(async () => {
    const list = await apiFetch<NotificationItem[]>('/api/v1/notifications');
    setItems(list);
  }, []);

  useEffect(() => {
    void load();
  }, [load, refreshSignal]);

  const unreadCount = items.filter((n) => !n.is_read).length;

  const markRead = async (id: string) => {
    await apiFetch(`/api/v1/notifications/${id}/read`, { method: 'POST' });
    setItems((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)));
  };

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="relative rounded-lg border border-slate-200 bg-white p-2 hover:bg-slate-50"
        title="Notifikasi"
      >
        <Bell className="h-4 w-4 text-slate-700" />
        {unreadCount > 0 && (
          <span className="absolute -right-1 -top-1 flex h-4 w-4 items-center justify-center rounded-full bg-red-600 text-[10px] font-bold text-white">
            {unreadCount}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute right-0 z-40 mt-2 w-80 rounded-xl border border-slate-200 bg-white p-3 shadow-xl">
          <div className="mb-2 text-xs font-bold text-slate-700">Notifikasi</div>
          <div className="max-h-64 space-y-2 overflow-y-auto">
            {items.length === 0 && (
              <p className="text-xs text-slate-400">Belum ada notifikasi.</p>
            )}
            {items.map((n) => (
              <div
                key={n.id}
                onClick={() => void markRead(n.id)}
                className={`cursor-pointer rounded-lg border p-2 text-xs ${
                  n.is_read ? 'bg-white text-slate-500' : 'border-blue-200 bg-blue-50 text-slate-900'
                }`}
              >
                <div className="font-semibold">{n.title}</div>
                <p className="mt-0.5 line-clamp-2">{n.body}</p>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
