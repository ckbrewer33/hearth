import { useRef, useState, type CSSProperties } from 'react';
import { Avatar } from '../../components/Avatar';
import { Icon } from '../../components/Icon';
import { AllDone } from './AllDone';
import { Confetti } from './Confetti';
import { useCelebration } from './useCelebration';
import { allDone, type PersonDay } from './useChores';
import './chores.css';

type Props = {
  days: PersonDay[] | null;
  error: string | null;
  onToggle: (choreId: number, personId: number, done: boolean) => Promise<boolean>;
};

/**
 * Today's chores, one kid at a time: swipe sideways, or tap someone's
 * initial in the header, to see the next. Tap a chore to check it off (tap
 * again to undo). The arrows mark a chore that's this person's turn today.
 */
export function ChoresWidget({ days, error, onToggle }: Props) {
  const { toggle, burst, endBurst } = useCelebration(days, onToggle);
  // Only people with chores today get a page (parents usually have none).
  const busy = days?.filter((d) => d.chores.length > 0) ?? [];
  const scroller = useRef<HTMLDivElement>(null);
  // Which page is showing. Set from the scroll position, so a swipe and a tap agree.
  const [shown, setShown] = useState(0);

  function showPage(i: number) {
    const el = scroller.current;
    el?.scrollTo({ left: i * el.clientWidth, behavior: 'smooth' });
  }

  return (
    <section className="card chores">
      <header className="card-header">
        <h2>Chores</h2>
        {busy.length > 1 && (
          <div className="chores-tabs" role="tablist" aria-label="Whose chores">
            {busy.map(({ person }, i) => (
              <button
                key={person.id}
                type="button"
                role="tab"
                aria-selected={i === shown}
                aria-label={person.name}
                className="chores-tab"
                onClick={() => showPage(i)}
              >
                <Avatar name={person.name} color={person.color} size={56} />
              </button>
            ))}
          </div>
        )}
      </header>
      {error && <p className="card-error">{error}</p>}
      {days?.length === 0 && <p className="card-empty">Add your family in Settings, then give them chores.</p>}
      {days && days.length > 0 && busy.length === 0 && <p className="card-empty">No chores today.</p>}
      {/* A row of full-width pages that snaps to one person; the browser does the swiping. */}
      <div
        ref={scroller}
        className="chores-pages"
        onScroll={(e) => setShown(Math.round(e.currentTarget.scrollLeft / e.currentTarget.clientWidth))}
      >
        {busy.map((day) => {
          const { person, chores } = day;
          const finished = allDone(day);
          const done = chores.filter((c) => c.done).length;
          return (
            <section
              key={person.id}
              className={finished ? 'chores-person is-all-done' : 'chores-person'}
              style={{ '--person': person.color } as CSSProperties}
              aria-label={`${person.name}'s chores`}
            >
              <header>
                <Avatar name={person.name} color={person.color} />
                <span className="chores-name">{person.name}</span>
                <span className="card-meta">{done} of {chores.length}</span>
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
