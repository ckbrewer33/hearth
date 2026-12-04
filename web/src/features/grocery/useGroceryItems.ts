import { send, useApi } from '../../lib/useApi';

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

/** The grocery list's data and actions, kept apart from how the card looks. */
export function useGroceryItems() {
  const { data: items, error, run } = useApi<GroceryItem[]>('/api/grocery/items', REFRESH_MS);

  return {
    items,
    error,
    add: (name: string) => run('/api/grocery/items', send('POST', { name })),
    setDone: (id: number, done: boolean) => run(`/api/grocery/items/${id}`, send('PATCH', { done })),
    remove: (id: number) => run(`/api/grocery/items/${id}`, send('DELETE')),
    clearDone: () => run('/api/grocery/done', send('DELETE')),
  };
}
