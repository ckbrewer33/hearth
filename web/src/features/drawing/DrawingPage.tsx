import { useRef, useState, type CSSProperties, type PointerEvent } from 'react';
import { createPortal } from 'react-dom';
import { Icon, type IconName } from '../../components/Icon';
import { errorMessage } from '../../lib/api';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { PinDialog } from '../auth/PinPad';
import { fetchAuthStatus, lock, unlock } from '../auth/useAuth';
import { HIGHLIGHTER_ALPHA, PAPER_HEIGHT, PAPER_WIDTH, type Pen } from './board';
import { drawingDate, useDrawingBoard, useDrawings, type Drawing } from './useDrawing';
import './drawing.css';

/** Ink is part of the picture, not the theme, so these are fixed colours. */
const COLORS = [
  { name: 'Black', hex: '#1a1a1a' },
  { name: 'Grey', hex: '#8a8f98' },
  { name: 'White', hex: '#ffffff' },
  { name: 'Brown', hex: '#8b5a2b' },
  { name: 'Peach', hex: '#ffc9a3' },
  { name: 'Pink', hex: '#ff7eb6' },
  { name: 'Red', hex: '#e5262b' },
  { name: 'Orange', hex: '#ff8a1f' },
  { name: 'Yellow', hex: '#ffd91a' },
  { name: 'Lime', hex: '#9bd62f' },
  { name: 'Green', hex: '#1f9d45' },
  { name: 'Teal', hex: '#12a5a0' },
  { name: 'Light blue', hex: '#63c5ff' },
  { name: 'Blue', hex: '#1f5fe0' },
  { name: 'Purple', hex: '#7b3fd1' },
  { name: 'Magenta', hex: '#d126b8' },
];

const PENS: { id: Pen; label: string; icon: IconName }[] = [
  { id: 'pencil', label: 'Pencil', icon: 'pencil' },
  { id: 'marker', label: 'Marker', icon: 'marker' },
  { id: 'highlighter', label: 'Highlighter', icon: 'highlighter' },
  { id: 'eraser', label: 'Eraser', icon: 'eraser' },
];

/** A drawing board for everyone, with a gallery of what's been drawn. Drawings save themselves. */
export function DrawingPage() {
  const drawing = useDrawingBoard();
  const [pen, setPen] = useState<Pen>('marker');
  const [color, setColor] = useState(COLORS[0].hex);
  const [gallery, setGallery] = useState(false);

  // Each finger is its own pointer, with its own stroke.
  function onDown(e: PointerEvent<HTMLElement>) {
    if (e.button !== 0) return;
    // Keeps this finger's events coming here even when it slides off the paper.
    e.currentTarget.setPointerCapture(e.pointerId);
    drawing.board.current!.start(e.pointerId, pen, color, ...onPaper(e.currentTarget, [e]) as [number, number]);
  }

  function onMove(e: PointerEvent<HTMLElement>) {
    // Screens report faster than the browser redraws; the points in between make
    // curves smooth. Browsers only have this over https or on localhost (the wall).
    const between = e.nativeEvent.getCoalescedEvents?.() ?? [];
    drawing.board.current!.move(e.pointerId, onPaper(e.currentTarget, between.length > 0 ? between : [e]));
  }

  const onEnd = (e: PointerEvent<HTMLElement>) => drawing.board.current!.end(e.pointerId);

  return (
    <section className="drawing-page">
      {/* Hidden rather than removed while the gallery shows, so the picture and its undo stay. */}
      <div className="drawing-desk" hidden={gallery}>
        <div className="card drawing-colors" role="group" aria-label="Colours">
          {COLORS.map((c) => (
            <button
              key={c.hex}
              type="button"
              aria-label={c.name}
              aria-pressed={color === c.hex}
              style={{ background: c.hex }}
              onClick={() => {
                setColor(c.hex);
                if (pen === 'eraser') setPen('marker'); // picking a colour means wanting to draw
              }}
            />
          ))}
        </div>

        <div className="drawing-easel">
          <div
            className="drawing-paper"
            style={{ '--paper-ratio': PAPER_WIDTH / PAPER_HEIGHT } as CSSProperties}
            onPointerDown={onDown}
            onPointerMove={onMove}
            onPointerUp={onEnd}
            onPointerCancel={onEnd}
            onLostPointerCapture={onEnd}
          >
            <canvas ref={drawing.canvas} role="img" aria-label="Drawing paper" />
            <canvas ref={drawing.overlay} style={{ opacity: HIGHLIGHTER_ALPHA }} aria-hidden="true" />
          </div>
          {drawing.problem && (
            <p className="drawing-problem" role="status">
              Not saved yet: {drawing.problem}. Trying again.
            </p>
          )}
        </div>

        <div className="card drawing-tools" role="group" aria-label="Tools">
          {PENS.map((p) => (
            <button key={p.id} type="button" aria-label={p.label} aria-pressed={pen === p.id} onClick={() => setPen(p.id)}>
              <Icon name={p.icon} size={44} />
              {p.label}
            </button>
          ))}
          <button type="button" disabled={!drawing.canUndo} onClick={() => drawing.board.current!.undo()}>
            <Icon name="undo" size={44} />
            Undo
          </button>
          <ConfirmButton
            label={
              <>
                <Icon name="trash" size={44} />
                Clear
              </>
            }
            confirmLabel="Clear it all?"
            onConfirm={() => drawing.board.current!.clear()}
          />
          <button type="button" onClick={drawing.startNew}>
            <Icon name="plus" size={44} />
            New
          </button>
          <button
            type="button"
            onClick={() => {
              drawing.putAway(); // so it's in the gallery too
              setGallery(true);
            }}
          >
            <Icon name="photo" size={44} />
            Gallery
          </button>
        </div>
      </div>

      {gallery && (
        <Gallery
          error={drawing.openError}
          onPick={async (picked) => {
            if (await drawing.open(picked)) setGallery(false);
          }}
          onBack={() => {
            drawing.cancelOpen();
            setGallery(false);
          }}
          onDeleted={drawing.onDeleted}
        />
      )}
    </section>
  );
}

