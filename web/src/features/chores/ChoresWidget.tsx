import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import type { PersonDay } from './useChores';
import './chores.css';

type Props = {
  days: PersonDay[] | null;
  error: string | null;
  onToggle: (choreId: number, personId: number, done: boolean) => void;
};

/**
 * Today's chores, one row per person. Tap a chore to check it off (tap again
 * to undo). The arrows mark a chore that's this person's turn today.
 */
export function ChoresWidget({ days, error, onToggle }: Props) {
  // Only people with chores today get a row (parents usually have none).
  const busy = days?.filter((d) => d.chores.length > 0);
  return (
    <section className="card chores">
      <header className="card-header">
        <h2>Chores</h2>
      </header>
      {error && <p className="card-error">{error}</p>}
      {days?.length === 0 && <p className="card-empty">Add your family in Settings, then give them chores.</p>}
      {days && days.length > 0 && busy?.length === 0 && <p className="card-empty">No chores today.</p>}
      <div className="chores-people">
        {busy?.map(({ person, chores }) => {
          const done = chores.filter((c) => c.done).length;
          return (
            <section key={person.id} className="chores-person">
              <header>
                <Avatar name={person.name} color={person.color} />
                <span className="chores-name">{person.name}</span>
                <span className="card-meta">{done === chores.length ? 'All done!' : `${done} of ${chores.length}`}</span>
              </header>
              <ul>
                {chores.map((chore) => (
                  <li key={chore.id}>
                    <button
                      className={chore.done ? 'chore is-done' : 'chore'}
                      aria-pressed={chore.done}
                      onClick={() => onToggle(chore.id, person.id, !chore.done)}
                    >
                      <span className="chore-check">{chore.done && <Icon name="check" size={28} />}</span>
                      {chore.title}
                      {chore.turns && (
                        <span className="chore-turn" title="Your turn today">
                          <Icon name="turns" size={26} />
                        </span>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          );
        })}
      </div>
    </section>
  );
}
