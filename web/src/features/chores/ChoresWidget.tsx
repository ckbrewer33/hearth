import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import type { PersonDay } from './useChores';
import './chores.css';

type Props = {
  days: PersonDay[] | null;
  error: string | null;
  onToggle: (choreId: number, done: boolean) => void;
};

/** Today's chores, one row per person. Tap a chore to check it off (tap again to undo). */
export function ChoresWidget({ days, error, onToggle }: Props) {
  return (
    <section className="card chores">
      <header className="card-header">
        <h2>Chores</h2>
      </header>
      {error && <p className="card-error">{error}</p>}
      {days?.length === 0 && <p className="card-empty">Add your family in Settings, then give them chores.</p>}
      <div className="chores-people">
        {days?.map(({ person, chores }) => {
          const done = chores.filter((c) => c.done).length;
          return (
            <section key={person.id} className="chores-person">
              <header>
                <Avatar name={person.name} color={person.color} />
                <span className="chores-name">{person.name}</span>
                <span className="card-meta">
                  {chores.length === 0 ? 'Nothing today' : done === chores.length ? 'All done!' : `${done} of ${chores.length}`}
                </span>
              </header>
              {chores.length > 0 && (
                <ul>
                  {chores.map((chore) => (
                    <li key={chore.id}>
                      <button
                        className={chore.done ? 'chore is-done' : 'chore'}
                        aria-pressed={chore.done}
                        onClick={() => onToggle(chore.id, !chore.done)}
                      >
                        <span className="chore-check">{chore.done && <Icon name="check" size={28} />}</span>
                        {chore.title}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          );
        })}
      </div>
    </section>
  );
}
