/**
 * Wallpapers go behind the wall's glass cards. Like themes, they're data:
 * each is a CSS background drawn over the theme's background colour.
 *
 * Every one is soft glows of colour, see-through, over --bg. The theme's
 * background still shows through everywhere, so text drawn on it (--on-bg:
 * the clock, the date) stays readable in every theme. Gradients rather than
 * pictures, so they're sharp at any size and add nothing to download.
 */
export type Wallpaper = { id: string; name: string; image: string };

/** Three glows: top left, bottom right, and a smaller one off-centre. */
function glows(a: string, b: string, c: string): string {
  return [
    `radial-gradient(ellipse 85% 90% at 5% 0%, ${tint(a, 65)}, transparent 70%)`,
    `radial-gradient(ellipse 80% 90% at 100% 100%, ${tint(b, 60)}, transparent 70%)`,
    `radial-gradient(ellipse 55% 60% at 62% 38%, ${tint(c, 45)}, transparent 70%)`,
  ].join(', ');
}

/** A colour at `percent` strength, the rest see-through. */
const tint = (color: string, percent: number) => `color-mix(in oklab, ${color} ${percent}%, transparent)`;

export const WALLPAPERS: Wallpaper[] = [
  { id: 'glow', name: 'Theme glow', image: glows('var(--accent)', 'var(--accent)', 'var(--surface)') },
  { id: 'aurora', name: 'Aurora', image: glows('#2ec4b6', '#7b5cff', '#3ddc84') },
  { id: 'sunset', name: 'Sunset', image: glows('#ff7a59', '#d63a7d', '#ffc857') },
  { id: 'lagoon', name: 'Lagoon', image: glows('#00b4d8', '#1d4ed8', '#5eead4') },
  { id: 'meadow', name: 'Meadow', image: glows('#84cc16', '#0ea5a4', '#facc15') },
  { id: 'berry', name: 'Berry', image: glows('#c026d3', '#f43f5e', '#8b5cf6') },
  { id: 'plain', name: 'Plain', image: 'none' },
];

export const DEFAULT_WALLPAPER = WALLPAPERS[0];
