import { Avatar } from '../../components/Avatar';
import { SampleTag } from '../../components/SampleTag';
import type { Person } from '../people/samplePeople';
import './calendar.css';

export type CalendarEvent = {
  id: string;
  title: string;
  /** Local date, YYYY-MM-DD. */
  date: string;
  /** "15:30", or null for an all-day event. */
  time: string | null;
  people: Person[];
};

/** The next few days as an agenda, today first. */
export function CalendarWidget({ events, sample = false }: { events: CalendarEvent[]; sample?: boolean }) {
  const days = groupByDate(events);

  return (
    <section className="card calendar">
      <header className="card-header">
        <h2>Calendar</h2>
        {sample && <SampleTag />}
      </header>
      <div className="calendar-days">
        {days.map(([date, dayEvents]) => (
          <section key={date} className="calendar-day">
            <h3>{dayLabel(date)}</h3>
            {dayEvents.length === 0 ? (
              <p className="card-empty">Nothing planned</p>
            ) : (
              <ul>
                {dayEvents.map((event) => (
                  <li key={event.id} className="calendar-event">
                    <span className="calendar-time">{event.time ? formatTime(event.time) : 'All day'}</span>
                    <span
                      className="calendar-bar"
                      style={{ background: event.people[0]?.color ?? 'var(--accent)' }}
                    />
                    <span className="calendar-title">{event.title}</span>
                    <span className="calendar-people">
                      {event.people.map((p) => (
                        <Avatar key={p.id} name={p.name} color={p.color} size={48} />
                      ))}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        ))}
      </div>
    </section>
  );
}

function groupByDate(events: CalendarEvent[]): [string, CalendarEvent[]][] {
  const byDate = new Map<string, CalendarEvent[]>();
  for (const event of events) {
    byDate.set(event.date, [...(byDate.get(event.date) ?? []), event]);
  }
  return [...byDate.entries()].sort(([a], [b]) => a.localeCompare(b));
}

function dayLabel(isoDate: string) {
  const today = new Date().toLocaleDateString('en-CA');
  const tomorrow = new Date(Date.now() + 86_400_000).toLocaleDateString('en-CA');
  if (isoDate === today) return 'Today';
  if (isoDate === tomorrow) return 'Tomorrow';
  return new Date(isoDate + 'T12:00:00').toLocaleDateString([], { weekday: 'long', month: 'short', day: 'numeric' });
}

function formatTime(hhmm: string) {
  const [h, m] = hhmm.split(':').map(Number);
  return new Date(2000, 0, 1, h, m).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
}
