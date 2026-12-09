import { Link } from 'react-router';
import { Icon } from '../../components/Icon';
import { Days } from './Days';
import { longDate, type Countdown } from './useCountdown';
import './countdown.css';

/**
 * The home page's countdown card: the next thing the family is counting down
 * to. Tapping it opens the Countdown page with all of them.
 */
export function CountdownWidget({ next, error }: { next: Countdown | null | undefined; error: string | null }) {
  // undefined: still loading. null: nothing coming up.
  if (!next) {
    return (
      <section className="card countdown-widget">
        <header className="card-header">
          <h2>Countdown</h2>
        </header>
        {error && <p className="card-error">{error}</p>}
        {next === null && (
          <p className="card-empty">Count down to a vacation or everyone's birthdays: add them in Settings → Countdowns.</p>
        )}
      </section>
    );
  }
  return (
    <Link to="/countdown" className="card countdown-widget countdown-widget-set" aria-label={`Countdowns: ${next.name}`}>
      <Icon name={next.yearly ? 'gift' : 'flag'} size={64} />
      <span className="countdown-card-text">
        <span className="countdown-card-name">{next.name}</span>
        <span className="countdown-card-date">{longDate(next.next)}</span>
      </span>
      <Days daysLeft={next.daysLeft} />
    </Link>
  );
}
