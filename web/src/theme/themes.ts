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

export const BUILT_IN_THEMES: Theme[] = [
  {
    id: 'hearth',
    name: 'Hearth',
    colors: {
      background: '#17120f',
      onBackground: '#f5ebdf',
      surface: '#251d18',
      onSurface: '#f5ebdf',
      accent: '#e98b3a',
    },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'daylight',
    name: 'Daylight',
    colors: {
      background: '#e9e3da',
      onBackground: '#2a221d',
      surface: '#fffcf7',
      onSurface: '#2a221d',
      accent: '#c4511a',
    },
    font: 'clean',
    corners: 'soft',
  },
  {
    id: 'ocean',
    name: 'Ocean',
    colors: {
      background: '#0a2433',
      onBackground: '#e3f3fa',
      surface: '#103547',
      onSurface: '#e3f3fa',
      accent: '#38c5bd',
    },
    font: 'clean',
    corners: 'square',
  },
  // An example of the kind of theme a kid might make: dark background, light cards.
  {
    id: 'dino',
    name: 'Dino',
    colors: {
      background: '#244a33',
      onBackground: '#f2f7e4',
      surface: '#fdf6dc',
      onSurface: '#2c3a22',
      accent: '#ff7a2f',
    },
    font: 'rounded',
    corners: 'round',
  },
  {
    id: 'storybook',
    name: 'Storybook',
    colors: {
      background: '#3b2a4a',
      onBackground: '#f6eefc',
      surface: '#fbf6ee',
      onSurface: '#33263f',
      accent: '#8a5cc7',
    },
    font: 'storybook',
    corners: 'soft',
  },
];

export const DEFAULT_THEME = BUILT_IN_THEMES[0];
