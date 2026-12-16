import type { MCPClientPreset, PATExpiryOption } from './Workspaces.types';

export interface PATScopeOption {
  value: string;
  label: string;
}

export interface PATScopePreset {
  id: string;
  label: string;
  description: string;
  scopes: string[];
}

export const PAT_SCOPE_OPTIONS: PATScopeOption[] = [
  { value: 'docs:read', label: 'Baca Dokumentasi' },
  { value: 'docs:write', label: 'Tulis Dokumentasi' },
  { value: 'tasks:read', label: 'Baca Tugas' },
  { value: 'tasks:write', label: 'Tulis Tugas' },
  { value: 'search:read', label: 'Cari Workspace' },
  { value: 'sprints:read', label: 'Baca Sprint' },
  { value: 'sprints:write', label: 'Kelola Sprint' },
  { value: 'git_ci:read', label: 'Baca Git & CI' },
  { value: 'projects:read', label: 'Baca Metadata Proyek' },
];

export const AI_PAT_PRESETS: PATScopePreset[] = [
  {
    id: 'ai-reader',
    label: 'AI Pembaca (Hanya Baca)',
    description: 'Aman untuk review PRD, analisis sprint, dan pemeriksaan status Git/CI tanpa mutasi.',
    scopes: ['docs:read', 'tasks:read', 'search:read', 'sprints:read', 'git_ci:read'],
  },
  {
    id: 'ai-assistant',
    label: 'Asisten AI Tugas & Dokumen',
    description: 'Izin penuh baca + tulis untuk membuat/memperbarui dokumen, task, komentar, dan sprint.',
    scopes: [
      'docs:read',
      'docs:write',
      'tasks:read',
      'tasks:write',
      'search:read',
      'sprints:read',
      'sprints:write',
      'git_ci:read',
    ],
  },
];

export const PAT_EXPIRY_OPTIONS: { value: PATExpiryOption; label: string }[] = [
  { value: '30d', label: '30 hari' },
  { value: '90d', label: '90 hari' },
  { value: '1y', label: '1 tahun' },
  { value: 'never', label: 'Tanpa Kedaluwarsa' },
];

/**
 * Converts a user-friendly expiry selection into an ISO-8601 timestamp or null.
 */
export function computePATExpiryISO(option: PATExpiryOption, now = new Date()): string | null {
  if (option === 'never') {
    return null;
  }
  const daysByOption: Record<Exclude<PATExpiryOption, 'never'>, number> = {
    '30d': 30,
    '90d': 90,
    '1y': 365,
  };
  const target = new Date(now.getTime() + daysByOption[option] * 24 * 60 * 60 * 1000);
  return target.toISOString();
}

export function resolveAPIBaseURL(apiBase?: string, origin?: string): string {
  const trimmedBase = apiBase?.trim().replace(/\/+$/, '');
  if (trimmedBase) {
    return trimmedBase;
  }
  const trimmedOrigin = origin?.trim().replace(/\/+$/, '');
  return trimmedOrigin || 'http://localhost:8080';
}

export function resolveMCPEndpointURL(
  endpointPath = '/mcp',
  apiBase?: string,
  origin?: string,
): string {
  const base = resolveAPIBaseURL(apiBase, origin);
  const normalizedPath = endpointPath.startsWith('/') ? endpointPath : `/${endpointPath}`;
  return `${base}${normalizedPath}`;
}

export function buildMCPClientConfigSnippet(
  preset: MCPClientPreset,
  endpointURL: string,
  apiBaseURL: string,
  token?: string,
): string {
  const resolvedToken = token?.trim() ? token.trim() : '<TOKEN_PAT_ANDA>';

  if (preset === 'streamable_http') {
    return [
      `Endpoint URL: ${endpointURL}`,
      `Transport: Streamable HTTP`,
      `Header: Authorization: Bearer ${resolvedToken}`,
      '',
      JSON.stringify(
        {
          type: 'mcp',
          server_label: 'rangka',
          server_url: endpointURL,
          headers: {
            Authorization: `Bearer ${resolvedToken}`,
          },
        },
        null,
        2,
      ),
    ].join('\n');
  }

  if (preset === 'ide_json') {
    return JSON.stringify(
      {
        mcpServers: {
          rangka: {
            url: endpointURL,
            headers: {
              Authorization: `Bearer ${resolvedToken}`,
            },
          },
        },
      },
      null,
      2,
    );
  }

  return JSON.stringify(
    {
      mcpServers: {
        rangka: {
          command: './server',
          args: ['mcp-stdio'],
          env: {
            RANGKA_API_URL: apiBaseURL,
            RANGKA_PAT: resolvedToken,
          },
        },
      },
    },
    null,
    2,
  );
}
