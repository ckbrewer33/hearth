import { useState } from 'react';
import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import { localDate, useToday } from '../../lib/dates';
import { usePeople, type Person } from '../people/usePeople';
import { isOver, timeLabel, useNow } from './CalendarWidget';
import { useCalendarRange, type CalendarDay, type CalendarEvent } from './useCalendar';
import './calendar.css';

type View = 'day' | 'week' | 'month';

/** Events shown in one month square before "+2 more". */
const PER_SQUARE = 3;

/**
 * The calendar on its own page: a day, a week or a month, paging back and
 * forward to any date. Tap a day in the month to see it on its own.
 */
export function CalendarPage() {
  const today = useToday();
  const [view, setView] = useState<View>('week');
  // A date inside the shown day, week or month. Unset means today, so a wall
  // left on this page moves on at midnight.
  const [picked, setAnchor] = useState<string | null>(null);
  const anchor = picked ?? today;
  const { from, days } = range(view, anchor);
  const { calendar, error } = useCalendarRange(from, days);
  const { people } = usePeople(5 * 60_000);

  // Built from the previous value, so quick taps each count.
  const step = (n: number) =>
    setAnchor((prev) => {
      const at = prev ?? today;
      return view === 'month' ? addMonths(at, n) : addDays(at, n * (view === 'week' ? 7 : 1));
    });
  const openDay = (date: string) => (setAnchor(date), setView('day'));

  return (
    <section className="calendar-page">
      <header className="calendar-page-header">
        <button type="button" className="calendar-page-step" aria-label="Earlier" onClick={() => step(-1)}>
          <Icon name="chevronLeft" size={52} />
        </button>
        <button type="button" className="calendar-page-step" aria-label="Later" onClick={() => step(1)}>
          <Icon name="chevronRight" size={52} />
        </button>
        <h1>{title(view, anchor, from, days)}</h1>
        {calendar?.problem && <span className="calendar-page-problem">{calendar.problem}</span>}
        <button type="button" className="calendar-page-today" disabled={inRange(today, from, days)} onClick={() => setAnchor(null)}>
          Today
        </button>
        <div className="segmented" role="group" aria-label="View">
          {(['day', 'week', 'month'] as const).map((v) => (
            <button key={v} type="button" aria-pressed={view === v} onClick={() => setView(v)}>
              {v[0].toUpperCase() + v.slice(1)}
            </button>
          ))}
        </div>
      </header>

      {error && <p className="card-error">{error}</p>}
      {calendar && !calendar.hasCalendars && (
        <p className="calendar-page-empty">
          {calendar.connected ? 'Choose calendars to show in Settings → Calendar.' : 'Connect Google Calendar in Settings → Google.'}
        </p>
      )}
      {/* Only show the days once they match what's asked for, so paging never flashes last month's events. */}
      {calendar?.hasCalendars && calendar.days[0]?.date === from && calendar.days.length === days && (
        <>
          {view === 'day' && <DayView day={calendar.days[0]} people={people} />}
          {view === 'week' && <WeekView days={calendar.days} people={people} today={today} />}
          {view === 'month' && <MonthView days={calendar.days} month={anchor.slice(0, 7)} today={today} onOpen={openDay} />}
        </>
      )}
    </section>
  );
}

