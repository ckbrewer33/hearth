import { useToday } from '../../lib/dates';
import { send, useApi } from '../../lib/useApi';

/** Matches DayEvent in internal/calendar/calendar.go. */
export type CalendarEvent = {
  title: string;
  location?: string;
  allDay: boolean;
  /** All-day events: YYYY-MM-DD (end is the day after the last day). Others: a local date-time. */
  start: string;
  end: string;
  /** The calendar's name. */
  calendar: string;
  /** The person's colour if the calendar is someone's, else the calendar's own. */
  color: string;
  personId?: number;
  /** Began on an earlier day. */
  fromEarlier?: boolean;
  /** Goes on past this day. */
  continues?: boolean;
};

export type CalendarDay = { date: string; events: CalendarEvent[] };

export type CalendarStatus = {
  connected: boolean;
  hasCalendars: boolean;
  syncedAt?: string;
  problem?: string;
};

export type CalendarData = CalendarStatus & { days: CalendarDay[] };

/** The next few days for the wall. The server syncs with Google every 5 minutes; this re-reads every minute. */
export function useCalendar(days = 5) {
  const today = useToday(); // a new date at midnight makes a new path, so it reloads
  const { data, error } = useApi<CalendarData>(`/api/calendar/events?from=${today}&days=${days}`, 60_000);
  return { calendar: data, error };
}

/** A Google calendar offered in Settings (calendarChoice in calendar.go). */
export type CalendarChoice = {
  id: string;
  name: string;
  color: string;
  primary: boolean;
  shown: boolean;
  personId?: number;
};

export type CalendarSource = { id: string; name: string; color: string; personId?: number };

export function useCalendarChoices() {
  const { data, error, reload, run } = useApi<CalendarChoice[]>('/api/calendar/calendars');
  return {
    choices: data,
    error,
    reload,
    save: (sources: CalendarSource[]) => run('/api/calendar/sources', send('PUT', sources)),
  };
}
