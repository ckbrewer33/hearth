import { useState } from 'react';
import { saveTheme, savedTheme } from './applyTheme';
import { BUILT_IN_THEMES } from './themes';

/**
 * A temporary theme switcher, shown only in `make dev` so you can compare
 * themes. It will be replaced by a proper settings screen (and the kids'
 * theme maker). On the wall, `?theme=dino` in the URL also works.
 */
export function ThemePicker() {
  const [current, setCurrent] = useState(() => savedTheme().id);

  return (
    <div className="theme-picker">
      {BUILT_IN_THEMES.map((theme) => (
        <button
          key={theme.id}
          aria-pressed={theme.id === current}
          onClick={() => {
            saveTheme(theme);
            setCurrent(theme.id);
          }}
          style={{ background: theme.colors.surface, color: theme.colors.onSurface }}
        >
          <span className="theme-swatch" style={{ background: theme.colors.accent }} />
          {theme.name}
        </button>
      ))}
    </div>
  );
}
