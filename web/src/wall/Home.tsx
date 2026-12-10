import { CalendarWidget } from '../features/calendar/CalendarWidget';
import { useCalendar } from '../features/calendar/useCalendar';
import { CountdownWidget } from '../features/countdown/CountdownWidget';
import { useCountdown } from '../features/countdown/useCountdown';
import { ChoresWidget } from '../features/chores/ChoresWidget';
import { useChoresToday } from '../features/chores/useChores';
import { usePeople } from '../features/people/usePeople';
import { GroceryCard } from '../features/grocery/GroceryCard';
import { PhotosWidget } from '../features/photos/PhotosWidget';
import { usePhotos } from '../features/photos/usePhotos';

/** The wall's home page: a card for each feature. (The clock and weather are in the frame, Wall.tsx.) */
export function Home() {
  const chores = useChoresToday();
  const photos = usePhotos(5 * 60_000);
  const calendar = useCalendar();
  const { people } = usePeople(5 * 60_000);
  const countdown = useCountdown(5 * 60_000);

  return (
    <main className="wall-grid">
      <div className="wall-calendar">
        <CalendarWidget calendar={calendar.calendar} people={people} error={calendar.error} />
      </div>
      <div className="wall-countdown">
        {/* undefined while loading, null when there's nothing to count down to */}
        <CountdownWidget next={countdown.upcoming ? (countdown.upcoming[0] ?? null) : undefined} error={countdown.error} />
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
  );
}
