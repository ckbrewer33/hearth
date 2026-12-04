import { useCallback, useEffect, useState } from 'react';
import { api, errorMessage } from '../../lib/api';
import { useInterval } from '../../lib/useInterval';

/** Matches Item in internal/grocery/grocery.go. */
export type GroceryItem = {
  id: number;
  name: string;
  done: boolean;
  createdAt: string;
  doneAt: string | null;
};

/** Re-read the list this often, so items added from a phone show up on the wall. */
const REFRESH_MS = 10_000;

/**
 * The grocery list's data and actions, kept apart from how the card looks.
 * Every change asks the server first, then re-reads the list, so the screen
 * always shows what's in the database.
 */
export function useGroceryItems() {
  const [items, setItems] = useState<GroceryItem[] | null>(null); // null = still loading
  const [error, setError] = useState<string | null>(null);

  // useCallback keeps the same function between renders, so it's safe to
  // list as an effect dependency below (otherwise the effect would re-run every render).
  const refresh = useCallback(async () => {
    try {
      setItems(await api<GroceryItem[]>('/api/grocery/items'));
      setError(null);
    } catch (err) {
      setError(errorMessage(err));
    }
  }, []);

  useEffect(() => {
    void refresh(); // load once when the card first appears
  }, [refresh]);
  useInterval(refresh, REFRESH_MS);

  async function change(path: string, init: RequestInit) {
    try {
      await api(path, init);
    } catch (err) {
      setError(errorMessage(err));
      return;
    }
    await refresh();
  }

  return {
    items,
    error,
    add: (name: string) =>
      change('/api/grocery/items', { method: 'POST', body: JSON.stringify({ name }) }),
    setDone: (id: number, done: boolean) =>
      change(`/api/grocery/items/${id}`, { method: 'PATCH', body: JSON.stringify({ done }) }),
    remove: (id: number) => change(`/api/grocery/items/${id}`, { method: 'DELETE' }),
    clearDone: () => change('/api/grocery/done', { method: 'DELETE' }),
  };
}
