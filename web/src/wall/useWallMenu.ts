import { send, useApi } from '../lib/useApi';

/** Which pages the wall's menu hides (internal/wall). */
export function useWallMenu(refreshMs: number | null = null) {
  const { data, error, run } = useApi<{ hidden: string[] }>('/api/wall/menu', refreshMs);
  return {
    // Until it loads, or if it can't, every page shows: better too much than a missing page.
    hidden: data?.hidden ?? [],
    loaded: data !== null,
    error,
    setHidden: (hidden: string[]) => run('/api/wall/menu', send('PUT', { hidden })),
  };
}