/** Every drawing: anyone can open one to carry on with it, and parents can delete one. */
function Gallery({
  error: openError,
  onPick,
  onBack,
  onDeleted,
}: {
  error: string | null;
  onPick: (drawing: Drawing) => void;
  onBack: () => void;
  onDeleted: (id: number) => void;
}) {
  const { drawings, error, remove } = useDrawings(15_000);
  const deletion = useParentalDelete(async (d) => {
    if (await remove(d.id)) onDeleted(d.id);
  });
  const problem = deletion.error || openError || error;

  return (
    <div className="card drawing-gallery">
      <header className="card-header">
        <h2>Drawings</h2>
        {problem && <p className="card-error">{problem}</p>}
        <button type="button" className="drawing-back" onClick={onBack}>
          <Icon name="chevronLeft" size={40} />
          Back to drawing
        </button>
      </header>
      {drawings?.length === 0 && (
        <p className="card-empty">No drawings yet. Go back and draw something: it saves by itself.</p>
      )}
      <ul>
        {drawings?.map((d) => (
          <li key={d.id}>
            <button
              type="button"
              className="drawing-open"
              aria-label={`Open the drawing from ${drawingDate(d)}`}
              onClick={() => onPick(d)}
            >
              <img src={d.url} alt="" loading="lazy" />
            </button>
            {drawingDate(d)}
            <ConfirmButton
              label={
                <>
                  <Icon name="trash" size={32} />
                  Delete
                </>
              }
              confirmLabel="Delete it?"
              ariaLabel={`Delete the drawing from ${drawingDate(d)}`}
              onConfirm={() => deletion.start(d)}
            />
          </li>
        ))}
      </ul>
      {/* Drawn on the page itself, not in here: the wall's scaled stage would shrink and misplace it (Wall.tsx). */}
      {deletion.asking &&
        createPortal(
          <PinDialog
            title="Deleting is for parents"
            hint="Enter your PIN to delete this drawing."
            onSubmit={deletion.tryPin}
            onCancel={deletion.cancel}
          />,
          document.body,
        )}
    </div>
  );
}

/** Deletes straight away if this browser is unlocked (or no parent has a PIN), and otherwise asks for a PIN first. */
function useParentalDelete(remove: (drawing: Drawing) => Promise<void>) {
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState<string | null>(null);
  /** The drawing the PIN is for, or null once it's cancelled. */
  const wanted = useRef<Drawing | null>(null);

  return {
    asking,
    error,
    async start(drawing: Drawing) {
      setError(null);
      try {
        if ((await fetchAuthStatus()).unlocked) return await remove(drawing);
        wanted.current = drawing;
        setAsking(true);
      } catch (err) {
        setError(errorMessage(err));
      }
    },
    async tryPin(pin: string) {
      const message = await unlock(pin);
      if (message) return message;
      setAsking(false);
      // The PIN was for this one deletion, so lock again whatever happens, but only once it's finished.
      try {
        if (wanted.current) await remove(wanted.current);
      } finally {
        lock();
      }
      return null;
    },
    cancel() {
      wanted.current = null; // the PIN may be on its way already
      setAsking(false);
    },
  };
}

/** Where on the paper pointer events are, as x, y, x, y..., however the wall has been scaled to fit the window. */
function onPaper(paper: HTMLElement, events: { clientX: number; clientY: number }[]): number[] {
  const box = paper.getBoundingClientRect();
  return events.flatMap((e) => [
    ((e.clientX - box.left) / box.width) * PAPER_WIDTH,
    ((e.clientY - box.top) / box.height) * PAPER_HEIGHT,
  ]);
}
