import { useState } from 'react';
import { saveTheme, savedTheme, saveWallpaper, savedWallpaper } from './applyTheme';
import { BUILT_IN_THEMES, CORNERS, FONTS } from './themes';
import { WALLPAPERS } from './wallpapers';

/**
 * Pick this screen's theme. The choice is per device for now (the wall and
 * each phone can differ); a theme maker for the kids comes later.
 */
export function ThemeSettings() {
  const [current, setCurrent] = useState(() => savedTheme().id);
  const [wallpaper, setWallpaper] = useState(() => savedWallpaper().id);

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
              aria-pressed={theme.id === current}
              onClick={() => {
                saveTheme(theme);
                setCurrent(theme.id);
              }}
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
              aria-pressed={w.id === wallpaper}
              onClick={() => {
                saveWallpaper(w);
                setWallpaper(w.id);
              }}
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
