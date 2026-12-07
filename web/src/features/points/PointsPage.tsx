import { Avatar } from '../../components/Avatar';
import { Hourglass } from './Hourglass';
import { usePoints } from './usePoints';
import './points.css';

/** The buttons under each hourglass. */
const CHANGES = [-5, -1, 1, 5];

/**
 * House points: an hourglass per kid, with buttons for parents to add and
 * take away points.
 */
export function PointsPage() {
  const { standings, error, change } = usePoints();
  const leader = Math.max(0, ...(standings?.map((s) => s.points) ?? []));
  // Hourglasses are compared with each other: the leader's is mostly full,
  // with headroom so it still has somewhere to go. Early on, 50 points fills one.
  const capacity = Math.max(50, Math.ceil((leader * 1.2) / 10) * 10);

  return (
    <section className="points-page">
      <header className="points-page-header">
        <h1>House points</h1>
        {error && <p className="card-error">{error}</p>}
      </header>
      {standings?.length === 0 && (
        <p className="card-empty points-page-empty">Add your kids in Settings → Family, and their hourglasses appear here.</p>
      )}
      <div className="points-columns">
        {standings?.map(({ person, points }) => (
          <section key={person.id} className="card points-column">
            <header>
              <Avatar name={person.name} color={person.color} size={80} />
              <h2>{person.name}</h2>
            </header>
            <Hourglass fill={points / capacity} color={person.color} />
            <p className="points-total" aria-live="polite">
              {points} <span>{points === 1 ? 'point' : 'points'}</span>
            </p>
            <div className="points-buttons">
              {CHANGES.map((n) => (
                <button
                  key={n}
                  type="button"
                  className={n > 0 ? 'points-add' : 'points-remove'}
                  disabled={n < 0 && points === 0}
                  onClick={() => change(person.id, n)}
                  aria-label={`${n > 0 ? 'Add' : 'Take away'} ${Math.abs(n)} for ${person.name}`}
                >
                  {n > 0 ? `+${n}` : `−${-n}`}
                </button>
              ))}
            </div>
          </section>
        ))}
      </div>
    </section>
  );
}
