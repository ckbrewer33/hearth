import { useEffect, useRef } from 'react';

/**
 * Calls `callback` every `ms` milliseconds while the component is on screen,
 * and stops when it's removed. Pass null to pause.
 */
export function useInterval(callback: () => void, ms: number | null) {
  // A component function runs again on every render, creating a new `callback`
  // each time. Keep the newest one in a ref (a box that survives re-renders
  // without causing them) so the timer below never has to restart.
  const latest = useRef(callback);
  useEffect(() => {
    latest.current = callback;
  });

  useEffect(() => {
    if (ms === null) return;
    const id = setInterval(() => latest.current(), ms);
    return () => clearInterval(id); // the cleanup runs when the component goes away
  }, [ms]);
}
