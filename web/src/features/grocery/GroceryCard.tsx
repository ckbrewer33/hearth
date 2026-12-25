import { useState, type FormEvent } from 'react';
import { Icon } from '../../components/Icon';
import { useGroceryItems, type GroceryItem } from './useGroceryItems';
import './grocery.css';

export function GroceryCard({ title = 'Groceries' }: { title?: string }) {
  const { items, error, add, setDone, remove, clearDone } = useGroceryItems();
  const [draft, setDraft] = useState('');

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); // stop the browser's own form submit (a full page reload)
    const name = draft.trim();
    if (!name) return;
    setDraft('');
    await add(name);
  }

  const toGet = items?.filter((item) => !item.done).length ?? 0;
  const checked = items?.filter((item) => item.done).length ?? 0;

  return (
    <section className="card grocery">
      <header className="card-header">
        <h2>{title}</h2>
        {items && <span className="card-meta">{toGet} to get</span>}
      </header>

      <form className="grocery-add" onSubmit={onSubmit}>
        {/* A "controlled" input: React state holds the text (Vue: v-model). */}
        <input
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          placeholder="Add an item…"
          aria-label="New grocery item"
          maxLength={100}
          enterKeyHint="done"
        />
        <button type="submit" disabled={!draft.trim()}>
          Add
        </button>
      </form>

      {error && (
        <p className="card-error" role="alert">
          {error}
        </p>
      )}

      {items === null ? (
        <p className="card-empty">Loading…</p>
      ) : items.length === 0 ? (
        <p className="card-empty">Nothing on the list.</p>
      ) : (
        <ul className="grocery-list">
          {/* key tells React which row is which between renders (Vue: :key in v-for). */}
          {items.map((item) => (
            <GroceryRow
              key={item.id}
              item={item}
              onToggle={() => setDone(item.id, !item.done)}
              onRemove={() => remove(item.id)}
            />
          ))}
        </ul>
      )}

      {checked > 0 && (
        <button className="grocery-clear" onClick={clearDone}>
          Clear {checked} checked
        </button>
      )}
    </section>
  );
}

type GroceryRowProps = {
  item: GroceryItem;
  onToggle: () => void;
  onRemove: () => void;
};

function GroceryRow({ item, onToggle, onRemove }: GroceryRowProps) {
  return (
    <li className={item.done ? 'grocery-row is-done' : 'grocery-row'}>
      <button className="grocery-toggle" onClick={onToggle} aria-pressed={item.done}>
        <span className="grocery-check">{item.done && <Icon name="check" size={30} />}</span>
        <span className="grocery-name">{item.name}</span>
      </button>
      <button className="grocery-remove" onClick={onRemove} aria-label={`Remove ${item.name}`}>
        <Icon name="close" size={34} />
      </button>
    </li>
  );
}
