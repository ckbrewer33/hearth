import { Link } from 'react-router';
import { Icon } from '../../components/Icon';
import { Days } from './Days';
import { longDate, type Countdown } from './useCountdown';
import './countdown.css';

/**
 * Sits in the middle of the wall's header: the next thing the family is
 * counting down to. Tapping it opens the Countdown page with all of them.
 */
export function CountdownWidget({ next, error }: { next: Countdown | null | undefined; error: string | null }) {
  // undefined: still loading. null: nothing coming up.
  if (next === undefined) {
    return <section className="countdown-widget countdown-widget-note">{error ? 'Countdowns unavailable' : ''}</section>;
  }
  if (next === null) {
    return (
      <section className="countdown-widget countdown-widget-note">
        Count down to a vacation or birthday: set one up in Settings → Countdowns
      </section>
    );
  }
  return (
    <Link to="/countdown" className="countdown-widget" aria-label={`Countdowns: ${next.name}`}>
      <Icon name={next.yearly ? 'gift' : 'flag'} size={56} />
      {/* Name on its own line, so a long one keeps the most room when the header is tight. */}
      <span className="countdown-widget-text">
        <span className="countdown-widget-name">{next.name}</span>
        <span className="countdown-widget-when">
          <Days daysLeft={next.daysLeft} />
          <span className="countdown-widget-date">{longDate(next.next)}</span>
        </span>
      </span>
    </Link>
  );
}
