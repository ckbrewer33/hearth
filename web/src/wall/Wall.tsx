import { useEffect, useState } from 'react';
import { Link } from 'react-router';
import { Icon } from '../components/Icon';
import { Clock } from './Clock';
import { CalendarWidget } from '../features/calendar/CalendarWidget';
import { useCalendar } from '../features/calendar/useCalendar';
import { ChoresWidget } from '../features/chores/ChoresWidget';
import { useChoresToday } from '../features/chores/useChores';
import { usePeople } from '../features/people/usePeople';
import { GroceryCard } from '../features/grocery/GroceryCard';
import { PhotosWidget } from '../features/photos/PhotosWidget';
import { usePhotos } from '../features/photos/usePhotos';
import { WeatherWidget } from '../features/weather/WeatherWidget';
import { useWeather } from '../features/weather/useWeather';
import './wall.css';

/**
 * The wall is designed on a fixed 2560×1440 stage (the 27" touchscreen) and
 * scaled to fit whatever window it's in, so a laptop browser shows exactly
 * what the wall will show. Change the size here if the screen changes.
 */
export const WALL_WIDTH = 2560;
export const WALL_HEIGHT = 1440;

export function Wall() {
  const scale = useFitScale();
  const weather = useWeather();
  const chores = useChoresToday();
  const photos = usePhotos(5 * 60_000);
  const calendar = useCalendar();
  const { people } = usePeople(5 * 60_000);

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
          <div className="wall-header-right">
            <WeatherWidget forecast={weather.data} error={weather.error} />
            <Link to="/settings" className="wall-settings" aria-label="Settings">
              <Icon name="settings" size={48} />
            </Link>
          </div>
        </header>
        <main className="wall-grid">
          <div className="wall-calendar">
            <CalendarWidget calendar={calendar.calendar} people={people} error={calendar.error} />
          </div>
          <div className="wall-chores">
            <ChoresWidget days={chores.days} error={chores.error} onToggle={chores.setDone} />
          </div>
          <div className="wall-grocery">
            <GroceryCard />
          </div>
          <div className="wall-photos">
            <PhotosWidget photos={photos.photos} />
          </div>
        </main>
      </div>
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
