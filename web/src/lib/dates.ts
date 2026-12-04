import { useState } from 'react';
import { useInterval } from './useInterval';

/** A date as YYYY-MM-DD in this device's time zone (the household's, on the wall). */
export function localDate(date = new Date()): string {
  return date.toLocaleDateString('en-CA'); // the en-CA locale happens to format as YYYY-MM-DD
}

/** Today's date, updating itself after midnight. */
export function useToday(): string {
  const [today, setToday] = useState(localDate);
  useInterval(() => setToday(localDate()), 60_000);
  return today;
}

/** "Mon", "Tue"... for a YYYY-MM-DD date. */
export function weekdayShort(isoDate: string): string {
  return new Date(isoDate + 'T12:00:00').toLocaleDateString([], { weekday: 'short' });
}
