import { Icon } from '../../components/Icon';
import { Days } from './Days';
import { longDate, useCountdown } from './useCountdown';
import './countdown.css';

/** Everything the family is counting down to, soonest first; the next one is the big card. */
export function CountdownPage() {
  const { upcoming, error } = useCountdown(5 * 60_000);

  return (
    <section className="countdown-page">
      <header className="countdown-page-header">
        <h1>Countdowns</h1>
        {error && <p className="card-error">{error}</p>}
      </header>
      {upcoming?.length === 0 && (
        <p className="countdown-page-empty">
          Nothing to count down to yet. Add a vacation or everyone's birthdays in Settings → Countdowns.
        </p>
      )}
      {/* The list scrolls inside itself if there are lots; the page never does. */}
      <ol className="countdown-list">
        {upcoming?.map((c, i) => (
          <li key={c.id} className={i === 0 ? 'card countdown-card countdown-card-next' : 'card countdown-card'}>
            <Icon name={c.yearly ? 'gift' : 'flag'} size={i === 0 ? 72 : 48} />
            <span className="countdown-card-text">
              <span className="countdown-card-name">{c.name}</span>
              <span className="countdown-card-date">{longDate(c.next)}</span>
            </span>
            <Days daysLeft={c.daysLeft} />
          </li>
        ))}
      </ol>
    </section>
  );
}
