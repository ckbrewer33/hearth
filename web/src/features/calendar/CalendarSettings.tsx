import { useEffect, useState } from 'react';
import { Link } from 'react-router';
import { usePeople } from '../people/usePeople';
import { useCalendarChoices, type CalendarChoice } from './useCalendar';

/** Pick which Google calendars the wall shows, and whose each one is. */
export function CalendarSettings() {
  const { choices, error, save } = useCalendarChoices();
  const { people } = usePeople();
  // A local copy to edit; saved with the button. (In Vue this would be a ref() copied from the props.)
  const [draft, setDraft] = useState<CalendarChoice[] | null>(null);
  const [saved, setSaved] = useState(false);

  // When the list arrives (or reloads after saving), start editing from it.
  useEffect(() => setDraft(choices), [choices]);

  if (!choices) {
    return (
      <section className="panel">
        <h2>Calendar</h2>
        {error ? <NotConnected message={error} /> : <p className="hint">Asking Google for your calendars…</p>}
      </section>
    );
  }

  const list = draft ?? choices;
  const changed = JSON.stringify(list) !== JSON.stringify(choices);

  function update(id: string, change: Partial<CalendarChoice>) {
    setSaved(false);
    setDraft(list.map((c) => (c.id === id ? { ...c, ...change } : c)));
  }

  async function submit() {
    const ok = await save(
      list.filter((c) => c.shown).map(({ id, name, color, personId }) => ({ id, name, color, personId })),
    );
    setSaved(ok);
  }

  return (
    <section className="panel">
      <h2>Calendar</h2>
      <p className="hint">
        Choose the calendars to show on the wall. Give a calendar to someone and its events wear their colour.
      </p>
      {error && <p className="form-error">{error}</p>}
      {list.length === 0 && <p className="hint">This Google account has no calendars.</p>}
      <ul className="rows">
        {list.map((c) => (
          <li key={c.id} className="row">
            <label className="check-label row-main">
              <input type="checkbox" checked={c.shown} onChange={(e) => update(c.id, { shown: e.target.checked })} />
              <span className="swatch swatch-small" style={{ background: c.color }} />
              <span>
                {c.name}
                {c.primary && <span className="row-sub"> (main calendar)</span>}
              </span>
            </label>
            {c.shown && (
              <select
                className="inline-input calendar-person"
                aria-label={`Whose is ${c.name}?`}
                value={c.personId ?? ''}
                onChange={(e) => update(c.id, { personId: e.target.value ? Number(e.target.value) : undefined })}
              >
                <option value="">Everyone</option>
                {people?.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            )}
          </li>
        ))}
      </ul>
      <div className="field-row">
        <button className="btn btn-primary" disabled={!changed} onClick={submit}>
          Save
        </button>
        {saved && !changed && <p className="form-ok">Saved. The wall shows these now.</p>}
      </div>
    </section>
  );
}

function NotConnected({ message }: { message: string }) {
  return (
    <>
      <p className="form-error">{message}</p>
      <Link className="btn btn-primary" to="/settings/google">
        Google settings
      </Link>
    </>
  );
}
