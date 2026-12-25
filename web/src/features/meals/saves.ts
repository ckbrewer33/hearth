import { useSyncExternalStore } from 'react';
import { api, ApiError, errorMessage, LOCKED_EVENT } from '../../lib/api';
import { send } from '../../lib/useApi';
import { fetchAuthStatus, lock } from '../auth/useAuth';

/**
 * The menu plan as this screen knows it. It lives outside React, so saving
 * (and locking again afterwards) carries on after the Meals page is left.
 */

/** Matches Meal in internal/meals/meals.go. */
export type Meal = {
  /** YYYY-MM-DD */
  date: string;
  /** The meal, then its side dishes, one per line. '' if nothing is planned. */
  text: string;
  crossedOff: boolean;
};

/** What's been changed on one day but isn't saved yet. */
type Draft = Partial<Pick<Meal, 'text' | 'crossedOff'>>;

type Plan = {
  /** By date, as the server last said; a day that hasn't loaded yet isn't there. */
  meals: Record<string, Meal>;
  /** By date. Laid over the meals, so nothing that loads can replace typing. */
  drafts: Record<string, Draft>;
  /** Why a day couldn't be saved, by date. */
  problems: Record<string, string>;
  loadError: string | null;
};

const DRAFTS_KEY = 'hearth.meals.drafts';

// Drafts are kept in the browser too: the wall reloads itself after an update, and
// the restart has then ended the parent's session, so they can't be saved until the next PIN.
let plan: Plan = {
  meals: {},
  drafts: JSON.parse(sessionStorage.getItem(DRAFTS_KEY) ?? '{}'),
  problems: {},
  loadError: null,
};

const PLAN_EVENT = 'hearth:meals';

function update(change: Partial<Plan>) {
  plan = { ...plan, ...change };
  if (change.drafts) sessionStorage.setItem(DRAFTS_KEY, JSON.stringify(plan.drafts));
  window.dispatchEvent(new Event(PLAN_EVENT));
}

function subscribe(onChange: () => void) {
  window.addEventListener(PLAN_EVENT, onChange);
  return () => window.removeEventListener(PLAN_EVENT, onChange);
}

/** The plan, re-rendering whenever it changes (Vue: reading a Pinia store). */
export const usePlan = () => useSyncExternalStore(subscribe, () => plan);

export const hasDrafts = () => Object.keys(plan.drafts).length > 0;
export const hasProblems = () => Object.keys(plan.problems).length > 0;

// ---- loading ----

/** Counts requests, so each day can remember how recent its copy is. */
let clock = 0;
const asOf = new Map<string, number>();

/** Loads the week starting on this Monday. */
export async function loadWeek(monday: string) {
  const began = ++clock;
  try {
    const week = await api<Meal[]>(`/api/meals?date=${monday}`);
    const meals = { ...plan.meals };
    for (const meal of week) {
      // A slow answer mustn't bring back what a day said before it was saved.
      if ((asOf.get(meal.date) ?? 0) > began) continue;
      asOf.set(meal.date, began);
      meals[meal.date] = meal;
    }
    update({ meals, loadError: null });
  } catch (err) {
    update({ loadError: errorMessage(err) });
  }
}

// ---- saving ----

/** Notes a change to a day. Nothing is sent until save(). */
export function change(date: string, draft: Draft) {
  update({ drafts: { ...plan.drafts, [date]: { ...plan.drafts[date], ...draft } } });
}

/** Everything sent goes through here in turn, so an older change can't land over a newer one. */
let queue: Promise<unknown> = Promise.resolve();

function inTurn<T>(work: () => Promise<T>): Promise<T> {
  const turn = queue.then(work);
  queue = turn.catch(() => {});
  return turn;
}

/** Saves these days, or everything unsaved. Resolves to null, or to what went wrong; the text is kept. */
export function save(dates?: string[]): Promise<unknown> {
  return inTurn(async () => {
    let failure: unknown = null;
    for (const date of dates ?? Object.keys(plan.drafts)) {
      const draft = plan.drafts[date];
      if (!draft) continue;
      try {
        // keepalive lets the browser finish sending if the page is closed.
        const meal = await api<Meal>(`/api/meals/${date}`, { ...send('PATCH', draft), keepalive: true });
        asOf.set(date, ++clock);
        update({ meals: { ...plan.meals, [date]: meal } });
        settle(date, draft);
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) {
          settle(date, draft); // crossing off a meal that another screen has removed: nothing left to do
          continue;
        }
        failure = err;
        update({ problems: { ...plan.problems, [date]: errorMessage(err) } });
        // A 400 is about that day's text; anything else would stop the other days too.
        if (!(err instanceof ApiError && err.status === 400)) break;
      }
    }
    return failure;
  });
}

/** A day's draft reached the server; keep it only if there's been more typing since. */
function settle(date: string, sent: Draft) {
  const { [date]: _, ...problems } = plan.problems;
  const { [date]: current, ...drafts } = plan.drafts;
  update({ problems, drafts: current === sent ? drafts : plan.drafts });
}

// ---- the parents' lock ----

/** Whether the Meals page did the unlocking, so it should lock again when it's done. */
let unlockedHere = false;
export const noteUnlocked = () => (unlockedHere = true);

/** Counts edits begun, so a page left earlier doesn't lock one begun since. */
let edits = 0;

/** Before editing: whether this browser may change things without a PIN. */
export async function beginEditing(): Promise<boolean> {
  edits++;
  await queue; // it may be locking right now
  return isUnlocked();
}

export async function isUnlocked(): Promise<boolean> {
  const { unlocked } = await fetchAuthStatus();
  if (!unlocked) unlockedHere = false; // that session is over
  return unlocked;
}

/** Locks again if the Meals page did the unlocking, once any saves have finished. */
export function lockAgain(edit = edits): Promise<void> {
  return inTurn(async () => {
    if (!unlockedHere || edit !== edits) return;
    unlockedHere = false;
    await lock();
    window.dispatchEvent(new Event(LOCKED_EVENT)); // Settings may have been opened meanwhile
  });
}

const RETRY_MS = 3000;

/** Leaving the page: saves what's left, then locks again. While the server is away, it keeps trying. */
export async function leave() {
  const edit = edits;
  while ((await save()) instanceof TypeError && edit === edits) {
    await new Promise((resolve) => setTimeout(resolve, RETRY_MS));
  }
  await lockAgain(edit);
}
