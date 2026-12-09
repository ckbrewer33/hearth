import { useRef, useState, type FormEvent } from 'react';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { daysText, longDate, useCountdown, type Countdown } from './useCountdown';

/** Add, change and remove countdowns. The soonest one shows on the wall's home page. */
export function CountdownSettings() {
  const { countdowns, error, add, update, remove } = useCountdown();
  // The countdown being changed, or null when the form adds a new one.
  const [editing, setEditing] = useState<Countdown | null>(null);
  const [name, setName] = useState('');
  const [date, setDate] = useState('');
  const [yearly, setYearly] = useState(false);
  const form = useRef<HTMLFormElement>(null);

  function startEditing(c: Countdown) {
    setEditing(c);
    setName(c.name);
    setDate(c.date);
    setYearly(c.yearly);
    // On a phone the form is below the list, out of sight.
    form.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  function clearForm() {
    setEditing(null);
    setName('');
    setDate('');
    setYearly(false);
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const input = { name, date, yearly };
    if (await (editing ? update(editing.id, input) : add(input))) clearForm();
  }

  return (
    <>
      <section className="panel">
        <h2>Countdowns</h2>
        <p className="hint">
          Days to look forward to. The next one shows on the wall's home page, and the Countdown page shows them all.
        </p>
        {countdowns?.length === 0 && <p className="hint">None yet. Add one below.</p>}
        <ul className="rows">
          {countdowns?.map((c) => (
            <li key={c.id} className="row">
              <span className="row-main">
                {c.name}
                <br />
                <span className="row-sub">
                  {c.daysLeft < 0
                    ? `Passed (${longDate(c.next)})`
                    : `${daysText(c.daysLeft)}: ${longDate(c.next)}${c.yearly ? ', every year' : ''}`}
                </span>
              </span>
              <button type="button" className="btn" onClick={() => startEditing(c)}>
                Change
              </button>
              <ConfirmButton
                label="Remove"
                confirmLabel={`Remove ${c.name}?`}
                onConfirm={async () => {
                  if ((await remove(c.id)) && editing?.id === c.id) clearForm();
                }}
              />
            </li>
          ))}
        </ul>
      </section>

      <form ref={form} className="panel" onSubmit={onSubmit}>
        <h2>{editing ? `Change ${editing.name}` : 'Add a countdown'}</h2>
        <div className="field-row">
          <label className="field">
            Name
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={60}
              placeholder="Beach trip, Sam's birthday"
              required
            />
          </label>
          <label className="field">
            Date
            <input type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
          </label>
        </div>
        <label className="check-label">
          <input type="checkbox" checked={yearly} onChange={(e) => setYearly(e.target.checked)} />
          Every year, like a birthday
        </label>
        {/* Here rather than above the list, so a refused date shows next to the button that was tapped. */}
        {error && <p className="form-error">{error}</p>}
        {yearly && <p className="hint">For a birthday, the birth date is fine: it counts down to the next one.</p>}
        <div className="field-row">
          <button className="btn btn-primary" disabled={!name.trim() || !date}>
            {editing ? 'Save' : 'Add'}
          </button>
          {editing && (
            <button type="button" className="btn" onClick={clearForm}>
              Cancel
            </button>
          )}
        </div>
      </form>
    </>
  );
}
