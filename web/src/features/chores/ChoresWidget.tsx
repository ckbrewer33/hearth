import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import { SampleTag } from '../../components/SampleTag';
import type { Person } from '../people/samplePeople';
import './chores.css';

export type Chore = { id: string; title: string; done: boolean };
export type PersonChores = { person: Person; chores: Chore[] };

/** Today's chores, one row per person. Tapping a chore will check it off. */
export function ChoresWidget({ people, sample = false }: { people: PersonChores[]; sample?: boolean }) {
  return (
    <section className="card chores">
      <header className="card-header">
        <h2>Chores</h2>
        {sample && <SampleTag />}
      </header>
      <div className="chores-people">
        {people.map(({ person, chores }) => {
          const done = chores.filter((c) => c.done).length;
          return (
            <section key={person.id} className="chores-person">
              <header>
                <Avatar name={person.name} color={person.color} />
                <span className="chores-name">{person.name}</span>
                <span className="card-meta">
                  {done} of {chores.length}
                </span>
              </header>
              <ul>
                {chores.map((chore) => (
                  <li key={chore.id}>
                    <button className={chore.done ? 'chore is-done' : 'chore'} aria-pressed={chore.done}>
                      <span className="chore-check">{chore.done && <Icon name="check" size={28} />}</span>
                      {chore.title}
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
