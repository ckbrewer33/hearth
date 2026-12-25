import { useToday } from '../../lib/dates';
import { send, useApi } from '../../lib/useApi';
import type { Person } from '../people/usePeople';

/** Matches Chore in internal/chores/chores.go. */
export type Chore = {
  id: number;
  title: string;
  /** Who it belongs to. For 'turns', in turn order. */
  people: number[];
  /** 'each': everyone listed does it. 'turns': one of them each day it's due. */
  share: 'each' | 'turns';
  repeat: 'daily' | 'weekly' | 'once';
  /** 'weekly': bit 0 = Sunday ... bit 6 = Saturday. */
  weekdays: number;
  /** 'once': YYYY-MM-DD. */
  onDate: string | null;
  /** 'turns': whose turn it is today (or the next day it's due), and after that. */
  turnNow?: number;
  turnNext?: number;
};

export type ChoreFields = Pick<Chore, 'title' | 'people' | 'share' | 'repeat' | 'weekdays' | 'onDate'>;

/** One person's chores for a day (PersonDay in chores.go). */
export type PersonDay = {
  person: Person;
  /** turns: it's this person's turn at a chore they share. */
  chores: { id: number; title: string; done: boolean; turns?: boolean }[];
};

/** They had something to do that day, and it's all ticked. */
export function allDone({ chores }: PersonDay): boolean {
  return chores.length > 0 && chores.every((c) => c.done);
}

/** Today's chores for the wall, re-read every 30 seconds. */
export function useChoresToday() {
  const today = useToday();
  // When the date changes at midnight, the path changes and useApi loads the new day.
  const { data, error, run } = useApi<PersonDay[]>(`/api/chores/day?date=${today}`, 30_000);
  return {
    days: data,
    error,
    setDone: (choreId: number, personId: number, done: boolean) =>
      run(`/api/chores/${choreId}/done`, send('PUT', { date: today, personId, done })),
  };
}

/** Every chore, for Settings. */
export function useChoreList() {
  const { data, error, run } = useApi<Chore[]>('/api/chores');
  return {
    chores: data,
    error,
    add: (chore: ChoreFields) => run('/api/chores', send('POST', chore)),
    update: (id: number, chore: ChoreFields) => run(`/api/chores/${id}`, send('PUT', chore)),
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