function DayView({ day, people }: { day: CalendarDay; people: Person[] | null }) {
  const now = useNow();
  return (
    <div className="card calendar-dayview">
      {day.events.length === 0 && <p className="card-empty">Nothing planned.</p>}
      <ul>
        {day.events.map((event, i) => {
          const person = people?.find((p) => p.id === event.personId);
          return (
            <li key={i} className={isOver(event, now) ? 'calendar-event is-over' : 'calendar-event'}>
              <span className="calendar-time">{timeLabel(event)}</span>
              <span className="calendar-bar" style={{ background: event.color }} />
              <span className="calendar-title">
                {event.title}
                {event.location && <span className="calendar-location">{event.location}</span>}
              </span>
              {person && <Avatar name={person.name} color={person.color} size={56} />}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function WeekView({ days, people, today }: { days: CalendarDay[]; people: Person[] | null; today: string }) {
  const now = useNow();
  return (
    <div className="calendar-week">
      {days.map((day) => (
        <section key={day.date} className={day.date === today ? 'card calendar-weekday is-today' : 'card calendar-weekday'}>
          <h2>
            <span>{parse(day.date).toLocaleDateString([], { weekday: 'short' })}</span>
            {parse(day.date).getDate()}
          </h2>
          <ul>
            {day.events.map((event, i) => {
              const person = people?.find((p) => p.id === event.personId);
              return (
                <li key={i} className={isOver(event, now) ? 'calendar-chip is-over' : 'calendar-chip'} style={{ borderColor: event.color }}>
                  <span className="calendar-chip-time">{timeLabel(event)}</span>
                  <span className="calendar-chip-title">{event.title}</span>
                  {person && <span className="calendar-chip-who">{person.name}</span>}
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}

function MonthView(props: { days: CalendarDay[]; month: string; today: string; onOpen: (date: string) => void }) {
  const { days, month, today, onOpen } = props;
  return (
    <div className="card calendar-month">
      {days.slice(0, 7).map((d) => (
        <span key={d.date} className="calendar-month-weekday">
          {parse(d.date).toLocaleDateString([], { weekday: 'short' })}
        </span>
      ))}
      {days.map((day) => {
        const shown = day.events.length > PER_SQUARE ? PER_SQUARE - 1 : PER_SQUARE;
        const classes = ['calendar-square', day.date.startsWith(month) ? '' : 'is-other', day.date === today ? 'is-today' : ''];
        return (
          <button key={day.date} type="button" className={classes.join(' ')} onClick={() => onOpen(day.date)}>
            <span className="calendar-square-date">{parse(day.date).getDate()}</span>
            {day.events.slice(0, shown).map((event, i) => (
              <span key={i} className="calendar-square-event">
                <span className="calendar-bar" style={{ background: event.color }} />
                <span className="calendar-square-title">{squareLabel(event)}</span>
              </span>
            ))}
            {day.events.length > shown && <span className="calendar-square-more">+{day.events.length - shown} more</span>}
          </button>
        );
      })}
    </div>
  );
}

function squareLabel(event: CalendarEvent) {
  const time = timeLabel(event);
  return time === 'All day' ? event.title : `${time} ${event.title}`;
}

// ---- dates, as YYYY-MM-DD strings ----

/** Noon, so adding days never trips over a daylight-saving change. */
function parse(iso: string) {
  return new Date(iso + 'T12:00:00');
}

function addDays(iso: string, n: number) {
  const d = parse(iso);
  d.setDate(d.getDate() + n);
  return localDate(d);
}

function addMonths(iso: string, n: number) {
  const d = parse(iso.slice(0, 8) + '01'); // the 1st, so Jan 31 + 1 month isn't March
  d.setMonth(d.getMonth() + n);
  return localDate(d);
}

/** The days a view shows. Weeks start on Sunday; a month is the whole weeks that cover it. */
function range(view: View, anchor: string): { from: string; days: number } {
  if (view === 'day') return { from: anchor, days: 1 };
  if (view === 'week') return { from: addDays(anchor, -parse(anchor).getDay()), days: 7 };
  const first = parse(anchor.slice(0, 8) + '01');
  const inMonth = new Date(first.getFullYear(), first.getMonth() + 1, 0).getDate();
  const lead = first.getDay();
  return { from: addDays(localDate(first), -lead), days: Math.ceil((lead + inMonth) / 7) * 7 };
}

function inRange(date: string, from: string, days: number) {
  return date >= from && date < addDays(from, days);
}

/** "Saturday, December 5", "Nov 29 – Dec 5", "December 2026". */
function title(view: View, anchor: string, from: string, days: number) {
  if (view === 'day') return parse(anchor).toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' });
  if (view === 'month') return parse(anchor).toLocaleDateString([], { month: 'long', year: 'numeric' });
  const short = (iso: string) => parse(iso).toLocaleDateString([], { month: 'short', day: 'numeric' });
  return `${short(from)} – ${short(addDays(from, days - 1))}`;
}
