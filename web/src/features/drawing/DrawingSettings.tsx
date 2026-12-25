import { ConfirmButton } from '../../settings/ConfirmButton';
import { drawingDate, useDrawings } from './useDrawing';
import './drawing.css';

/** Every drawing, to look through and tidy up. Drawings are made on the wall's Draw page. */
export function DrawingSettings() {
  const { drawings, error, remove } = useDrawings();

  return (
    <section className="panel">
      <h2>Drawings {drawings && `(${drawings.length})`}</h2>
      <p className="hint">Anyone can draw on the wall's Draw page, carry on with any drawing, or delete one from the gallery there.</p>
      {error && <p className="form-error">{error}</p>}
      {drawings?.length === 0 && <p className="hint">No drawings yet.</p>}
      <ul className="photo-grid">
        {drawings?.map((d) => (
          <li key={d.id} className="photo-tile">
            <img className="drawing-thumb" src={d.url} alt={`Drawing from ${drawingDate(d)}`} loading="lazy" />
            <span>{drawingDate(d)}</span>
            <ConfirmButton label="Remove" confirmLabel="Remove drawing?" onConfirm={() => remove(d.id)} />
          </li>
        ))}
      </ul>
    </section>
  );
}
