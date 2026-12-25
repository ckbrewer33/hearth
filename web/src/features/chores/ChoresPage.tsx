import type { CSSProperties } from 'react';
import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import { usePeople } from '../people/usePeople';
import { AllDone } from './AllDone';
import { Confetti } from './Confetti';
import { useCelebration } from './useCelebration';
import { allDone, useChoresToday } from './useChores';
import './chores.css';

/** Today's chores on their own page: a column for each kid (and anyone else with chores today). */
export function ChoresPage() {
  const { days, error, setDone } = useChoresToday();
  const { toggle, burst, endBurst } = useCelebration(days, setDone);
  const { people } = usePeople(5 * 60_000);
  const kids = new Set(people?.filter((p) => p.role === 'kid').map((p) => p.id));
  const columns = days?.filter((d) => kids.has(d.person.id) || d.chores.length > 0);

  return (
    <section className="chores-page">
      <header className="chores-page-header">
        <h1>Today's chores</h1>
        {error && <p className="card-error">{error}</p>}
      </header>
      {columns?.length === 0 && (
        <p className="card-empty chores-page-empty">Add your family in Settings → Family, then give them chores in Settings → Chores.</p>
      )}
      <div className="chores-columns">
        {columns?.map((day) => {
          const { person, chores } = day;
          const finished = allDone(day);
          const done = chores.filter((c) => c.done).length;
          return (
            <section
              key={person.id}
              className={finished ? 'card chores-column is-all-done' : 'card chores-column'}
              style={{ '--person': person.color } as CSSProperties}
            >
              <header>
                <Avatar name={person.name} color={person.color} size={96} />
                <div>
                  <h2>{person.name}</h2>
                  <span className="card-meta">
                    {chores.length === 0 ? 'Nothing today' : `${done} of ${chores.length} done`}
                  </span>
                </div>
              </header>
              <ul>
                {chores.map((chore) => (
                  <li key={chore.id}>
                    <button
                      className={chore.done ? 'chore is-done' : 'chore'}
                      aria-pressed={chore.done}
                      onClick={() => toggle(chore.id, person.id, !chore.done)}
                    >
                      <span className="chore-check">{chore.done && <Icon name="check" size={28} />}</span>
                      <span className="chore-title">{chore.title}</span>
                      {chore.turns && (
                        <span className="chore-turn" title="Your turn today">
                          <Icon name="turns" size={26} />
                        </span>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
              {finished && <AllDone name={person.name} />}
              {burst?.personId === person.id && <Confetti key={burst.id} onEnd={endBurst} />}
            </section>
          );
        })}
      </div>
    </section>
  );
}
