import { useCallback, useEffect, useState } from 'react';
import { apiFetch } from '../../lib/api';

interface GitInt {
  id: string;
  provider: string;
  repo_full_name: string;
}

interface CIInt {
  id: string;
  provider: string;
  base_url: string;
  external_repo_id: string;
}

export interface IntegrationSettingsProps {
  projectId: string;
}

export function IntegrationSettings({ projectId }: IntegrationSettingsProps) {
  const [gitList, setGitList] = useState<GitInt[]>([]);
  const [ciList, setCiList] = useState<CIInt[]>([]);

  const [gitProvider, setGitProvider] = useState('github');
  const [repoName, setRepoName] = useState('');
  const [gitSecret, setGitSecret] = useState('');

  const [ciBaseURL, setCiBaseURL] = useState('https://ci.domain.com');
  const [ciRepoID, setCiRepoID] = useState('');
  const [ciToken, setCiToken] = useState('');
  const [ciSecret, setCiSecret] = useState('');

  const load = useCallback(async () => {
    const res = await apiFetch<{ git: GitInt[]; ci: CIInt[] }>(
      `/api/v1/projects/${projectId}/integrations`,
    );
    setGitList(res.git);
    setCiList(res.ci);
  }, [projectId]);

  useEffect(() => {
    void load();
  }, [load]);

  const saveGit = async (e: React.FormEvent) => {
    e.preventDefault();
    await apiFetch(`/api/v1/projects/${projectId}/integrations/git`, {
      method: 'POST',
      body: JSON.stringify({
        provider: gitProvider,
        repo_full_name: repoName,
        webhook_secret: gitSecret,
      }),
    });
    setRepoName('');
    setGitSecret('');
    await load();
  };

  const saveCI = async (e: React.FormEvent) => {
    e.preventDefault();
    await apiFetch(`/api/v1/projects/${projectId}/integrations/ci`, {
      method: 'POST',
      body: JSON.stringify({
        provider: 'woodpecker',
        base_url: ciBaseURL,
        external_repo_id: ciRepoID,
        api_token: ciToken,
        webhook_secret: ciSecret,
      }),
    });
    setCiRepoID('');
    setCiToken('');
    setCiSecret('');
    await load();
  };

  return (
    <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
      <div className="rounded-xl border border-slate-200 bg-white p-5">
        <h3 className="text-base font-bold text-slate-900">Integrasi Git (GitHub / GitLab)</h3>
        <form onSubmit={(e) => void saveGit(e)} className="mt-4 space-y-3 text-sm">
          <select
            value={gitProvider}
            onChange={(e) => setGitProvider(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          >
            <option value="github">GitHub</option>
            <option value="gitlab">GitLab</option>
          </select>
          <input
            type="text"
            required
            placeholder="org/nama-repo"
            value={repoName}
            onChange={(e) => setRepoName(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <input
            type="password"
            required
            placeholder="Webhook Secret"
            value={gitSecret}
            onChange={(e) => setGitSecret(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <button
            type="submit"
            className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800"
          >
            Simpan Integrasi Git
          </button>
        </form>
        <div className="mt-4 space-y-1 text-xs text-slate-600">
          {gitList.map((g) => (
            <div key={g.id} className="rounded bg-slate-50 px-2.5 py-1.5">
              {g.provider}: <strong>{g.repo_full_name}</strong>
            </div>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-slate-200 bg-white p-5">
        <h3 className="text-base font-bold text-slate-900">Integrasi Woodpecker CI</h3>
        <form onSubmit={(e) => void saveCI(e)} className="mt-4 space-y-3 text-sm">
          <input
            type="url"
            required
            placeholder="https://ci.domain.com"
            value={ciBaseURL}
            onChange={(e) => setCiBaseURL(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <input
            type="text"
            required
            placeholder="External Repo ID (mis. 42)"
            value={ciRepoID}
            onChange={(e) => setCiRepoID(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <input
            type="password"
            required
            placeholder="Woodpecker API Token"
            value={ciToken}
            onChange={(e) => setCiToken(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <input
            type="password"
            placeholder="Webhook Secret"
            value={ciSecret}
            onChange={(e) => setCiSecret(e.target.value)}
            className="w-full rounded-lg border border-slate-300 px-3 py-2"
          />
          <button
            type="submit"
            className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800"
          >
            Simpan Integrasi CI
          </button>
        </form>
        <div className="mt-4 space-y-1 text-xs text-slate-600">
          {ciList.map((c) => (
            <div key={c.id} className="rounded bg-slate-50 px-2.5 py-1.5">
              {c.provider} ({c.base_url}) &bull; Repo #{c.external_repo_id}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
