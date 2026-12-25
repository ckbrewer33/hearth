/**
 * The drawing board: pens, undo and the picture itself, on plain canvases.
 * React never sees a stroke's points, so nothing re-renders while drawing.
 */

/** Every drawing is this size, whatever window it's made in, so it looks the same everywhere. */
export const PAPER_WIDTH = 1920;
export const PAPER_HEIGHT = 1080;

/** Paper and ink are part of the picture, not the theme, so they're fixed colours. */
const PAPER = '#ffffff';

/** Widths are px on the paper. */
const PENS = {
  pencil: { width: 6, alpha: 1 },
  marker: { width: 26, alpha: 1 },
  highlighter: { width: 60, alpha: 0.4 },
  eraser: { width: 80, alpha: 1 },
};
export type Pen = keyof typeof PENS;
export const HIGHLIGHTER_ALPHA = PENS.highlighter.alpha;

type Stroke = { pen: Pen; color: string; points: number[] }; // x, y, x, y...
type Step = Stroke | 'clear';

// shortcut: Undo goes back this many steps; older ones are painted into the
// base picture for good. Steps are kept as points and replayed, because a copy
// of the picture per step would be 8 MB each. Raise it if someone runs out.
const UNDO_STEPS = 100;

export class Board {
  /** Strokes being drawn now, one per finger. */
  private live = new Map<number, Stroke>();
  private steps: Step[] = [];
  /** The picture before `steps`: what was opened, plus steps too old to undo. */
  private base = document.createElement('canvas');
  private baseHasInk = false;
  private basePaint: CanvasRenderingContext2D;
  private paint: CanvasRenderingContext2D;
  private overlayPaint: CanvasRenderingContext2D;

  /**
   * `overlay` lies over `canvas` and holds only highlighter strokes in
   * progress, painted solid; CSS makes the whole layer see-through, so a stroke
   * doesn't darken where it crosses itself. `onChange` runs after every step.
   */
  constructor(
    readonly canvas: HTMLCanvasElement,
    private overlay: HTMLCanvasElement,
    private onChange: () => void,
  ) {
    for (const c of [canvas, overlay, this.base]) {
      c.width = PAPER_WIDTH;
      c.height = PAPER_HEIGHT;
    }
    this.paint = canvas.getContext('2d', { alpha: false })!;
    this.basePaint = this.base.getContext('2d', { alpha: false })!;
    this.overlayPaint = overlay.getContext('2d')!;
    this.load(null);
  }

  /** Starts over with a picture, or blank paper. Undo can't go back past this. */
  load(picture: ImageBitmap | null) {
    this.live.clear();
    this.steps = [];
    this.baseHasInk = picture !== null;
    blank(this.basePaint);
    if (picture) this.basePaint.drawImage(picture, 0, 0);
    this.repaint();
  }

  start(finger: number, pen: Pen, color: string, x: number, y: number) {
    const stroke = { pen, color, points: [x, y] };
    this.live.set(finger, stroke);
    if (pen === 'highlighter') this.overlay.hidden = false;
    trace(this.livePaint(stroke), stroke, 1, true); // a dot, in case it's only a tap
  }

  /** Extends a finger's stroke, painting only what's new. */
  move(finger: number, points: number[]) {
    const stroke = this.live.get(finger);
    if (!stroke) return;
    const from = stroke.points.length / 2;
    stroke.points.push(...points);
    trace(this.livePaint(stroke), stroke, from, false);
  }

  end(finger: number) {
    const stroke = this.live.get(finger);
    if (!stroke) return;
    this.live.delete(finger);
    if (stroke.pen === 'highlighter') {
      ink(this.paint, stroke);
      this.repaintOverlay();
    } else {
      trace(this.paint, stroke, stroke.points.length / 2, true); // the last bit, up to the finger
    }
    this.add(stroke);
  }

  /** Ends every stroke in progress, before the picture is put away. */
  finish() {
    for (const finger of [...this.live.keys()]) this.end(finger);
  }

