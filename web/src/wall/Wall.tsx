import { useEffect, useState } from 'react';
import { useAutoReload } from '../lib/useAutoReload';
import { Clock } from './Clock';
import { GroceryCard } from '../features/grocery/GroceryCard';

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
        <Clock />
        <main className="wall-grid">
          <GroceryCard />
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
