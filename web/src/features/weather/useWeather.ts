import { useApi } from '../../lib/useApi';
import type { Condition } from './WeatherWidget';

/** Matches Forecast in internal/weather/weather.go. */
export type Forecast =
  | { configured: false }
  | {
      configured: true;
      location: Location;
      now: { temp: number; condition: Condition; summary: string };
      today: { high: number; low: number };
      days: { date: string; condition: Condition; high: number; low: number }[];
      fetchedAt: string;
      stale?: boolean;
    };

export type Location = {
  name: string;
  latitude: number;
  longitude: number;
  units: 'fahrenheit' | 'celsius';
};

/** The server keeps the forecast for 15 minutes; asking every 5 is plenty. */
export function useWeather() {
  return useApi<Forecast>('/api/weather', 5 * 60_000);
}
