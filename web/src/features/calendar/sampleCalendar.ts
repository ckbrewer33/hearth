import { personById } from '../people/samplePeople';
import type { CalendarEvent } from './CalendarWidget';

/** SAMPLE DATA until the calendar feature reads the real calendar. */
export function sampleCalendar(): CalendarEvent[] {
  const day = (offset: number) => {
    const d = new Date();
    d.setDate(d.getDate() + offset);
    return d.toLocaleDateString('en-CA');
  };
  const e = (id: string, offset: number, time: string | null, title: string, people: number[]): CalendarEvent => ({
    id,
    title,
    date: day(offset),
    time,
    people: people.map(personById),
  });

  return [
    e('1', 0, '08:00', 'School drop-off', [2]),
    e('2', 0, '15:30', 'Soccer practice', [3]),
    e('3', 0, '18:00', 'Pizza night', [1, 2, 3, 4]),
    e('4', 1, null, 'Library books due', [4]),
    e('5', 1, '10:00', 'Dentist', [3, 1]),
    e('6', 1, '13:00', 'Birthday party at the park', [4]),
    e('7', 2, '09:30', 'Farmers market', [1]),
    e('8', 3, '17:00', 'Piano lesson', [4]),
    e('9', 4, '19:00', 'Parent–teacher night', [1, 2]),
  ];
}
