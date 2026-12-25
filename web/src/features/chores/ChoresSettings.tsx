import { useState, type FormEvent } from 'react';
import { Avatar } from '../../components/Avatar';
import { localDate } from '../../lib/dates';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { usePeople, type Person } from '../people/usePeople';
import { describeRepeat, useChoreList, WEEKDAYS, type Chore, type ChoreFields } from './useChores';

export function ChoresSettings() {
  const { people } = usePeople();
  const { chores, error, add, update, remove } = useChoreList();
  // The chore being changed, if any; the form above the list edits it.
  const [editing, setEditing] = useState<Chore | null>(null);

  if (people?.length === 0) {
    return (
      <section className="panel">
        <h2>Chores</h2>
        <p className="hint">Add your family first (Settings → Family), then give them chores.</p>
      </section>
    );
  }
  if (!people) return null;

  const nameOf = (id: number) => people.find((p) => p.id === id)?.name ?? '?';

  return (
    <>
      {/* A new key gives a fresh form (fresh state) when switching between adding and editing. */}
      <ChoreForm
        key={editing?.id ?? 'new'}
        people={people}
        chore={editing}
        onCancel={() => setEditing(null)}
        onSave={async (fields) => {
          const ok = editing ? await update(editing.id, fields) : await add(fields);
          if (ok) setEditing(null);
          return ok;
        }}
      />

      <section className="panel">
        <h2>All chores</h2>
        <p className="hint">Chores start fresh every day at midnight. A one-off chore stays until it's done.</p>
        {error && <p className="form-error">{error}</p>}
        {chores?.length === 0 && <p className="hint">No chores yet.</p>}
        <ul className="rows">
          {chores?.map((chore) => (
            <li key={chore.id} className="row">
              <div className="row-main">
                {chore.title}
                <div className="row-sub">
                  {chore.share === 'turns' && chore.people.length > 1 ? 'Take turns: ' : ''}
                  {chore.people.map(nameOf).join(', ')} · {describeRepeat(chore)}
                </div>
                {chore.turnNow !== undefined && chore.turnNext !== undefined && chore.people.length > 1 && (
                  <div className="row-sub">
                    Up now: {nameOf(chore.turnNow)}, then {nameOf(chore.turnNext)}
                  </div>
                )}
              </div>
              <button type="button" className="btn" onClick={() => setEditing(chore)}>
                Edit
              </button>
              <ConfirmButton label="Remove" confirmLabel="Remove it?" onConfirm={() => remove(chore.id)} />
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

type FormProps = {
  people: Person[];
  chore: Chore | null;
  onSave: (fields: ChoreFields) => Promise<boolean>;
  onCancel: () => void;
};

/** Adds a chore, or changes `chore` when given one. */
function ChoreForm({ people, chore, onSave, onCancel }: FormProps) {
  const [title, setTitle] = useState(chore?.title ?? '');
  const [chosen, setChosen] = useState<number[]>(chore?.people ?? []);
  const [share, setShare] = useState<Chore['share']>(chore?.share ?? 'each');
  const [repeat, setRepeat] = useState<Chore['repeat']>(chore?.repeat ?? 'daily');
  const [weekdays, setWeekdays] = useState(chore?.weekdays ?? 0);
  const [onDate, setOnDate] = useState(chore?.onDate ?? localDate());

  const turns = share === 'turns' && repeat !== 'once';
  const ready = title.trim() !== '' && chosen.length > 0 && (repeat !== 'weekly' || weekdays > 0);

  function toggle(id: number) {
    setChosen(chosen.includes(id) ? chosen.filter((p) => p !== id) : [...chosen, id]);
  }

  function moveUp(index: number) {
    const next = [...chosen];
    [next[index - 1], next[index]] = [next[index], next[index - 1]];
    setChosen(next);
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const ok = await onSave({
      title,
      people: chosen,
      share: turns ? 'turns' : 'each',
      repeat,
      weekdays: repeat === 'weekly' ? weekdays : 0,
      onDate: repeat === 'once' ? onDate : null,
    });
    if (ok && !chore) {
      setTitle('');
      setChosen([]);
    }
  }

  return (
    <form className="panel" onSubmit={submit}>
      <h2>{chore ? `Change “${chore.title}”` : 'Add a chore'}</h2>
      <label className="field">
        Chore
        <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={60} placeholder="e.g. Brush teeth" />
      </label>

      <div className="field">
        Who
        <div className="day-picker" role="group" aria-label="Who">
          {people.map((p) => (
            <button
              key={p.id}
              type="button"
              className="btn person-toggle"
              aria-pressed={chosen.includes(p.id)}
              onClick={() => toggle(p.id)}
            >
              <Avatar name={p.name} color={p.color} size={26} />
              {p.name}
            </button>
          ))}
        </div>
      </div>

      {chosen.length > 1 && repeat !== 'once' && (
        <div className="field">
          How
          <div className="day-picker" role="radiogroup" aria-label="How">
            <button type="button" className="btn" aria-pressed={share === 'each'} onClick={() => setShare('each')}>
              Each of them does it
            </button>
            <button type="button" className="btn" aria-pressed={share === 'turns'} onClick={() => setShare('turns')}>
              They take turns
            </button>
          </div>
        </div>
      )}

      {turns && chosen.length > 1 && (
        <div className="field">
          Turn order (one person per day it's due)
          <ol className="turn-order">
            {chosen.map((id, i) => (
              <li key={id}>
                <span>{people.find((p) => p.id === id)?.name}</span>
                {i > 0 && (
                  <button type="button" className="btn" onClick={() => moveUp(i)} aria-label="Move up">
                    ↑
                  </button>
                )}
              </li>
            ))}
          </ol>
          <span className="hint">
            Give chores that rotate between the same kids different orders, so one kid doesn't get them all on the same
            day.
          </span>
        </div>
      )}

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

      <div className="field-row">
        <button className="btn btn-primary" disabled={!ready}>
          {chore ? 'Save changes' : 'Add chore'}
        </button>
        {chore && (
          <button type="button" className="btn" onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
    </form>
  );
}
