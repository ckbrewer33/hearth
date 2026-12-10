import { BUILT_IN_THEMES, CORNERS, FONTS } from './themes';
import { useThemeChoice } from './useThemeChoice';
import { WALLPAPERS } from './wallpapers';

/**
 * Pick this screen's theme. The choice is per device for now (the wall and
 * each phone can differ). The wall has the same choice on its Theme page, for
 * the kids; a theme maker for them comes later.
 */
export function ThemeSettings() {
  const { theme: current, wallpaper, chooseTheme, chooseWallpaper } = useThemeChoice();

  return (
    <>
      <section className="panel">
        <h2>Theme</h2>
        <p className="hint">Applies to this screen only. Pick it on the wall to change the wall.</p>
        <div className="theme-grid">
          {BUILT_IN_THEMES.map((theme) => (
            <button
              key={theme.id}
              className="theme-option"
              aria-pressed={theme.id === current.id}
              onClick={() => chooseTheme(theme)}
              style={{
                background: theme.colors.background,
                color: theme.colors.onBackground,
                fontFamily: FONTS[theme.font].stack,
                borderRadius: CORNERS[theme.corners].radius / 2,
              }}
            >
              <span className="theme-option-name">{theme.name}</span>
              <span
                className="theme-option-card"
                style={{
                  background: theme.colors.surface,
                  color: theme.colors.onSurface,
                  borderRadius: CORNERS[theme.corners].radius / 3,
                }}
              >
                Card text
                <span className="theme-option-accent" style={{ background: theme.colors.accent }} />
              </span>
            </button>
          ))}
        </div>
      </section>
      <section className="panel">
        <h2>Wallpaper</h2>
        <p className="hint">Behind the glass cards, in this theme's colours. Also for this screen only.</p>
        <div className="theme-grid">
          {WALLPAPERS.map((w) => (
            <button
              key={w.id}
              className="theme-option wallpaper-option"
              aria-pressed={w.id === wallpaper.id}
              onClick={() => chooseWallpaper(w)}
              // The theme's own variables, so each preview shows how it looks with the current theme.
              style={{ background: `${w.image}, var(--bg)` }}
            >
              <span className="theme-option-name">{w.name}</span>
            </button>
          ))}
        </div>
      </section>
    </>
  );
}
