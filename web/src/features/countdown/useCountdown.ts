import { send, useApi } from '../../lib/useApi';

/** Matches Event in internal/countdown/countdown.go. */
export type Countdown = {
  id: number;
  name: string;
  /** YYYY-MM-DD as entered; for a yearly one, any year (a birth date works). */
  date: string;
  yearly: boolean;
  /** YYYY-MM-DD of the day being counted down to: for a yearly one, its next anniversary. */
  next: string;
  /** 0 is today; below 0 means a one-off has passed. */
  daysLeft: number;
};

export type CountdownInput = Pick<Countdown, 'name' | 'date' | 'yearly'>;

/**
 * Every countdown, soonest first (passed ones last). The server counts the
 * days, so re-reading every few minutes is what moves the numbers on at midnight.
 */
export function useCountdown(refreshMs: number | null = null) {
  const { data, error, run } = useApi<Countdown[]>('/api/countdown', refreshMs);
  return {
    countdowns: data,
    /** The ones still to come, soonest first. */
    upcoming: data?.filter((c) => c.daysLeft >= 0) ?? null,
    error,
    add: (input: CountdownInput) => run('/api/countdown', send('POST', input)),
    update: (id: number, input: CountdownInput) => run(`/api/countdown/${id}`, send('PUT', input)),
    remove: (id: number) => run(`/api/countdown/${id}`, send('DELETE')),
  };
}

/** "Today!", "Tomorrow" or "12 days". */
export function daysText(daysLeft: number): string {
  if (daysLeft === 0) return 'Today!';
  if (daysLeft === 1) return 'Tomorrow';
  return `${daysLeft} days`;
}

/** "Sunday, July 4" for a YYYY-MM-DD date (with the year when it isn't this one). */
export function longDate(isoDate: string): string {
  const date = new Date(isoDate + 'T12:00:00');
  const thisYear = date.getFullYear() === new Date().getFullYear();
  return date.toLocaleDateString([], {
    weekday: 'long',
    month: 'long',
    day: 'numeric',
    year: thisYear ? undefined : 'numeric',
  });
}
