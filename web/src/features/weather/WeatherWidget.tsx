import { Icon, type IconName } from '../../components/Icon';
import { weekdayShort } from '../../lib/dates';
import type { Forecast } from './useWeather';
import './weather.css';

export type Condition = Extract<IconName, 'sun' | 'moon' | 'partly' | 'cloud' | 'fog' | 'rain' | 'snow' | 'storm'>;

/** Sits in the wall's header, straight on the background (not in a card). */
export function WeatherWidget({ forecast, error }: { forecast: Forecast | null; error: string | null }) {
  if (!forecast) {
    return <section className="weather weather-note">{error ? 'Weather unavailable' : ''}</section>;
  }
  if (!forecast.configured) {
    return <section className="weather weather-note">Set your location in Settings to see the weather</section>;
  }

  const { now, today, days } = forecast;
  return (
    <section className="weather" aria-label="Weather">
      <div className="weather-now">
        <Icon name={now.condition} size={96} />
        <div>
          <div className="weather-temp">{now.temp}°</div>
          <div className="weather-summary">
            {now.summary} · H {today.high}° L {today.low}°
          </div>
          {/* On its own line, so the quote beside it keeps its room. */}
          {forecast.stale && <div className="weather-summary">Not updated recently</div>}
        </div>
      </div>
      <ol className="weather-days">
        {days.map((day) => (
          <li key={day.date}>
            <span className="weather-day-name">{weekdayShort(day.date)}</span>
            <Icon name={day.condition} size={44} />
            <span>
              {day.high}° <span className="weather-low">{day.low}°</span>
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}
