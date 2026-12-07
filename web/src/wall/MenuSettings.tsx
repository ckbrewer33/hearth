import { Icon } from '../components/Icon';
import { useWallMenu } from './useWallMenu';
import { PAGES } from './Wall';

/** Which pages show in the menu down the left of the wall. Home and Settings always do. */
export function MenuSettings() {
  const { hidden, loaded, error, setHidden } = useWallMenu();

  return (
    <section className="panel">
      <h2>Wall menu</h2>
      <p className="hint">Choose the pages in the menu down the left of the wall. Home and Settings are always there.</p>
      {error && <p className="form-error">{error}</p>}
      {loaded && (
        <ul className="rows">
          {PAGES.filter((page) => page.id !== 'home').map((page) => {
            const shown = !hidden.includes(page.id);
            return (
              <li key={page.id} className="row">
                <label className="check-label row-main">
                  <input
                    type="checkbox"
                    checked={shown}
                    onChange={() => setHidden(shown ? [...hidden, page.id] : hidden.filter((id) => id !== page.id))}
                  />
                  <Icon name={page.icon} size={24} />
                  {page.label}
                </label>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
