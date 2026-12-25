import { useEffect, useState } from 'react';
import { allDone, type PersonDay } from './useChores';

/**
 * Confetti for whoever just ticked their last chore on this screen. Tick
 * chores with `toggle`, and show <Confetti key={burst.id}> over the person in
 * `burst`. Chores ticked on another screen, or already done when the page
 * opens, don't come through `toggle`, so they never set it off.
 */
export function useCelebration(
  days: PersonDay[] | null,
  setDone: (choreId: number, personId: number, done: boolean) => Promise<boolean>,
) {
  // The last tick the server accepted; a new object each time, so the effect runs for each.
  const [ticked, setTicked] = useState<{ personId: number } | null>(null);
  const [burst, setBurst] = useState<{ personId: number; id: number } | null>(null);

  async function toggle(choreId: number, personId: number, done: boolean) {
    if ((await setDone(choreId, personId, done)) && done) setTicked({ personId });
  }

  // Checked after the tick rather than on the tap: setDone has re-read the day
  // by now, so two chores tapped in quick succession still count.
  useEffect(() => {
    const day = days?.find((d) => d.person.id === ticked?.personId);
    if (!ticked || !day || !allDone(day)) return;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    setBurst((last) => ({ personId: ticked.personId, id: (last?.id ?? 0) + 1 }));
    // Only a tick made here may start it, so not `days`, which also changes with other screens' ticks.
  }, [ticked]);

  return { toggle, burst, endBurst: () => setBurst(null) };
}
