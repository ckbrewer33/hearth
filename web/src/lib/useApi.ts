import { useCallback, useEffect, useRef, useState } from 'react';
import { api, errorMessage } from './api';
import { useInterval } from './useInterval';

/**
 * Loads JSON from a GET endpoint, and optionally re-loads it every
 * `refreshMs` so the wall picks up changes made on other devices.
 *
 * `data` is null until the first load finishes. `run` performs a change
 * (POST, PATCH, DELETE...) and then re-loads, so the screen always shows what
 * the server holds. Every feature's data hook is built on this.
 */
export function useApi<T>(path: string, refreshMs: number | null = null) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  // The path asked for most recently. A slow answer for an older path (paging
  // quickly through months, say) is dropped rather than shown over the new one.
  // useRef is a value that survives re-renders without causing one.
  const latest = useRef(path);
  latest.current = path;

  // useCallback keeps the same function between renders (until `path`
  // changes), so it's safe to list as an effect dependency below.
  const reload = useCallback(async () => {
    try {
      const result = await api<T>(path);
      if (latest.current !== path) return;
      setData(result);
      setError(null);
    } catch (err) {
      if (latest.current === path) setError(errorMessage(err));
    }
  }, [path]);

  useEffect(() => {
    void reload();
  }, [reload]);
  useInterval(reload, refreshMs);

  /** Sends a change, then re-loads. Resolves to false (and shows the error) if it failed. */
  async function run(changePath: string, init: RequestInit): Promise<boolean> {
    try {
      await api(changePath, init);
    } catch (err) {
      setError(errorMessage(err));
      return false;
    }
    await reload();
    return true;
  }

  return { data, error, reload, run };
}

/** Shorthand for a JSON request body. */
export const send = (method: string, body?: unknown): RequestInit => ({
  method,
  body: body === undefined ? undefined : JSON.stringify(body),
});
