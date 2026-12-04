import type { ReactNode } from 'react';
import { Link, NavLink, Navigate, useParams } from 'react-router';
import { CalendarSettings } from '../features/calendar/CalendarSettings';
import { ChoresSettings } from '../features/chores/ChoresSettings';
import { GrocerySettings } from '../features/grocery/GrocerySettings';
import { GoogleSettings } from '../features/google/GoogleSettings';
import { PeopleSettings } from '../features/people/PeopleSettings';
import { PhotosSettings } from '../features/photos/PhotosSettings';
import { ThemeSettings } from '../theme/ThemeSettings';
import { WeatherSettings } from '../features/weather/WeatherSettings';
import './settings.css';

/**
 * Settings: where the family, chores, photos and connections are managed,
 * from a phone, a laptop, or the wall itself. Each feature adds its section here.
 */
const SECTIONS: { id: string; label: string; page: () => ReactNode }[] = [
  { id: 'people', label: 'Family', page: () => <PeopleSettings /> },
  { id: 'calendar', label: 'Calendar', page: () => <CalendarSettings /> },
  { id: 'chores', label: 'Chores', page: () => <ChoresSettings /> },
  { id: 'grocery', label: 'Groceries', page: () => <GrocerySettings /> },
  { id: 'photos', label: 'Photos', page: () => <PhotosSettings /> },
  { id: 'weather', label: 'Weather', page: () => <WeatherSettings /> },
  { id: 'google', label: 'Google', page: () => <GoogleSettings /> },
  { id: 'theme', label: 'Theme', page: () => <ThemeSettings /> },
];

export function SettingsPage() {
  // useParams reads the :section part of the URL (Vue Router: route.params).
  const { section } = useParams();
  const current = SECTIONS.find((s) => s.id === section);
  if (!current) return <Navigate to={`/settings/${SECTIONS[0].id}`} replace />;

  return (
    <div className="page">
      <header className="page-header">
        {/* The kiosk has no browser back button, so the way back is always on screen. */}
        <Link to="/" className="btn">
          ← Back to the wall
        </Link>
        <h1>Settings</h1>
      </header>
      <nav className="page-nav">
        {SECTIONS.map((s) => (
          <NavLink key={s.id} to={`/settings/${s.id}`}>
            {s.label}
          </NavLink>
        ))}
      </nav>
      <main className="page-body">{current.page()}</main>
    </div>
  );
}
