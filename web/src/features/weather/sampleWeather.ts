import type { Condition, Weather } from './WeatherWidget';

/** SAMPLE DATA until the weather feature fetches the real forecast. */
export function sampleWeather(): Weather {
  const conditions: Condition[] = ['partly', 'rain', 'cloud', 'sun', 'sun'];
  return {
    now: { temp: 41, condition: 'partly', summary: 'Partly cloudy' },
    today: { high: 46, low: 33 },
    days: conditions.map((condition, i) => ({
      date: isoDate(i + 1),
      condition,
      high: [44, 39, 42, 48, 51][i],
      low: [31, 30, 29, 34, 36][i],
    })),
  };
}

function isoDate(daysFromToday: number) {
  const d = new Date();
  d.setDate(d.getDate() + daysFromToday);
  return d.toLocaleDateString('en-CA'); // YYYY-MM-DD in local time
}
