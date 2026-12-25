import { useEffect, useRef } from 'react';
import { api } from './api';
import { useInterval } from './useInterval';

/** Work to finish before the wall reloads itself, such as saving a drawing. */
export const beforeReload = new Set<() => Promise<unknown>>();

/** The wall doesn't wait longer than this, so stuck work can't keep it on an old version. */
const MAX_WAIT_MS = 10_000;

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
      else if (seen.current !== version) {
        const work = Promise.all([...beforeReload].map((finish) => finish()));
        await Promise.race([work, new Promise((resolve) => setTimeout(resolve, MAX_WAIT_MS))]);
        window.location.reload();
      }
    } catch {
      // Server unreachable: try again next time.
    }
  }

  useEffect(() => {
    void check();
  }, []);
  useInterval(check, everyMs);
}
