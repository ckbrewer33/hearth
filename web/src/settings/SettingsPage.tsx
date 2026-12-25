import type { ReactNode } from 'react';
import { Link, NavLink, Navigate, useNavigate, useParams } from 'react-router';
import { Icon } from '../components/Icon';
import { PinPad } from '../features/auth/PinPad';
import { lock, useAuth } from '../features/auth/useAuth';
import { useApi } from '../lib/useApi';
import { usePageEntrance } from '../lib/usePageEntrance';
import { CalendarSettings } from '../features/calendar/CalendarSettings';
import { ChoresSettings } from '../features/chores/ChoresSettings';
import { CountdownSettings } from '../features/countdown/CountdownSettings';
import { DrawingSettings } from '../features/drawing/DrawingSettings';
import { GoogleSettings } from '../features/google/GoogleSettings';
import { PeopleSettings } from '../features/people/PeopleSettings';
import { PhotosSettings } from '../features/photos/PhotosSettings';
import { PointsSettings } from '../features/points/PointsSettings';
import { QuoteSettings } from '../features/quote/QuoteSettings';
import { ThemeSettings } from '../theme/ThemeSettings';
import { UpdateSettings } from '../features/update/UpdateSettings';
import { releaseNumber } from '../features/update/useUpdate';
import { WeatherSettings } from '../features/weather/WeatherSettings';
import { MenuSettings } from '../wall/MenuSettings';
import './settings.css';

/**
 * Settings: where the family, chores, photos and connections are managed,
 * from a phone, a laptop, or the wall itself. Each feature adds its section here.
 *
 * Once a parent has a PIN, the page asks for one before showing anything.
 */
const SECTIONS: { id: string; label: string; page: () => ReactNode }[] = [
  { id: 'people', label: 'Family', page: () => <PeopleSettings /> },
  { id: 'calendar', label: 'Calendar', page: () => <CalendarSettings /> },
  { id: 'chores', label: 'Chores', page: () => <ChoresSettings /> },
  { id: 'photos', label: 'Photos', page: () => <PhotosSettings /> },
  { id: 'drawing', label: 'Drawings', page: () => <DrawingSettings /> },
  { id: 'points', label: 'Points', page: () => <PointsSettings /> },
  { id: 'countdown', label: 'Countdowns', page: () => <CountdownSettings /> },
  { id: 'quote', label: 'Quotes', page: () => <QuoteSettings /> },
  { id: 'weather', label: 'Weather', page: () => <WeatherSettings /> },
  { id: 'google', label: 'Google', page: () => <GoogleSettings /> },
  { id: 'menu', label: 'Menu', page: () => <MenuSettings /> },
  { id: 'theme', label: 'Theme', page: () => <ThemeSettings /> },
  { id: 'update', label: 'Updates', page: () => <UpdateSettings /> },
];

export function SettingsPage() {
  // useParams reads the :section part of the URL (Vue Router: route.params).
  const { section } = useParams();
  const navigate = useNavigate();
  // Checked every 30 seconds, so a page left open locks itself when the session ends.
  const auth = useAuth(30_000);
  // The full build name; the corner shows just its release number.
  const build = useApi<{ version: string }>('/api/version').data?.version;
  // Slides in from the side of the tab that was tapped, like the wall's pages (settings.css).
  const entrance = usePageEntrance(SECTIONS.map((s) => `/settings/${s.id}`));
  const current = SECTIONS.find((s) => s.id === section);
  if (!current) return <Navigate to={`/settings/${SECTIONS[0].id}`} replace />;

  const header = (
    <header className="page-header">
      {/* The kiosk has no browser back button, so the way back is always on screen.
          Leaving locks Settings again, so the next person at the wall can't wander in. */}
      <Link to="/" className="btn btn-back" onClick={lock}>
        <Icon name="chevronLeft" size={28} />
        Back to the wall
      </Link>
      <h1>Settings</h1>
    </header>
  );

  if (!auth.status) {
    return (
      <div className="page">
        {header}
        {auth.error && <p className="form-error">{auth.error}</p>}
      </div>
    );
  }

  if (!auth.status.unlocked) {
    return (
      <div className="page">
        {header}
        <main className="page-body">
          <PinPad
            title="Settings are locked"
            hint="Enter a parent's PIN."
            onSubmit={auth.unlock}
            onCancel={() => navigate('/')}
          />
        </main>
      </div>
    );
  }

  return (
    <div className="page">
      {header}
      <nav className="page-nav">
        {SECTIONS.map((s) => (
          <NavLink key={s.id} to={`/settings/${s.id}`}>
            {s.label}
          </NavLink>
        ))}
      </nav>
      <main className="page-body page-section" key={entrance.key} {...entrance.props}>
        {current.page()}
      </main>
      {build && <p className="page-version">Hearth {releaseNumber(build)}</p>}
    </div>
  );
}
