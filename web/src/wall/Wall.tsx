import { useEffect, useState } from 'react';
import { useAutoReload } from '../lib/useAutoReload';
import { ThemePicker } from '../theme/ThemePicker';
import { Clock } from './Clock';
import { CalendarWidget } from '../features/calendar/CalendarWidget';
import { sampleCalendar } from '../features/calendar/sampleCalendar';
import { ChoresWidget } from '../features/chores/ChoresWidget';
import { sampleChores } from '../features/chores/sampleChores';
import { GroceryCard } from '../features/grocery/GroceryCard';
import { PhotosWidget } from '../features/photos/PhotosWidget';
import { WeatherWidget } from '../features/weather/WeatherWidget';
import { sampleWeather } from '../features/weather/sampleWeather';
import './wall.css';

/**
 * The wall is designed on a fixed 2560×1440 stage (the 27" touchscreen) and
 * scaled to fit whatever window it's in, so a laptop browser shows exactly
 * what the wall will show. Change the size here if the screen changes.
 */
export const WALL_WIDTH = 2560;
export const WALL_HEIGHT = 1440;

export function Wall() {
  useAutoReload();
  const scale = useFitScale();

  return (
    <div className="wall-viewport">
      <div
        className="wall"
        style={{
          width: WALL_WIDTH,
          height: WALL_HEIGHT,
          transform: `translate(-50%, -50%) scale(${scale})`,
        }}
      >
        <header className="wall-header">
          <Clock />
          {/* Widgets marked `sample` show made-up data until their feature is built. */}
          <WeatherWidget weather={sampleWeather()} sample />
        </header>
        <main className="wall-grid">
          <div className="wall-calendar">
            <CalendarWidget events={sampleCalendar()} sample />
          </div>
          <div className="wall-chores">
            <ChoresWidget people={sampleChores()} sample />
          </div>
          <div className="wall-photos">
            <PhotosWidget photo={{ id: 'sample', url: null, caption: 'Lake trip · last summer' }} sample />
          </div>
          <div className="wall-grocery">
            <GroceryCard />
          </div>
        </main>
      </div>
      {import.meta.env.DEV && <ThemePicker />}
    </div>
  );
}

/** How much to shrink (or grow) the stage so it fits the window. */
function useFitScale() {
  const [scale, setScale] = useState(fit);

  useEffect(() => {
    const onResize = () => setScale(fit());
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []); // [] = set up once when the wall appears, clean up when it goes

  return scale;
}

function fit() {
  return Math.min(window.innerWidth / WALL_WIDTH, window.innerHeight / WALL_HEIGHT);
}
