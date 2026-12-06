import { useState } from 'react';
import { Avatar } from '../../components/Avatar';
import { localDate } from '../../lib/dates';
import { useInterval } from '../../lib/useInterval';
import type { Person } from '../people/usePeople';
import type { CalendarData, CalendarEvent } from './useCalendar';
import './calendar.css';

/** Most events shown for one day; the rest become "+3 more", so later days stay on screen. */
const PER_DAY = 6;

type Props = {
  calendar: CalendarData | null;
  people: Person[] | null;
  error: string | null;
};

/** The next few days as an agenda, today first. Finished events fade. */
export function CalendarWidget({ calendar, people, error }: Props) {
  const now = useNow();

  return (
    <section className="card calendar">
      <header className="card-header">
        <h2>Calendar</h2>
        {calendar?.problem && <span className="card-meta calendar-stale">Not updating</span>}
      </header>
      {error && <p className="card-error">{error}</p>}
      {calendar && !calendar.hasCalendars && (
        <p className="card-empty">
          {calendar.connected ? 'Choose calendars to show in Settings.' : 'Connect Google Calendar in Settings.'}
        </p>
      )}
      {calendar?.hasCalendars && (
        <div className="calendar-days">
          {calendar.days.map((day) => (
            <section key={day.date} className="calendar-day">
              <h3>{dayLabel(day.date)}</h3>
              {day.events.length === 0 ? (
                <p className="calendar-nothing">Nothing planned</p>
              ) : (
                <ul>
                  {day.events.slice(0, day.events.length > PER_DAY ? PER_DAY - 1 : PER_DAY).map((event, i) => {
                    const person = people?.find((p) => p.id === event.personId);
                    return (
                      <li key={i} className={isOver(event, now) ? 'calendar-event is-over' : 'calendar-event'}>
                        <span className="calendar-time">{timeLabel(event)}</span>
                        <span className="calendar-bar" style={{ background: event.color }} />
                        <span className="calendar-title">{event.title}</span>
                        {person && <Avatar name={person.name} color={person.color} size={48} />}
                      </li>
                    );
                  })}
                  {day.events.length > PER_DAY && (
                    <li className="calendar-more">+{day.events.length - PER_DAY + 1} more</li>
                  )}
                </ul>
              )}
            </section>
          ))}
        </div>
      )}
    </section>
  );
}

/** The current time, updated every minute. */
export function useNow() {
  const [now, setNow] = useState(() => Date.now());
  useInterval(() => setNow(Date.now()), 60_000);
  return now;
}

export function isOver(event: CalendarEvent, now: number) {
  if (event.allDay) return false; // all-day events last until the day ends
  return new Date(event.end).getTime() <= now;
}

export function timeLabel(event: CalendarEvent) {
  if (event.allDay || (event.fromEarlier && event.continues)) return 'All day';
  if (event.fromEarlier) return `Until ${clock(event.end)}`;
  return clock(event.start);
}

/** "3:30 PM" or "15:30", as this device's language prefers. */
export function clock(dateTime: string) {
  return new Date(dateTime).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}

function dayLabel(isoDate: string) {
  const today = new Date();
  const tomorrow = new Date();
  tomorrow.setDate(today.getDate() + 1);
  if (isoDate === localDate(today)) return 'Today';
  if (isoDate === localDate(tomorrow)) return 'Tomorrow';
  return new Date(isoDate + 'T12:00:00').toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' });
}
