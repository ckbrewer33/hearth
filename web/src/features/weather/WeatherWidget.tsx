import { Icon, type IconName } from '../../components/Icon';
import { SampleTag } from '../../components/SampleTag';
import './weather.css';

export type Condition = Extract<IconName, 'sun' | 'partly' | 'cloud' | 'rain' | 'snow'>;

export type Weather = {
  now: { temp: number; condition: Condition; summary: string };
  today: { high: number; low: number };
  days: { date: string; condition: Condition; high: number; low: number }[];
};

/** Sits in the wall's header, straight on the background (not in a card). */
export function WeatherWidget({ weather, sample = false }: { weather: Weather; sample?: boolean }) {
  return (
    <section className="weather" aria-label="Weather">
      <div className="weather-now">
        <Icon name={weather.now.condition} size={96} />
        <div>
          <div className="weather-temp">{weather.now.temp}°</div>
          <div className="weather-summary">
            {weather.now.summary} · H {weather.today.high}° L {weather.today.low}°
          </div>
        </div>
      </div>
      <ol className="weather-days">
        {weather.days.map((day) => (
          <li key={day.date}>
            <span className="weather-day-name">{weekday(day.date)}</span>
            <Icon name={day.condition} size={44} />
            <span>
              {day.high}° <span className="weather-low">{day.low}°</span>
            </span>
          </li>
        ))}
      </ol>
      {sample && <SampleTag />}
    </section>
  );
}

function weekday(isoDate: string) {
  return new Date(isoDate + 'T12:00:00').toLocaleDateString([], { weekday: 'short' });
}
