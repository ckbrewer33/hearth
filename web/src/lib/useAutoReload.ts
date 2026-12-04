import { useEffect, useRef } from 'react';
import { api } from './api';
import { useInterval } from './useInterval';

/**
 * Reloads the page when the server reports a new version, so `make deploy`
 * reaches the kiosk without anyone touching it. While the server is down
 * (restarting, rebooting) the checks fail quietly and the page stays up.
 */
export function useAutoReload(everyMs = 30_000) {
  const seen = useRef<string | null>(null);

  async function check() {
    try {
      const { version } = await api<{ version: string }>('/api/version');
      if (seen.current === null) seen.current = version;
      else if (seen.current !== version) window.location.reload();
    } catch {
      // Server unreachable: try again next time.
    }
  }

  useEffect(() => {
    void check();
  }, []);
  useInterval(check, everyMs);
}
