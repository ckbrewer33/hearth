import { ConfirmButton } from '../../settings/ConfirmButton';
import { usePoints } from './usePoints';

/** House points are given on the wall's Points page; here they can be started over. */
export function PointsSettings() {
  const { standings, error, reset } = usePoints();

  return (
    <section className="panel">
      <h2>House points</h2>
      <p className="hint">
        Each kid has an hourglass on the wall's Points page, where you add and take away points. To hide the page, use
        Settings → Menu.
      </p>
      {error && <p className="form-error">{error}</p>}
      {standings?.length === 0 && <p className="hint">Add your kids in Settings → Family first.</p>}
      {standings && standings.length > 0 && (
        <>
          <ul className="rows">
            {standings.map(({ person, points }) => (
              <li key={person.id} className="row">
                <span className="row-main">{person.name}</span>
                <strong>{points}</strong>
              </li>
            ))}
          </ul>
          <div className="field-row">
            <ConfirmButton label="Start everyone at 0" confirmLabel="Tap again to reset all points" onConfirm={reset} />
          </div>
        </>
      )}
    </section>
  );
}
