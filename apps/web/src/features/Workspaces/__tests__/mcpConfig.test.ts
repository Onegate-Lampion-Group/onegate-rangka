import { describe, expect, it } from 'vitest';
import {
  AI_PAT_PRESETS,
  PAT_SCOPE_OPTIONS,
  buildMCPClientConfigSnippet,
  computePATExpiryISO,
  resolveAPIBaseURL,
  resolveMCPEndpointURL,
} from '../mcpConfig';

describe('mcpConfig helpers', () => {
  it('computes PAT expiry ISO dates accurately and supports never', () => {
    const base = new Date('2026-12-16T00:00:00.000Z');
    expect(computePATExpiryISO('30d', base)).toBe('2027-01-15T00:00:00.000Z');
    expect(computePATExpiryISO('90d', base)).toBe('2027-03-16T00:00:00.000Z');
    expect(computePATExpiryISO('1y', base)).toBe('2027-12-16T00:00:00.000Z');
    expect(computePATExpiryISO('never', base)).toBeNull();
  });

  it('defines AI presets with valid scope values', () => {
    const allowed = new Set(PAT_SCOPE_OPTIONS.map((o) => o.value));
    expect(AI_PAT_PRESETS.length).toBeGreaterThanOrEqual(2);
    for (const preset of AI_PAT_PRESETS) {
      expect(preset.scopes.length).toBeGreaterThan(0);
      for (const sc of preset.scopes) {
        expect(allowed.has(sc)).toBe(true);
      }
    }
    const reader = AI_PAT_PRESETS.find((p) => p.id === 'ai-reader');
    expect(reader?.scopes).toEqual([
      'docs:read',
      'tasks:read',
      'search:read',
      'sprints:read',
      'git_ci:read',
    ]);
  });

  it('resolves endpoint URLs and builds client config snippets', () => {
    const apiBase = resolveAPIBaseURL('http://localhost:8080/', 'http://localhost:5173');
    expect(apiBase).toBe('http://localhost:8080');

    const endpoint = resolveMCPEndpointURL('/mcp', 'http://localhost:8080/', 'http://localhost:5173');
    expect(endpoint).toBe('http://localhost:8080/mcp');

    const httpSnippet = buildMCPClientConfigSnippet('streamable_http', endpoint, apiBase);
    expect(httpSnippet).toContain('http://localhost:8080/mcp');
    expect(httpSnippet).toContain('Authorization: Bearer <TOKEN_PAT_ANDA>');

    const ideJson = JSON.parse(
      buildMCPClientConfigSnippet('ide_json', endpoint, apiBase, 'rgk_live_secret'),
    ) as { mcpServers: { rangka: { url: string; headers: { Authorization: string } } } };
    expect(ideJson.mcpServers.rangka.url).toBe('http://localhost:8080/mcp');
    expect(ideJson.mcpServers.rangka.headers.Authorization).toBe('Bearer rgk_live_secret');

    const stdioJson = JSON.parse(
      buildMCPClientConfigSnippet('stdio_bridge', endpoint, apiBase, 'rgk_live_secret'),
    ) as {
      mcpServers: {
        rangka: { command: string; args: string[]; env: { RANGKA_API_URL: string; RANGKA_PAT: string } };
      };
    };
    expect(stdioJson.mcpServers.rangka.command).toBe('./server');
    expect(stdioJson.mcpServers.rangka.args).toEqual(['mcp-stdio']);
    expect(stdioJson.mcpServers.rangka.env.RANGKA_API_URL).toBe('http://localhost:8080');
    expect(stdioJson.mcpServers.rangka.env.RANGKA_PAT).toBe('rgk_live_secret');
  });
});
