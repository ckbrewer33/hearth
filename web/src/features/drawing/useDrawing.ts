import { useEffect, useRef, useState } from 'react';
import { ApiError, errorMessage } from '../../lib/api';
import { useApi } from '../../lib/useApi';
import { beforeReload } from '../../lib/useAutoReload';
import { Board } from './board';
import { allSaved, deleteDrawing, dropSave, isDeleted, queueSave, SAVE_EVENT, saveOnExit, saveProblem, savesFor } from './saves';

/** Matches Drawing in internal/drawing/drawing.go. */
export type Drawing = {
  id: number;
  /** Changes whenever the picture does. */
  url: string;
  updatedAt: string;
};

/** How soon after a stroke the picture is saved. */
const SAVE_MS = 1500;

/** Every drawing, most recently changed first. */
export function useDrawings(refreshMs: number | null = null) {
  const { data, error, reload } = useApi<Drawing[]>('/api/drawing', refreshMs);
  const [removeError, setRemoveError] = useState<string | null>(null);

  // The gallery can open while its newest drawing is still being saved.
  useEffect(() => {
    window.addEventListener(SAVE_EVENT, reload);
    return () => window.removeEventListener(SAVE_EVENT, reload);
  }, [reload]);

  /** Resolves to false (and shows the error) if it failed. */
  async function remove(id: number): Promise<boolean> {
    setRemoveError(null);
    try {
      await deleteDrawing(id);
    } catch (err) {
      setRemoveError(errorMessage(err));
      return false;
    }
    await reload();
    return true;
  }

  return { drawings: data, error: removeError ?? error, remove };
}

/** The date under a drawing: when it was last drawn on. */
export const drawingDate = (drawing: Drawing) =>
  new Date(drawing.updatedAt).toLocaleDateString([], { month: 'short', day: 'numeric', year: 'numeric' });

/** The board on the page, saving itself as it's drawn on. Put the two refs on its canvases. */
export function useDrawingBoard() {
  const canvas = useRef<HTMLCanvasElement>(null);
  const overlay = useRef<HTMLCanvasElement>(null);
  const board = useRef<Board | null>(null);
  const save = useRef(savesFor(null));
  /** Set while there's something drawn that isn't queued to be saved. */
  const timer = useRef<number | undefined>(undefined);
  /** Counts gallery taps, so a slow picture can't open after another was picked. */
  const opening = useRef(0);
  const [canUndo, setCanUndo] = useState(false);
  const [problem, setProblem] = useState(saveProblem);
  const [openError, setOpenError] = useState<string | null>(null);

  /** Queues the picture as it is right now, if it has changed. */
  function flush() {
    if (timer.current === undefined) return;
    clearTimeout(timer.current);
    timer.current = undefined;
    if (!board.current!.hasInk() && dropSave(save.current)) return;
    const { canvas } = board.current!;
    // toBlob copies the picture now and encodes it later, so drawing on or starting another is safe.
    queueSave(
      save.current,
      new Promise((resolve, reject) =>
        canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("Couldn't read the drawing"))), 'image/png'),
      ),
    );
  }

  /** Before this drawing leaves the board. */
  function putAway() {
    board.current?.finish();
    flush();
  }

  function show(picture: ImageBitmap | null, id: number | null) {
    putAway();
    save.current = savesFor(id);
    board.current!.load(picture);
    setCanUndo(false);
  }

  useEffect(() => {
    board.current = new Board(canvas.current!, overlay.current!, () => {
      setCanUndo(board.current!.canUndo());
      // Not restarted by the next stroke, or nonstop scribbling would never be saved.
      timer.current ??= window.setTimeout(flush, SAVE_MS);
    });

    const onSave = () => setProblem(saveProblem());
    const onHide = () => document.visibilityState === 'hidden' && putAway();
    const onExit = () => {
      board.current!.finish();
      const dirty = timer.current !== undefined || save.current.picture !== null;
      if (dirty && (save.current.id !== null || board.current!.hasInk())) saveOnExit(save.current, board.current!.canvas);
      clearTimeout(timer.current);
      timer.current = undefined;
    };
    const onReload = () => {
      putAway();
      return allSaved();
    };
    window.addEventListener(SAVE_EVENT, onSave);
    window.addEventListener('pagehide', onExit);
    document.addEventListener('visibilitychange', onHide);
    beforeReload.add(onReload);
    return () => {
      putAway();
      opening.current++;
      window.removeEventListener(SAVE_EVENT, onSave);
      window.removeEventListener('pagehide', onExit);
      document.removeEventListener('visibilitychange', onHide);
      beforeReload.delete(onReload);
    };
    // Everything above works through refs, so the first render's functions stay good.
  }, []);

  return {
    canvas,
    overlay,
    board,
    canUndo,
    problem,
    openError,
    putAway,
    startNew: () => show(null, null),
    /** After a drawing is deleted: if it was the one on the board, starts a new one. */
    onDeleted(id: number) {
      if (save.current.id === id) show(null, null);
    },
    /** Shows a saved drawing, to carry on with. Resolves to false if it didn't open. */
    async open(drawing: Drawing): Promise<boolean> {
      const turn = ++opening.current;
      setOpenError(null);
      try {
        // If this one is still being saved, the newest picture is here, not on the server.
        const picture = await createImageBitmap(await (savesFor(drawing.id).picture ?? download(drawing.url)));
        if (turn !== opening.current) return false;
        if (isDeleted(drawing.id)) throw new ApiError(404, GONE);
        show(picture, drawing.id);
        return true;
      } catch (err) {
        if (turn === opening.current) setOpenError(errorMessage(err));
        return false;
      }
    },
    /** Forgets a drawing that's still opening. */
    cancelOpen() {
      opening.current++;
      setOpenError(null);
    },
  };
}

const GONE = 'That drawing is gone';

async function download(url: string): Promise<Blob> {
  const res = await fetch(url);
  if (!res.ok) throw new ApiError(res.status, res.status === 404 ? GONE : "Couldn't open that drawing");
  return res.blob();
}
