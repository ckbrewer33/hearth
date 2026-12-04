import { useToday } from '../../lib/dates';
import { send, useApi } from '../../lib/useApi';
import type { Person } from '../people/usePeople';

/** Matches Chore in internal/chores/chores.go. */
export type Chore = {
  id: number;
  personId: number;
  title: string;
  repeat: 'daily' | 'weekly' | 'once';
  /** 'weekly': bit 0 = Sunday ... bit 6 = Saturday. */
  weekdays: number;
  /** 'once': YYYY-MM-DD. */
  onDate: string | null;
};

export type NewChore = Omit<Chore, 'id'>;

/** One person's chores for a day (PersonDay in chores.go). */
export type PersonDay = {
  person: Person;
  chores: { id: number; title: string; done: boolean }[];
};

/** Today's chores for the wall, re-read every 30 seconds. */
export function useChoresToday() {
  const today = useToday();
  // When the date changes at midnight, the path changes and useApi loads the new day.
  const { data, error, run } = useApi<PersonDay[]>(`/api/chores/day?date=${today}`, 30_000);
  return {
    days: data,
    error,
    setDone: (id: number, done: boolean) => run(`/api/chores/${id}/done`, send('PUT', { date: today, done })),
  };
}

/** Every chore, for Settings. */
export function useChoreList() {
  const { data, error, run } = useApi<Chore[]>('/api/chores');
  return {
    chores: data,
    error,
    add: (chore: NewChore) => run('/api/chores', send('POST', chore)),
    remove: (id: number) => run(`/api/chores/${id}`, send('DELETE')),
  };
}

export const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

/** "Every day", "Mon, Wed, Fri", "Once, Sat Dec 6". */
export function describeRepeat(chore: Pick<Chore, 'repeat' | 'weekdays' | 'onDate'>): string {
  if (chore.repeat === 'daily') return 'Every day';
  if (chore.repeat === 'weekly') {
    if (chore.weekdays === 0b0111110) return 'Weekdays';
    if (chore.weekdays === 0b1000001) return 'Weekends';
    return WEEKDAYS.filter((_, i) => chore.weekdays & (1 << i)).join(', ');
  }
  const date = new Date(chore.onDate + 'T12:00:00');
  return 'Once, ' + date.toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' });
}
