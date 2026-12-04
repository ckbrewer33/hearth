import { useState, type FormEvent } from 'react';
import { Avatar } from '../../components/Avatar';
import { localDate } from '../../lib/dates';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { usePeople } from '../people/usePeople';
import { describeRepeat, useChoreList, WEEKDAYS, type Chore } from './useChores';

export function ChoresSettings() {
  const { people } = usePeople();
  const { chores, error, add, remove } = useChoreList();

  const [personId, setPersonId] = useState<number | null>(null);
  const [title, setTitle] = useState('');
  const [repeat, setRepeat] = useState<Chore['repeat']>('daily');
  const [weekdays, setWeekdays] = useState(0);
  const [onDate, setOnDate] = useState(localDate);

  // Default to the first person once the list has loaded.
  const chosenPerson = personId ?? people?.[0]?.id ?? null;
  const ready = chosenPerson !== null && title.trim() !== '' && (repeat !== 'weekly' || weekdays > 0);

  async function onAdd(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (chosenPerson === null) return;
    const ok = await add({
      personId: chosenPerson,
      title,
      repeat,
      weekdays: repeat === 'weekly' ? weekdays : 0,
      onDate: repeat === 'once' ? onDate : null,
    });
    if (ok) setTitle('');
  }

  if (people?.length === 0) {
    return (
      <section className="panel">
        <h2>Chores</h2>
        <p className="hint">Add your family first (Settings → Family), then give them chores.</p>
      </section>
    );
  }

  return (
    <>
      <form className="panel" onSubmit={onAdd}>
        <h2>Add a chore</h2>
        <div className="field-row">
          <label className="field">
            Who
            <select value={chosenPerson ?? ''} onChange={(e) => setPersonId(Number(e.target.value))}>
              {people?.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            Chore
            <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={60} placeholder="e.g. Feed the cat" />
          </label>
        </div>
        <div className="field-row">
          <label className="field">
            When
            <select value={repeat} onChange={(e) => setRepeat(e.target.value as Chore['repeat'])}>
              <option value="daily">Every day</option>
              <option value="weekly">On certain days</option>
              <option value="once">Once</option>
            </select>
          </label>
          {repeat === 'once' && (
            <label className="field">
              Date
              <input type="date" value={onDate} onChange={(e) => setOnDate(e.target.value)} />
            </label>
          )}
        </div>
        {repeat === 'weekly' && (
          <div className="day-picker" role="group" aria-label="Days">
            {WEEKDAYS.map((day, i) => (
              <button
                key={day}
                type="button"
                className="btn"
                aria-pressed={(weekdays & (1 << i)) !== 0}
                onClick={() => setWeekdays(weekdays ^ (1 << i))}
              >
                {day}
              </button>
            ))}
          </div>
        )}
        <button className="btn btn-primary" disabled={!ready}>
          Add chore
        </button>
      </form>

      <section className="panel">
        <h2>Everyone's chores</h2>
        {error && <p className="form-error">{error}</p>}
        {chores?.length === 0 && <p className="hint">No chores yet.</p>}
        {people?.map((person) => {
          const theirs = chores?.filter((c) => c.personId === person.id) ?? [];
          if (theirs.length === 0) return null;
          return (
            <div key={person.id}>
              <h3 className="person-heading">
                <Avatar name={person.name} color={person.color} size={32} />
                {person.name}
              </h3>
              <ul className="rows">
                {theirs.map((chore) => (
                  <li key={chore.id} className="row">
                    <div className="row-main">
                      {chore.title}
                      <div className="row-sub">{describeRepeat(chore)}</div>
                    </div>
                    <ConfirmButton label="Remove" confirmLabel="Remove it?" onConfirm={() => remove(chore.id)} />
                  </li>
                ))}
              </ul>
            </div>
          );
        })}
      </section>
    </>
  );
}
