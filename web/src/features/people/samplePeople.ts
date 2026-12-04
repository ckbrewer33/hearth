/**
 * SAMPLE DATA. Made-up people for the placeholder widgets, until the people
 * feature exists and the family is entered through the app (never committed).
 */
export type Person = { id: number; name: string; color: string };

export const SAMPLE_PEOPLE: Person[] = [
  { id: 1, name: 'Mom', color: '#d9467a' },
  { id: 2, name: 'Dad', color: '#3a7bd5' },
  { id: 3, name: 'Avery', color: '#2fa36b' },
  { id: 4, name: 'Jordan', color: '#e08a1e' },
];

export const personById = (id: number) => SAMPLE_PEOPLE.find((p) => p.id === id)!;
