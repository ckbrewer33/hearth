import { useId } from 'react';

/**
 * An hourglass filled with a kid's colour. `fill` (0 to 1) is how much sand
 * has run into the bottom; the rest waits in the top.
 */
export function Hourglass({ fill, color }: { fill: number; color: string }) {
  const f = Math.min(1, Math.max(0, fill));
  // The glass: two bulbs meeting at a narrow neck at y = 160.
  const glass = 'M34 32 C34 112 94 132 94 160 C94 188 34 208 34 288 L166 288 C166 208 106 188 106 160 C106 132 166 112 166 32 Z';
  // useId gives each hourglass its own clip-path id, unique on the page.
  const clip = useId();

  return (
    <svg className="hourglass" viewBox="0 0 200 320" aria-hidden="true">
      <defs>
        <clipPath id={clip}>
          <path d={glass} />
        </clipPath>
      </defs>
      <path className="hourglass-glass" d={glass} />
      <g clipPath={`url(#${clip})`} fill={color}>
        {/* Sand still to fall: settled at the bottom of the top bulb, against the neck. */}
        <rect className="hourglass-sand hourglass-sand-top" x="0" y="32" width="200" height="128" style={{ transform: `scaleY(${1 - f})` }} />
        <rect className="hourglass-sand" x="0" y="160" width="200" height="128" style={{ transform: `scaleY(${f})` }} />
        {f > 0 && f < 1 && <rect x="98" y="150" width="4" height="138" />}
      </g>
      <rect className="hourglass-cap" x="20" y="12" width="160" height="22" rx="8" />
      <rect className="hourglass-cap" x="20" y="286" width="160" height="22" rx="8" />
    </svg>
  );
}