  undo() {
    if (!this.steps.pop()) return;
    this.repaint();
    this.onChange();
  }

  clear() {
    this.finish();
    if (!this.hasInk()) return;
    blank(this.paint);
    this.add('clear');
  }

  canUndo() {
    return this.steps.length > 0;
  }

  /** False for paper with nothing on it (rubbing out blank paper doesn't count). */
  hasInk() {
    const drawn = this.steps.slice(this.steps.lastIndexOf('clear') + 1);
    const cleared = drawn.length < this.steps.length;
    return (this.baseHasInk && !cleared) || drawn.some(leavesInk);
  }

  private add(step: Step) {
    this.steps.push(step);
    if (this.steps.length > UNDO_STEPS) {
      const oldest = this.steps.shift()!;
      apply(this.basePaint, oldest);
      this.baseHasInk = oldest !== 'clear' && (this.baseHasInk || leavesInk(oldest));
    }
    this.onChange();
  }

  private repaint() {
    this.paint.globalAlpha = 1;
    this.paint.drawImage(this.base, 0, 0);
    for (const step of this.steps) apply(this.paint, step);
    // Another finger may still be drawing while someone taps Undo.
    for (const stroke of this.live.values()) if (stroke.pen !== 'highlighter') ink(this.paint, stroke);
    this.repaintOverlay();
  }

  private repaintOverlay() {
    const strokes = [...this.live.values()].filter((stroke) => stroke.pen === 'highlighter');
    this.overlayPaint.clearRect(0, 0, PAPER_WIDTH, PAPER_HEIGHT);
    for (const stroke of strokes) trace(this.overlayPaint, stroke, 1, true);
    this.overlay.hidden = strokes.length === 0; // an empty layer still costs the Pi
  }

  private livePaint(stroke: Stroke) {
    return stroke.pen === 'highlighter' ? this.overlayPaint : this.paint;
  }
}

const leavesInk = (step: Step) => step !== 'clear' && step.pen !== 'eraser';

function apply(paint: CanvasRenderingContext2D, step: Step) {
  if (step === 'clear') blank(paint);
  else ink(paint, step);
}

function blank(paint: CanvasRenderingContext2D) {
  paint.globalAlpha = 1;
  paint.fillStyle = PAPER;
  paint.fillRect(0, 0, PAPER_WIDTH, PAPER_HEIGHT);
}

/** A whole stroke as one line, so a see-through one is even all along. */
function ink(paint: CanvasRenderingContext2D, stroke: Stroke) {
  trace(paint, stroke, 1, true, PENS[stroke.pen].alpha);
}

/**
 * Paints a stroke from its `from`th point on. The line curves between the
 * midpoints of its points, using each point as the bend, which rounds off the
 * corners; `toEnd` adds the straight bit from the last midpoint to the last point.
 */
function trace(paint: CanvasRenderingContext2D, { pen, color, points }: Stroke, from: number, toEnd: boolean, alpha = 1) {
  const x = (i: number) => points[2 * i];
  const y = (i: number) => points[2 * i + 1];
  const midX = (i: number) => (x(i - 1) + x(i)) / 2;
  const midY = (i: number) => (y(i - 1) + y(i)) / 2;
  const count = points.length / 2;

  paint.globalAlpha = alpha;
  paint.lineCap = paint.lineJoin = 'round';
  paint.lineWidth = PENS[pen].width;
  paint.strokeStyle = pen === 'eraser' ? PAPER : color;
  paint.beginPath();
  if (from < 2) paint.moveTo(x(0), y(0));
  else paint.moveTo(midX(from - 1), midY(from - 1));
  for (let i = from; i < count; i++) paint.quadraticCurveTo(x(i - 1), y(i - 1), midX(i), midY(i));
  // The hair's breadth is for a single tap: a line of no length paints nothing, not even its round ends.
  if (toEnd) paint.lineTo(x(count - 1) + 0.01, y(count - 1));
  paint.stroke();
}
