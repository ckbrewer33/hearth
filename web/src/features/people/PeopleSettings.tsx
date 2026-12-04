import { useState, type FormEvent } from 'react';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { PERSON_COLORS, usePeople, type Person } from './usePeople';

export function PeopleSettings() {
  const { people, error, add, update, remove } = usePeople();
  const [name, setName] = useState('');
  const [color, setColor] = useState(PERSON_COLORS[0]);

  async function onAdd(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (await add(name, color)) {
      setName('');
      // Suggest a colour nobody has yet for the next person.
      const used = new Set([...(people ?? []).map((p) => p.color), color]);
      setColor(PERSON_COLORS.find((c) => !used.has(c)) ?? PERSON_COLORS[0]);
    }
  }

  return (
    <>
      <section className="panel">
        <h2>Family</h2>
        <p className="hint">Everyone who has chores or events. Each person's colour marks their things on the wall.</p>
        {error && <p className="form-error">{error}</p>}
        {people?.length === 0 && <p className="hint">Nobody yet. Add your family below.</p>}
        <ul className="rows">
          {people?.map((person) => (
            <PersonRow key={person.id} person={person} onUpdate={update} onRemove={remove} />
          ))}
        </ul>
      </section>

      <form className="panel" onSubmit={onAdd}>
        <h2>Add someone</h2>
        <label className="field">
          Name
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={40} required />
        </label>
        <ColorPicker value={color} onChange={setColor} />
        <button className="btn btn-primary" disabled={!name.trim()}>
          Add
        </button>
      </form>
    </>
  );
}

function PersonRow({
  person,
  onUpdate,
  onRemove,
}: {
  person: Person;
  onUpdate: (id: number, change: Partial<Person>) => Promise<boolean>;
  onRemove: (id: number) => Promise<boolean>;
}) {
  const [name, setName] = useState(person.name);
  const [picking, setPicking] = useState(false);

  // Save the name when the field loses focus, if it changed.
  function saveName() {
    const trimmed = name.trim();
    if (trimmed && trimmed !== person.name) void onUpdate(person.id, { name: trimmed });
    else setName(person.name);
  }

  return (
    <li className="row person-row">
      <button
        className="swatch"
        style={{ background: person.color }}
        aria-label={`Change ${person.name}'s colour`}
        onClick={() => setPicking(!picking)}
      />
      <input
        className="inline-input"
        value={name}
        onChange={(e) => setName(e.target.value)}
        onBlur={saveName}
        onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
        aria-label="Name"
        maxLength={40}
      />
      <ConfirmButton label="Remove" confirmLabel={`Remove ${person.name} and their chores?`} onConfirm={() => onRemove(person.id)} />
      {picking && (
        <div className="row-extra">
          <ColorPicker
            value={person.color}
            onChange={(color) => {
              setPicking(false);
              void onUpdate(person.id, { color });
            }}
          />
        </div>
      )}
    </li>
  );
}

function ColorPicker({ value, onChange }: { value: string; onChange: (color: string) => void }) {
  return (
    <div className="color-picker" role="radiogroup" aria-label="Colour">
      {PERSON_COLORS.map((color) => (
        <button
          key={color}
          type="button"
          role="radio"
          aria-checked={color === value}
          aria-label={color}
          className="swatch"
          style={{ background: color }}
          onClick={() => onChange(color)}
        />
      ))}
    </div>
  );
}
