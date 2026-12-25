import { useEffect, useEffectEvent, useState } from 'react';
import { LOCKED_EVENT } from '../../lib/api';
import { addDays, parseDate, useToday } from '../../lib/dates';
import { beforeReload } from '../../lib/useAutoReload';
import { useInterval } from '../../lib/useInterval';
import { unlock } from '../auth/useAuth';
import {
  beginEditing,
  change,
  hasDrafts,
  hasProblems,
  isUnlocked,
  leave,
  loadWeek,
  lockAgain,
  noteUnlocked,
  save,
  usePlan,
} from './saves';

/** Re-read the week this often, so edits from a phone show up on the wall. */
const REFRESH_MS = 30_000;

/** The Monday on or before a date. */
const mondayOf = (date: string) => addDays(date, -((parseDate(date).getDay() + 6) % 7));

/** Whether a day's text has the focus: the plan is the page's only multi-line text. */
const typing = () => document.activeElement instanceof HTMLTextAreaElement;

/** The week on the page, paging to others, and editing it behind the parents' lock. */
export function useMeals() {
  const plan = usePlan();
  const now = useToday();
  // The date editing began: the page stays on it, so it can't move to a new week mid-edit.
  const [editing, setEditing] = useState<string | null>(null);
  const today = editing ?? now;
  const thisWeek = mondayOf(today);
  // Unset means this week, so a wall left on this page moves on when Monday comes.
  const [picked, setPicked] = useState<string | null>(null);
  const monday = picked ?? thisWeek;
  const [askingPin, setAskingPin] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void loadWeek(monday);
  }, [monday]);
  useInterval(() => {
    if (typing()) return;
    if (editing && hasProblems()) void save();
    void loadWeek(monday);
  }, REFRESH_MS);

  // The session ends after a while without a change, and when Hearth restarts.
  // With something unsaved, ask for the PIN again; otherwise editing is over.
  const checkLock = useEffectEvent(async () => {
    if (!editing || (await isUnlocked().catch(() => true))) return;
    if (hasDrafts()) askPin();
    else setEditing(null);
  });
  useInterval(() => void checkLock(), editing ? REFRESH_MS : null);
  useEffect(() => {
    const onLocked = () => void checkLock();
    // A phone can close a page that's in the background without telling it.
    const onHide = () => document.visibilityState === 'hidden' && void save();
    window.addEventListener(LOCKED_EVENT, onLocked);
    document.addEventListener('visibilitychange', onHide);
    beforeReload.add(leave);
    return () => {
      window.removeEventListener(LOCKED_EVENT, onLocked);
      document.removeEventListener('visibilitychange', onHide);
      beforeReload.delete(leave);
      void leave();
    };
  }, []);

  function askPin() {
    // Number keys go to the PIN from here on, not to the text.
    if (document.activeElement instanceof HTMLElement) document.activeElement.blur();
    setAskingPin(true);
  }

  /** While editing, saves everything first; stays put if that fails, with the reason showing. */
  async function afterSaving(next: () => unknown) {
    setBusy(true);
    if (!editing || (await save()) === null) await next();
    setBusy(false);
  }

  const days = Array.from({ length: 7 }, (_, i) => {
    const date = addDays(monday, i);
    const meal = plan.meals[date];
    return {
      loaded: meal !== undefined,
      ...(meal ?? { date, text: '', crossedOff: false }),
      // Others see the plan as saved; what's unsaved waits for a parent.
      ...(editing && plan.drafts[date]),
    };
  });

  return {
    today,
    monday,
    days,
    isThisWeek: monday === thisWeek,
    problems: plan.problems,
    unsaved: Object.keys(plan.drafts),
    loadError: plan.loadError,
    editing: editing !== null,
    askingPin,
    busy,
    step: (weeks: number) =>
      afterSaving(() =>
        setPicked((prev) => {
          const next = addDays(prev ?? thisWeek, weeks * 7);
          return next === thisWeek ? null : next;
        }),
      ),
    goToThisWeek: () => afterSaving(() => setPicked(null)),
    edit: async () => {
      if (await beginEditing().catch(() => false)) setEditing(now);
      else setAskingPin(true);
    },
    done: () =>
      afterSaving(async () => {
        await lockAgain();
        setEditing(null);
      }),
    setText: (date: string, text: string) => change(date, { text }),
    saveDay: (date: string) => void save([date]),
    setCrossedOff: (date: string, crossedOff: boolean) => {
      change(date, { crossedOff });
      void save([date]);
    },
    tryPin: async (pin: string) => {
      const message = await unlock(pin);
      if (message) return message;
      noteUnlocked();
      setAskingPin(false);
      setEditing((since) => since ?? now);
      void save(); // anything left from before
      return null;
    },
    cancelPin: () => {
      setAskingPin(false);
      setEditing(null);
    },
  };
}
