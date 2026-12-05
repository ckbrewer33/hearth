import { useState, type FormEvent } from 'react';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { PinDialog } from '../auth/PinPad';
import { useAuth } from '../auth/useAuth';
import { PERSON_COLORS, usePeople, type Person, type Role } from './usePeople';

export function PeopleSettings() {
  const { people, error, add, update, remove } = usePeople();
  const auth = useAuth();
  const [name, setName] = useState('');
  const [color, setColor] = useState(PERSON_COLORS[0]);
  const [role, setRole] = useState<Role>('kid');
  const [pinFor, setPinFor] = useState<Person | null>(null);

  async function onAdd(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (await add(name, color, role)) {
      setName('');
      // Suggest a colour nobody has yet for the next person.
      const used = new Set([...(people ?? []).map((p) => p.color), color]);
      setColor(PERSON_COLORS.find((c) => !used.has(c)) ?? PERSON_COLORS[0]);
    }
  }

  // A role change or removal can take a PIN away, so check the lock again after.
  const updateAndRecheck = async (id: number, change: Partial<Person>) => {
    const ok = await update(id, change);
    await auth.reload();
    return ok;
  };
  const removeAndRecheck = async (id: number) => {
    const ok = await remove(id);
    await auth.reload();
    return ok;
  };

  const hasParent = people?.some((p) => p.role === 'parent');

  return (
    <>
      <section className="panel">
        <h2>Family</h2>
        <p className="hint">
          Everyone who has chores or events. Each person's colour marks their things on the wall. Parents can give
          themselves a PIN; kids use the wall but can't open Settings.
        </p>
        {auth.status && !auth.status.pinSet && (people?.length ?? 0) > 0 && (
          <p className="notice">
            Anyone can change settings until a parent has a PIN.{' '}
            {hasParent ? 'Set one below.' : 'Mark who the parents are, then set a PIN.'}
          </p>
        )}
        {error && <p className="form-error">{error}</p>}
        {auth.error && <p className="form-error">{auth.error}</p>}
        {people?.length === 0 && <p className="hint">Nobody yet. Add your family below.</p>}
        <ul className="rows">
          {people?.map((person) => (
            <PersonRow
              key={person.id}
              person={person}
              hasPin={auth.status?.parentsWithPin.includes(person.id) ?? false}
              onUpdate={updateAndRecheck}
              onRemove={removeAndRecheck}
              onSetPin={() => setPinFor(person)}
              onRemovePin={() => auth.removePin(person.id)}
            />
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
        <RolePicker value={role} onChange={setRole} />
        <button className="btn btn-primary" disabled={!name.trim()}>
          Add
        </button>
      </form>

      {pinFor && <SetPinDialog person={pinFor} onSave={auth.setPin} onClose={() => setPinFor(null)} />}
    </>
  );
}

function PersonRow({
  person,
  hasPin,
  onUpdate,
  onRemove,
  onSetPin,
  onRemovePin,
}: {
  person: Person;
  hasPin: boolean;
  onUpdate: (id: number, change: Partial<Person>) => Promise<boolean>;
  onRemove: (id: number) => Promise<boolean>;
  onSetPin: () => void;
  onRemovePin: () => Promise<unknown>;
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
      <div className="row-extra person-access">
        <RolePicker
          value={person.role}
          // Making a parent a kid removes their PIN, so that needs a second tap.
          confirmKid={hasPin ? `Make ${person.name} a kid? Their PIN is removed.` : undefined}
          onChange={(role) => void onUpdate(person.id, { role })}
        />
        {person.role === 'parent' && (
          <>
            <button type="button" className="btn" onClick={onSetPin}>
              {hasPin ? 'Change PIN' : 'Set a PIN'}
            </button>
            {hasPin && <ConfirmButton label="Remove PIN" confirmLabel="Remove the PIN?" onConfirm={onRemovePin} />}
          </>
        )}
      </div>
    </li>
  );
}

function RolePicker({
  value,
  onChange,
  confirmKid,
}: {
  value: Role;
  onChange: (role: Role) => void;
  confirmKid?: string;
}) {
  return (
    <div className="day-picker" role="radiogroup" aria-label="Parent or kid">
      <button type="button" className="btn" aria-pressed={value === 'parent'} onClick={() => onChange('parent')}>
        Parent
      </button>
      {confirmKid && value === 'parent' ? (
        <ConfirmButton label="Kid" confirmLabel={confirmKid} onConfirm={() => onChange('kid')} />
      ) : (
        <button type="button" className="btn" aria-pressed={value === 'kid'} onClick={() => onChange('kid')}>
          Kid
        </button>
      )}
    </div>
  );
}

/** Asks for the new PIN twice, so a slip of the finger doesn't lock everyone out. */
function SetPinDialog({
  person,
  onSave,
  onClose,
}: {
  person: Person;
  onSave: (personId: number, pin: string) => Promise<string | null>;
  onClose: () => void;
}) {
  const [first, setFirst] = useState<string | null>(null);

  async function onSubmit(pin: string) {
    if (first === null) {
      setFirst(pin);
      return null;
    }
    if (pin !== first) {
      setFirst(null);
      return "Those didn't match. Start again.";
    }
    const message = await onSave(person.id, pin);
    if (!message) onClose();
    return message;
  }

  return (
    <PinDialog
      title={first === null ? `New PIN for ${person.name}` : 'Enter it again'}
      hint={first === null ? '4 to 8 digits.' : undefined}
      submitLabel={first === null ? 'Next' : 'Save'}
      onSubmit={onSubmit}
      onCancel={onClose}
    />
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
