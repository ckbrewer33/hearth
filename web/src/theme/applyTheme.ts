import { BUILT_IN_THEMES, CORNERS, DEFAULT_THEME, FONTS, type Theme } from './themes';
import { DEFAULT_WALLPAPER, WALLPAPERS, type Wallpaper } from './wallpapers';

const STORAGE_KEY = 'hearth.theme';
const WALLPAPER_KEY = 'hearth.wallpaper';

/**
 * Applies a theme by setting CSS variables on <html>. The derived colours
 * (muted text, lines...) are color-mix() formulas in styles.css, so they
 * follow automatically.
 */
export function applyTheme(theme: Theme) {
  const vars: Record<string, string> = {
    '--bg': theme.colors.background,
    '--on-bg': theme.colors.onBackground,
    '--surface': theme.colors.surface,
    '--on-surface': theme.colors.onSurface,
    '--accent': theme.colors.accent,
    '--on-accent': readableOn(theme.colors.accent),
    '--font': FONTS[theme.font].stack,
    '--radius': `${CORNERS[theme.corners].radius}px`,
    // Cards far from the wall's colour (light cards on a dark wall) turn muddy
    // when see-through, so those themes get a more solid glass.
    '--glass-strength': contrastRatio(theme.colors.surface, theme.colors.background) > 3 ? '86%' : '60%',
  };
  const root = document.documentElement.style;
  for (const [name, value] of Object.entries(vars)) root.setProperty(name, value);
}

/** Black or white, whichever reads better on `color` (a #rrggbb hex). */
export function readableOn(color: string): string {
  return contrastRatio(color, '#000000') >= contrastRatio(color, '#ffffff') ? '#141414' : '#ffffff';
}

/** WCAG contrast ratio between two #rrggbb colours: 1 (none) to 21 (black on white). */
export function contrastRatio(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

function luminance(hex: string): number {
  const channel = (i: number) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

// ---- which theme this screen shows ----
// For now the choice is per device, kept in the browser. When people and
// kid-made themes exist, this will come from the database instead.

export function savedTheme(): Theme {
  const fromUrl = new URLSearchParams(window.location.search).get('theme');
  if (fromUrl) localStorage.setItem(STORAGE_KEY, fromUrl);
  const id = fromUrl ?? localStorage.getItem(STORAGE_KEY);
  return BUILT_IN_THEMES.find((t) => t.id === id) ?? DEFAULT_THEME;
}

export function saveTheme(theme: Theme) {
  localStorage.setItem(STORAGE_KEY, theme.id);
  applyTheme(theme);
}

// The wallpaper is chosen per device too, alongside the theme.

export function applyWallpaper(wallpaper: Wallpaper) {
  document.documentElement.style.setProperty('--wallpaper', wallpaper.image);
}

export function savedWallpaper(): Wallpaper {
  const id = localStorage.getItem(WALLPAPER_KEY);
  return WALLPAPERS.find((w) => w.id === id) ?? DEFAULT_WALLPAPER;
}

export function saveWallpaper(wallpaper: Wallpaper) {
  localStorage.setItem(WALLPAPER_KEY, wallpaper.id);
  applyWallpaper(wallpaper);
}
