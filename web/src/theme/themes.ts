/**
 * A theme is plain data, so built-in themes and (later) themes the kids make
 * and save in the database work exactly the same way: applyTheme() turns one
 * into CSS variables.
 *
 * A theme picks five colours, a font and a corner style. Everything else
 * (muted text, divider lines, raised surfaces, text on the accent colour) is
 * derived from those, and sizes are never themeable, so no theme can make the
 * wall unreadable or break its layout.
 */
export type Theme = {
  id: string;
  name: string;
  colors: {
    /** The wall behind the cards. */
    background: string;
    /** Text drawn straight on the background: the clock, the date, the weather. */
    onBackground: string;
    /** The cards. */
    surface: string;
    /** Text on the cards. */
    onSurface: string;
    /** Buttons, check marks, highlights. */
    accent: string;
  };
  font: FontId;
  corners: Corners;
};

/** Fonts are bundled with the app (see main.tsx), so the Pi shows the same thing as your laptop. */
export const FONTS = {
  clean: { label: 'Clean', stack: "'Inter Variable', sans-serif" },
  rounded: { label: 'Rounded', stack: "'Nunito Variable', sans-serif" },
  storybook: { label: 'Storybook', stack: "'Fraunces Variable', serif" },
} as const;
export type FontId = keyof typeof FONTS;

export const CORNERS = {
  square: { label: 'Square', radius: 10 },
  soft: { label: 'Soft', radius: 36 },
  round: { label: 'Round', radius: 56 },
} as const;
export type Corners = keyof typeof CORNERS;

/*
 * Quiet on purpose: the wall is for the family's calendar, chores and lists,
 * so a theme should recede. Cards sit only a step away from the wall in tone,
 * and each theme has one muted accent.
 */
export const BUILT_IN_THEMES: Theme[] = [
  // Dark
  {
    id: 'walnut',
    name: 'Walnut',
    colors: { background: '#1b1917', onBackground: '#eae0d5', surface: '#26231f', onSurface: '#eae0d5', accent: '#c6ac8f' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'slate',
    name: 'Slate',
    colors: { background: '#1e2125', onBackground: '#e9ecef', surface: '#292d32', onSurface: '#e9ecef', accent: '#8d99ae' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'moss',
    name: 'Moss',
    colors: { background: '#1f2b24', onBackground: '#e6e8df', surface: '#29382f', onSurface: '#e6e8df', accent: '#a3b18a' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'harbor',
    name: 'Harbor',
    colors: { background: '#15233a', onBackground: '#f1faee', surface: '#1d2f4a', onSurface: '#f1faee', accent: '#a8dadc' },
    font: 'clean',
    corners: 'soft',
  },
  // Light
  {
    id: 'sand',
    name: 'Sand',
    colors: { background: '#e8e2da', onBackground: '#3b332c', surface: '#f5f1ec', onSurface: '#3b332c', accent: '#9a7658' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'mist',
    name: 'Mist',
    colors: { background: '#e4e7ea', onBackground: '#212529', surface: '#f5f6f8', onSurface: '#212529', accent: '#457b9d' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'sage',
    name: 'Sage',
    colors: { background: '#d9d8cd', onBackground: '#2c3a30', surface: '#efeee7', onSurface: '#2c3a30', accent: '#588157' },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'linen',
    name: 'Linen',
    colors: { background: '#ebe7d3', onBackground: '#3d405b', surface: '#f8f6ec', onSurface: '#3d405b', accent: '#5e957b' },
    font: 'clean',
    corners: 'soft',
  },
];

export const DEFAULT_THEME = BUILT_IN_THEMES[0];
