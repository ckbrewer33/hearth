import { useState, type FormEvent } from 'react';
import { api, errorMessage } from '../../lib/api';
import { send } from '../../lib/useApi';
import { useWeather, type Location } from './useWeather';

type Place = { name: string; region: string; country: string; latitude: number; longitude: number };

export function WeatherSettings() {
  const { data: forecast, error, reload } = useWeather();
  const [query, setQuery] = useState('');
  const [places, setPlaces] = useState<Place[] | null>(null);
  const [units, setUnits] = useState<Location['units']>('fahrenheit');
  const [problem, setProblem] = useState<string | null>(null);

  const current = forecast?.configured ? forecast.location : null;

  async function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setProblem(null);
    try {
      setPlaces(await api<Place[]>(`/api/weather/places?q=${encodeURIComponent(query)}`));
    } catch (err) {
      setProblem(errorMessage(err));
    }
  }

  async function save(location: Location) {
    setProblem(null);
    try {
      await api('/api/weather/location', send('PUT', location));
      setPlaces(null);
      setQuery('');
      await reload();
    } catch (err) {
      setProblem(errorMessage(err));
    }
  }

  return (
    <section className="panel">
      <h2>Weather</h2>
      {current ? (
        <p>
          Showing the weather for <strong>{current.name}</strong> in{' '}
          {current.units === 'fahrenheit' ? '°F' : '°C'}.
        </p>
      ) : (
        <p className="hint">No location yet. Search for your town below.</p>
      )}
      {(problem || error) && <p className="form-error">{problem || error}</p>}

      {current && (
        <div className="field-row">
          <button
            className="btn"
            onClick={() => save({ ...current, units: current.units === 'fahrenheit' ? 'celsius' : 'fahrenheit' })}
          >
            Switch to {current.units === 'fahrenheit' ? '°C' : '°F'}
          </button>
        </div>
      )}

      <form className="field-row" onSubmit={search}>
        <label className="field">
          {current ? 'Change location' : 'Town or city'}
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="e.g. Springfield" />
        </label>
        {!current && (
          <label className="field">
            Units
            <select value={units} onChange={(e) => setUnits(e.target.value as Location['units'])}>
              <option value="fahrenheit">°F</option>
              <option value="celsius">°C</option>
            </select>
          </label>
        )}
        <button className="btn btn-primary" disabled={query.trim().length < 2}>
          Search
        </button>
      </form>

      {places && places.length === 0 && <p className="hint">No places found.</p>}
      {places && places.length > 0 && (
        <ul className="rows">
          {places.map((p) => (
            <li key={`${p.latitude},${p.longitude}`} className="row">
              <div className="row-main">
                {p.name}
                <div className="row-sub">{[p.region, p.country].filter(Boolean).join(', ')}</div>
              </div>
              <button
                className="btn"
                onClick={() =>
                  save({ name: p.name, latitude: p.latitude, longitude: p.longitude, units: current?.units ?? units })
                }
              >
                Use this
              </button>
            </li>
          ))}
        </ul>
      )}

      <p className="hint">
        Weather data by <a href="https://open-meteo.com/">Open-Meteo.com</a> (CC BY 4.0).
      </p>
    </section>
  );
}
