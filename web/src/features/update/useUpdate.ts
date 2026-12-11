import { useEffect, useState } from 'react';
import { api, errorMessage } from '../../lib/api';
import { send, useApi } from '../../lib/useApi';

/**
 * The release a build came from, as plain x.x.x, for showing to people:
 * "v1.0.0" and the builds made after it ("v1.0.0-3-gabc1234", "v1.0.0-dirty")
 * all show as 1.0.0. Only for display: the wall and the updater go by the full
 * build name. `make dev` builds aren't stamped with a release.
 */
export function releaseNumber(build: string | undefined) {
  if (!build) return '';
  return /^v(\d+\.\d+\.\d+)/.exec(build)?.[1] ?? 'development build';
}

/** Matches Status in internal/update/update.go. */
export type UpdateStatus = {
  version: string;
  enabled: boolean;
  disabled?: string;
  auto: boolean;
  latest?: string;
  notesUrl?: string;
  available: boolean;
  checkedAt?: string;
  error?: string;
  failing?: string;
  installing: boolean;
};

/**
 * Hearth's own version and what GitHub last said, plus the parents' actions.
 * The GET never calls GitHub, so polling it is cheap.
 */
export function useUpdate() {
  const { data, error, reload, run } = useApi<UpdateStatus>('/api/update', 3_000);
  const [busy, setBusy] = useState<'checking' | 'installing' | null>(null);
  // After "Update now" succeeds, Hearth restarts: the status can't load for a
  // few seconds, then it comes back with a new version. This holds the version
  // being installed, because the restarted Hearth hasn't asked GitHub yet.
  const [restarting, setRestarting] = useState<{ from: string; to: string } | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  // Back on a new version: reload, so this page is the new version's page too.
  // (useAutoReload would also, but only within 30 seconds.)
  useEffect(() => {
    if (restarting && data && data.version !== restarting.from) window.location.reload();
  }, [restarting, data]);

  async function act(kind: 'checking' | 'installing', path: string) {
    setBusy(kind);
    setProblem(null);
    try {
      await api(path, send('POST'));
      if (kind === 'installing' && data) setRestarting({ from: data.version, to: data.latest ?? 'the update' });
      else await reload();
    } catch (err) {
      setProblem(errorMessage(err));
    } finally {
      setBusy(null);
    }
  }

  return {
    status: data,
    // While restarting the server is briefly unreachable; that's expected, not an error.
    error: restarting ? null : (problem ?? error),
    busy,
    restarting: restarting?.to ?? null,
    check: () => act('checking', '/api/update/check'),
    install: () => act('installing', '/api/update/install'),
    setAuto: (auto: boolean) => run('/api/update/settings', send('PUT', { auto })),
  };
}
