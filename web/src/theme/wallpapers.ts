/**
 * Wallpapers go behind the wall's glass cards. Like themes, they're data:
 * each is a CSS background drawn over the theme's background colour.
 *
 * They're kept faint, and drawn from the theme's own colours, so whatever the
 * theme, the wall stays calm and the cards are what you look at. Drawn in CSS
 * (no pictures), so they're sharp at any size and add nothing to download.
 */
export type Wallpaper = { id: string; name: string; image: string };

/** A colour at `percent` strength, the rest see-through. */
const tint = (color: string, percent: number) => `color-mix(in oklab, ${color} ${percent}%, transparent)`;

/** Fine mid-grey noise, like paper: it lightens a dark wall and darkens a light one by the same hair. */
const GRAIN = `url("data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='240' height='240'><filter id='n'><feTurbulence type='fractalNoise' baseFrequency='.85' numOctaves='3' stitchTiles='stitch'/><feColorMatrix values='0 0 0 0 .5 0 0 0 0 .5 0 0 0 0 .5 .14 0 0 0 0'/></filter><rect width='100%' height='100%' filter='url(%23n)'/></svg>")`;

export const WALLPAPERS: Wallpaper[] = [
  { id: 'plain', name: 'Plain', image: 'none' },
  {
    id: 'glow',
    name: 'Soft light',
    image: `radial-gradient(ellipse 90% 80% at 0% 0%, ${tint('var(--accent)', 14)}, transparent 70%)`,
  },
  { id: 'grain', name: 'Paper', image: GRAIN },
];

export const DEFAULT_WALLPAPER = WALLPAPERS[0];
