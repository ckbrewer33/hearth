import { useState } from 'react';
import { saveTheme, savedTheme, saveWallpaper, savedWallpaper } from './applyTheme';
import type { Theme } from './themes';
import type { Wallpaper } from './wallpapers';

/**
 * This screen's theme and wallpaper, and how to change them. Shared by the
 * wall's Theme page (for the kids) and Settings → Theme. The choice is kept in
 * the browser, per screen, so it needs no server call and no parent's PIN.
 */
export function useThemeChoice() {
  const [theme, setTheme] = useState(savedTheme);
  const [wallpaper, setWallpaper] = useState(savedWallpaper);

  return {
    theme,
    wallpaper,
    chooseTheme: (next: Theme) => {
      saveTheme(next);
      setTheme(next);
    },
    chooseWallpaper: (next: Wallpaper) => {
      saveWallpaper(next);
      setWallpaper(next);
    },
  };
}
