import { SAMPLE_PEOPLE } from '../people/samplePeople';
import type { PersonChores } from './ChoresWidget';

/** SAMPLE DATA until the chores feature exists. */
export function sampleChores(): PersonChores[] {
  const lists: [string, boolean][][] = [
    [['Start laundry', true], ['Plan dinners', false]],
    [['Take out trash', true], ['Mow the lawn', false]],
    [['Feed the cat', true], ['Make bed', true], ['Homework', false], ['Practice piano', false]],
    [['Unload dishwasher', false], ['Make bed', true], ['Tidy room', false]],
  ];
  return SAMPLE_PEOPLE.map((person, i) => ({
    person,
    chores: lists[i].map(([title, done], j) => ({ id: `${person.id}-${j}`, title, done })),
  }));
}
