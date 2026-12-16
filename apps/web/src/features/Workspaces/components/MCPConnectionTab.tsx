import { useState } from 'react';
import {
  Activity,
  Bot,
  Check,
  CheckCircle2,
  Copy,
  RefreshCw,
  ShieldCheck,
  Terminal,
  Wrench,
} from 'lucide-react';
import { ApiError } from '../../../lib/api';
import {
  buildMCPClientConfigSnippet,
  resolveAPIBaseURL,
  resolveMCPEndpointURL,
} from '../mcpConfig';
import type { MCPClientPreset, MCPInfoResponse, TestMCPResponse } from '../Workspaces.types';

export interface MCPConnectionTabProps {
  mcpInfo: MCPInfoResponse | null;
  loading: boolean;
  testing: boolean;
  toggling: boolean;
  canManage: boolean;
  initialPreviewToken?: string;
  onRefresh: () => Promise<void>;
  onTestConnection: (pat?: string) => Promise<TestMCPResponse>;
  onToggleEnabled: (enabled: boolean) => Promise<void>;
  onGoToPatTab: () => void;
}

const PRESET_TABS: { id: MCPClientPreset; label: string }[] = [
  { id: 'streamable_http', label: 'Streamable HTTP (OpenAI / Claude / n8n / Dify)' },
  { id: 'ide_json', label: 'IDE & Agen Coding (Cursor / Antigravity mcp.json)' },
  { id: 'stdio_bridge', label: 'Stdio Bridge Lokal' },
];

const STATUS_BADGES: Record<'ok' | 'error' | 'denied', { label: string; cls: string }> = {
  ok: {
    label: 'Berhasil',
    cls: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300',
  },
  error: {
    label: 'Gagal',
    cls: 'bg-amber-100 text-amber-800 dark:bg-amber-950/50 dark:text-amber-300',
  },
  denied: {
    label: 'Ditolak',
    cls: 'bg-red-100 text-red-700 dark:bg-red-950/50 dark:text-red-300',
  },
};

