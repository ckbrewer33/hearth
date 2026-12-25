import { api, ApiError, errorMessage } from '../../lib/api';
import { beforeReload } from '../../lib/useAutoReload';
import type { Drawing } from './useDrawing';

/**
 * Sending drawings to the server. It lives outside React, so a save carries on
 * (and keeps retrying) after the Draw page is left or another drawing opened.
 */

/** One drawing's saves. They go one at a time, so an older picture can't land over a newer one. */
export type Save = {
  /** Null until the first save has made the drawing on the server. */
  id: number | null;
  /** The newest picture the server doesn't have yet. */
  picture: Promise<Blob> | null;
  sending: boolean;
  problem: string | null;
  /** Settles once everything is saved. */
  done: Promise<void>;
};

const RETRY_MS = 3000;

/** Drawings with something still to save. */
const unsaved = new Set<Save>();

/** Sent on window after every attempt to save. */
export const SAVE_EVENT = 'hearth:drawing-save';
const announce = () => window.dispatchEvent(new Event(SAVE_EVENT));

/** The saves for a drawing being opened (null: a new one), carrying on with any still under way. */
export function savesFor(id: number | null): Save {
  const current = id !== null && [...unsaved].find((save) => save.id === id);
  return current || { id, picture: null, sending: false, problem: null, done: Promise.resolve() };
}

/** Saves a picture, in place of any still waiting its turn. */
export function queueSave(save: Save, picture: Promise<Blob>) {
  save.picture = picture;
  if (!unsaved.has(save)) save.done = run(save);
}

/** Undone back to blank paper: a drawing the server never got doesn't need making. False if it's too late for that. */
export function dropSave(save: Save): boolean {
  if (save.id !== null || save.sending) return false;
  drop(save);
  return true;
}

function drop(save: Save) {
  save.picture = null;
  save.problem = null;
  announce();
}

/** Drawings deleted here, or about to be. The server never gives their ids to another. */
const deleted = new Set<number>();
export const isDeleted = (id: number) => deleted.has(id);

/** Deletes a drawing for good: a save still under way here won't bring it back. Throws if it couldn't. */
export async function deleteDrawing(id: number) {
  deleted.add(id); // first, so a save that finds it gone knows why
  try {
    await api(`/api/drawing/${id}`, { method: 'DELETE' });
  } catch (err) {
    // Already deleted from another screen is as good as deleted.
    if (!isGone(err)) {
      deleted.delete(id);
      throw err;
    }
  }
  for (const save of unsaved) if (save.id === id) drop(save);
}

const isGone = (err: unknown) => err instanceof ApiError && err.status === 404;

export const allSaved = () => Promise.all([...unsaved].map((save) => save.done));
beforeReload.add(allSaved);

/** Why a drawing isn't saved yet, or null when nothing is wrong. */
export const saveProblem = () => [...unsaved].find((save) => save.problem)?.problem ?? null;

async function run(save: Save) {
  unsaved.add(save);
  while (save.picture) {
    const picture = save.picture;
    save.sending = true;
    try {
      save.id = (await upload(save.id, await picture))?.id ?? save.id;
      save.problem = null;
      if (save.picture === picture) save.picture = null;
    } catch (err) {
      save.problem = save.picture && errorMessage(err); // no picture: it was deleted meanwhile
    }
    save.sending = false;
    announce();
    if (save.problem) await new Promise((resolve) => setTimeout(resolve, RETRY_MS));
  }
  unsaved.delete(save);
}

/** Null if the drawing was deleted here, so there's nothing to save. */
async function upload(id: number | null, body: Blob): Promise<Drawing | null> {
  if (id !== null) {
    try {
      return await api<Drawing>(`/api/drawing/${id}`, { method: 'PUT', body });
    } catch (err) {
      if (!isGone(err)) throw err;
      if (deleted.has(id)) return null;
      // Deleted from another screen meanwhile: keep the work, as a new drawing.
    }
  }
  return api<Drawing>('/api/drawing', { method: 'POST', body });
}

/**
 * The last chance, as the browser closes or reloads the page: there's no time
 * for the queue, so encode at once and ask the browser to finish the sending.
 */
export function saveOnExit(save: Save, canvas: HTMLCanvasElement) {
  // The first save is on its way; another now would make a second drawing.
  if (save.id === null && save.sending) return;
  const bytes = Uint8Array.from(atob(canvas.toDataURL('image/png').split(',')[1]), (c) => c.charCodeAt(0));
  void fetch(save.id === null ? '/api/drawing' : `/api/drawing/${save.id}`, {
    method: save.id === null ? 'POST' : 'PUT',
    body: new Blob([bytes], { type: 'image/png' }),
    // shortcut: browsers only promise to finish 64 KB; a bigger picture may lose
    // its last second or so. The wall's own reloads wait instead (beforeReload).
    keepalive: bytes.length < 60_000,
  }).catch(() => {});
}
