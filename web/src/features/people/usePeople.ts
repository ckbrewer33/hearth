import { send, useApi } from '../../lib/useApi';

/** Matches Person in internal/people/people.go. */
export type Person = { id: number; name: string; color: string };

/** Colours offered when adding someone: distinct from each other, and readable under white initials. */
export const PERSON_COLORS = [
  '#d9467a', '#3a7bd5', '#2fa36b', '#e08a1e', '#8a5cc7',
  '#d64545', '#1f9eb3', '#b8941a', '#6b7a8f', '#c2569b',
];

export function usePeople(refreshMs: number | null = null) {
  const { data: people, error, run } = useApi<Person[]>('/api/people', refreshMs);

  return {
    people,
    error,
    add: (name: string, color: string) => run('/api/people', send('POST', { name, color })),
    update: (id: number, change: Partial<Pick<Person, 'name' | 'color'>>) =>
      run(`/api/people/${id}`, send('PATCH', change)),
    remove: (id: number) => run(`/api/people/${id}`, send('DELETE')),
  };
}