export function MCPConnectionTab({
  mcpInfo,
  loading,
  testing,
  toggling,
  canManage,
  initialPreviewToken,
  onRefresh,
  onTestConnection,
  onToggleEnabled,
  onGoToPatTab,
}: MCPConnectionTabProps) {
  const [preset, setPreset] = useState<MCPClientPreset>('streamable_http');
  const [previewToken, setPreviewToken] = useState(initialPreviewToken ?? '');
  const [copiedURL, setCopiedURL] = useState(false);
  const [copiedSnippet, setCopiedSnippet] = useState(false);
  const [testResult, setTestResult] = useState<TestMCPResponse | null>(null);
  const [testError, setTestError] = useState<string | null>(null);

  const envApiURL = import.meta.env.VITE_API_URL;
  const browserOrigin = typeof window !== 'undefined' ? window.location.origin : undefined;
  const apiBaseURL = resolveAPIBaseURL(envApiURL, browserOrigin);
  const endpointURL = resolveMCPEndpointURL(
    mcpInfo?.endpoint_path ?? '/mcp',
    envApiURL,
    browserOrigin,
  );
  const activeToken = previewToken || initialPreviewToken || '';
  const snippet = buildMCPClientConfigSnippet(preset, endpointURL, apiBaseURL, activeToken);

  const handleCopy = async (value: string, kind: 'url' | 'snippet') => {
    await navigator.clipboard.writeText(value);
    if (kind === 'url') {
      setCopiedURL(true);
      setTimeout(() => setCopiedURL(false), 2000);
    } else {
      setCopiedSnippet(true);
      setTimeout(() => setCopiedSnippet(false), 2000);
    }
  };

  const handleRunTest = async () => {
    setTestError(null);
    setTestResult(null);
    try {
      const res = await onTestConnection(activeToken || undefined);
      setTestResult(res);
    } catch (err) {
      setTestError(
        err instanceof ApiError
          ? err.message
          : 'Gagal menguji koneksi handshake MCP.',
      );
    }
  };

  return (
    <div className="space-y-6">
      {/* Kartu Endpoint Streamable HTTP & Uji Koneksi */}
      <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 dark:border-slate-700 dark:bg-slate-950/60">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <Bot className="h-4 w-4 text-blue-600 dark:text-blue-400" />
              <h3 className="text-sm font-bold text-slate-900 dark:text-slate-100">
                Endpoint MCP Streamable HTTP
              </h3>
              {mcpInfo && (
                <span
                  className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                    mcpInfo.enabled
                      ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300'
                      : 'bg-red-100 text-red-700 dark:bg-red-950/50 dark:text-red-300'
                  }`}
                >
                  {mcpInfo.enabled ? 'Aktif' : 'Nonaktif'}
                </span>
              )}
            </div>
            <p className="mt-1 text-xs text-slate-600 dark:text-slate-400">
              Hubungkan agen AI eksternal atau lokal menggunakan Bearer Personal Access Token (PAT).
              {mcpInfo ? ` Batas permintaan: ${mcpInfo.rate_limit_per_min} req/menit.` : ''}
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canManage && mcpInfo && (
              <button
                type="button"
                role="switch"
                aria-checked={mcpInfo.workspace_enabled ?? mcpInfo.enabled}
                disabled={toggling}
                onClick={() =>
                  void onToggleEnabled(!(mcpInfo.workspace_enabled ?? mcpInfo.enabled))
                }
                className={`inline-flex items-center gap-2 rounded-lg border px-3 py-1.5 text-xs font-semibold transition-colors disabled:opacity-50 ${
                  mcpInfo.workspace_enabled ?? mcpInfo.enabled
                    ? 'border-emerald-300 bg-emerald-50 text-emerald-800 hover:bg-emerald-100 dark:border-emerald-800 dark:bg-emerald-950/40 dark:text-emerald-300'
                    : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300'
                }`}
              >
                <span
                  className={`inline-block h-2.5 w-2.5 rounded-full ${
                    mcpInfo.workspace_enabled ?? mcpInfo.enabled
                      ? 'bg-emerald-500'
                      : 'bg-slate-400'
                  }`}
                />
                {toggling
                  ? 'Menyimpan...'
                  : (mcpInfo.workspace_enabled ?? mcpInfo.enabled)
                    ? 'MCP Workspace: Aktif'
                    : 'MCP Workspace: Nonaktif'}
              </button>
            )}
            <button
              type="button"
              disabled={testing || (mcpInfo !== null && !mcpInfo.enabled)}
              onClick={() => void handleRunTest()}
              className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-700 disabled:opacity-50"
            >
              <Activity className="h-3.5 w-3.5" />
              {testing ? 'Menguji Koneksi...' : 'Uji Koneksi MCP'}
            </button>
          </div>
        </div>

        {mcpInfo && mcpInfo.server_enabled === false && (
          <div className="mt-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-300">
            Integrasi MCP dinonaktifkan secara global oleh konfigurasi server (MCP_ENABLED=false).
          </div>
        )}

        <div className="mt-3 flex flex-wrap items-center gap-2">
          <code className="flex-1 overflow-x-auto rounded-lg border border-slate-200 bg-white px-3 py-2 font-mono text-xs text-slate-900 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100">
            {endpointURL}
          </code>
          <button
            type="button"
            onClick={() => void handleCopy(endpointURL, 'url')}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-100 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200 dark:hover:bg-slate-800"
          >
            {copiedURL ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
            {copiedURL ? 'Tersalin' : 'Salin URL'}
          </button>
        </div>

        {testResult && (
          <div className="mt-3 flex items-start gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-800 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-300">
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />
            <div>
              <p className="font-semibold">{testResult.message}</p>
              <p className="mt-0.5 text-[11px]">
                Server: <span className="font-mono">{testResult.server_name}</span> v{testResult.server_version}
                {testResult.protocol_version ? ` • Protokol ${testResult.protocol_version}` : ''} •{' '}
                <strong>{testResult.tools_count} tools aktif</strong> • {testResult.resources_count} resource •{' '}
                {testResult.prompts_count} prompt
              </p>
            </div>
          </div>
        )}

        {testError && (
          <div className="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-900/60 dark:bg-red-950/40 dark:text-red-300">
            {testError}
          </div>
        )}
      </div>

      {/* Generator Konfigurasi Klien AI */}
      <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-700">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wide text-slate-700 dark:text-slate-300">
              <Terminal className="h-3.5 w-3.5" />
              Generator Konfigurasi Klien AI
            </h3>
            <p className="mt-0.5 text-xs text-slate-500">
              Tempel token PAT sementara di bawah untuk mengisi snippet secara otomatis, atau buat token baru di tab PAT.
            </p>
          </div>
          <button
            type="button"
            onClick={onGoToPatTab}
            className="text-xs font-medium text-blue-600 hover:underline dark:text-blue-400"
          >
            Kelola Token PAT &rarr;
          </button>
        </div>

        <input
          type="password"
          value={previewToken}
          onChange={(e) => setPreviewToken(e.target.value)}
          placeholder="Opsional: tempel PAT (rgk_live_...) untuk pratinjau & uji koneksi"
          aria-label="Token PAT pratinjau"
          className="w-full rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
        />

        <div className="flex flex-wrap gap-1.5 border-b border-slate-200 pb-2 dark:border-slate-700">
          {PRESET_TABS.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setPreset(item.id)}
              className={`rounded-lg px-2.5 py-1 text-xs font-medium ${
                preset === item.id
                  ? 'bg-blue-50 text-blue-700 dark:bg-blue-950/60 dark:text-blue-300'
                  : 'text-slate-600 hover:bg-slate-100 dark:text-slate-400 dark:hover:bg-slate-800'
              }`}
            >
              {item.label}
            </button>
          ))}
        </div>

        <div className="relative">
          <pre className="max-h-60 overflow-auto rounded-lg bg-slate-900 p-3 pr-24 font-mono text-[11px] leading-relaxed text-slate-100">
            {snippet}
          </pre>
          <button
            type="button"
            onClick={() => void handleCopy(snippet, 'snippet')}
            className="absolute right-2.5 top-2.5 inline-flex items-center gap-1 rounded-md bg-slate-800 px-2.5 py-1 text-[11px] font-medium text-slate-100 hover:bg-slate-700"
          >
            {copiedSnippet ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
            {copiedSnippet ? 'Tersalin' : 'Salin Konfigurasi'}
          </button>
        </div>
      </div>

      {/* Daftar Kemampuan & Scopes */}
      <div className="space-y-2">
        <div className="flex items-center gap-1.5">
          <Wrench className="h-3.5 w-3.5 text-slate-600 dark:text-slate-400" />
          <h3 className="text-xs font-bold uppercase tracking-wide text-slate-700 dark:text-slate-300">
            Daftar Kemampuan &amp; Scopes ({mcpInfo?.tools.length ?? 0})
          </h3>
        </div>
        <div className="max-h-64 overflow-auto rounded-xl border border-slate-200 dark:border-slate-700">
          <table className="w-full text-left text-xs">
            <thead className="sticky top-0 border-b border-slate-200 bg-slate-50 text-[11px] uppercase text-slate-500 dark:border-slate-700 dark:bg-slate-900">
              <tr>
                <th className="px-3 py-2">Nama Tool</th>
                <th className="px-3 py-2">Mode</th>
                <th className="px-3 py-2">Scopes Wajib</th>
                <th className="px-3 py-2">Deskripsi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {loading && !mcpInfo ? (
                <tr>
                  <td colSpan={4} className="px-3 py-5 text-center text-slate-500">
                    Memuat katalog tool MCP...
                  </td>
                </tr>
              ) : (mcpInfo?.tools ?? []).map((tool) => (
                <tr key={tool.name}>
                  <td className="whitespace-nowrap px-3 py-2 font-mono font-medium text-slate-900 dark:text-slate-100">
                    {tool.name}
                  </td>
                  <td className="px-3 py-2">
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase ${
                        tool.mode === 'read'
                          ? 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300'
                          : 'bg-indigo-100 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300'
                      }`}
                    >
                      {tool.mode === 'read' ? 'Baca' : 'Tulis'}
                    </span>
                  </td>
                  <td className="px-3 py-2 font-mono text-[11px] text-slate-600 dark:text-slate-400">
                    {tool.required_scopes.length > 0 ? tool.required_scopes.join(' / ') : 'PAT valid'}
                  </td>
                  <td className="px-3 py-2 text-slate-600 dark:text-slate-400">{tool.description}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Riwayat Akses MCP Terbaru */}
      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5">
            <ShieldCheck className="h-3.5 w-3.5 text-slate-600 dark:text-slate-400" />
            <h3 className="text-xs font-bold uppercase tracking-wide text-slate-700 dark:text-slate-300">
              Riwayat Akses MCP Terbaru
            </h3>
          </div>
          <button
            type="button"
            disabled={loading}
            onClick={() => void onRefresh()}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
          >
            <RefreshCw className={`h-3 w-3 ${loading ? 'animate-spin' : ''}`} />
            Muat Ulang
          </button>
        </div>

        <div className="overflow-x-auto rounded-xl border border-slate-200 dark:border-slate-700">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-slate-200 bg-slate-50 text-[11px] uppercase text-slate-500 dark:border-slate-700 dark:bg-slate-900">
              <tr>
                <th className="px-3 py-2">Waktu</th>
                <th className="px-3 py-2">Token / Pengguna</th>
                <th className="px-3 py-2">Tool</th>
                <th className="px-3 py-2">Status</th>
                <th className="px-3 py-2 text-right">Durasi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
              {loading && !mcpInfo ? (
                <tr>
                  <td colSpan={5} className="px-3 py-5 text-center text-slate-500">
                    Memuat riwayat akses MCP...
                  </td>
                </tr>
              ) : (mcpInfo?.audit_logs ?? []).length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-3 py-5 text-center text-slate-500">
                    Belum ada aktivitas pemanggilan MCP di workspace ini.
                  </td>
                </tr>
              ) : (
                (mcpInfo?.audit_logs ?? []).map((entry) => {
                  const badge = STATUS_BADGES[entry.status] ?? STATUS_BADGES.ok;
                  return (
                    <tr key={entry.id}>
                      <td className="whitespace-nowrap px-3 py-2 text-slate-500">
                        {new Date(entry.created_at).toLocaleString('id-ID')}
                      </td>
                      <td className="px-3 py-2">
                        <div className="font-medium text-slate-900 dark:text-slate-100">
                          {entry.token_name || entry.token_prefix || 'Token PAT'}
                        </div>
                        <div className="text-[11px] text-slate-500">
                          {entry.user_name || 'Pengguna'}
                        </div>
                      </td>
                      <td className="px-3 py-2 font-mono text-slate-700 dark:text-slate-300">
                        {entry.tool_name || entry.method}
                      </td>
                      <td className="px-3 py-2">
                        <span className={`inline-block rounded px-1.5 py-0.5 text-[10px] font-semibold ${badge.cls}`}>
                          {badge.label}
                        </span>
                        {entry.error_code && (
                          <span className="ml-1.5 font-mono text-[10px] text-slate-500">
                            ({entry.error_code})
                          </span>
                        )}
                      </td>
                      <td className="whitespace-nowrap px-3 py-2 text-right font-mono text-slate-600 dark:text-slate-400">
                        {entry.duration_ms} ms
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
