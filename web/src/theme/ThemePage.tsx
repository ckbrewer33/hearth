import { Icon } from '../components/Icon';
import { CORNERS, BUILT_IN_THEMES, FONTS } from './themes';
import { useThemeChoice } from './useThemeChoice';
import { WALLPAPERS } from './wallpapers';
import './theme.css';

/**
 * The wall's Theme page: anyone, kids included, can change how the wall
 * looks. Each tile is drawn in its own theme's colours, so you see it before
 * you pick it.
 */
export function ThemePage() {
  const { theme, wallpaper, chooseTheme, chooseWallpaper } = useThemeChoice();

  return (
    <section className="theme-page">
      <header className="theme-page-header">
        <h1>Theme</h1>
      </header>
      <section className="card theme-page-section">
        <h2>Colours</h2>
        <div className="theme-tiles">
          {BUILT_IN_THEMES.map((t) => (
            <button
              key={t.id}
              type="button"
              className="theme-tile"
              aria-pressed={t.id === theme.id}
              onClick={() => chooseTheme(t)}
              // The tile shows its own theme's colours, not the current one's: the one place raw theme colours are used.
              style={{
                background: t.colors.background,
                color: t.colors.onBackground,
                fontFamily: FONTS[t.font].stack,
              }}
            >
              <span
                className="theme-tile-card"
                style={{
                  background: t.colors.surface,
                  color: t.colors.onSurface,
                  borderRadius: CORNERS[t.corners].radius / 2,
                }}
              >
                {t.name}
                <span className="theme-tile-accent" style={{ background: t.colors.accent }} />
              </span>
              {t.id === theme.id && <Selected />}
            </button>
          ))}
        </div>
      </section>
      <section className="card theme-page-section">
        <h2>Wallpaper</h2>
        <div className="theme-tiles">
          {WALLPAPERS.map((w) => (
            <button
              key={w.id}
              type="button"
              className="theme-tile theme-tile-wallpaper"
              aria-pressed={w.id === wallpaper.id}
              onClick={() => chooseWallpaper(w)}
              // Drawn with the current theme's variables, so each shows how it looks with this theme.
              style={{ background: `${w.image}, var(--bg)` }}
            >
              <span className="theme-tile-label">{w.name}</span>
              {w.id === wallpaper.id && <Selected />}
            </button>
          ))}
        </div>
      </section>
    </section>
  );
}

/** The tick on the chosen tile. */
function Selected() {
  return (
    <span className="theme-tile-check">
      <Icon name="check" size={32} />
    </span>
  );
}
