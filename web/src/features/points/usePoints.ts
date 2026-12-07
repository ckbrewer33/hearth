import { send, useApi } from '../../lib/useApi';
import type { Person } from '../people/usePeople';

/** Matches Standing in internal/points/points.go. */
export type Standing = { person: Person; points: number };

/** Every kid's points, re-read every 30 seconds so a change on another screen shows up. */
export function usePoints() {
  const { data, error, run } = useApi<Standing[]>('/api/points', 30_000);
  return {
    standings: data,
    error,
    change: (personId: number, change: number) => run(`/api/points/${personId}`, send('POST', { change })),
    reset: () => run('/api/points', send('DELETE')),
  };
}
