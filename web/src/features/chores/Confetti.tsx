import { useState, type CSSProperties } from 'react';

const between = (min: number, max: number) => min + Math.random() * (max - min);

/** One burst of confetti over its (positioned) parent, in the colours chores.css gives it. */
export function Confetti({ onEnd }: { onEnd: () => void }) {
  // Rolled once: the 30-second refresh re-renders this, and the pieces mustn't jump.
  const [pieces] = useState(() =>
    Array.from({ length: 36 }, () => ({
      '--x': `${between(-320, 320)}px`,
      '--up': `${between(-420, -120)}px`,
      '--down': `${between(250, 650)}px`,
      '--spin': `${between(-900, 900)}deg`,
    })),
  );
  return (
    // Every piece takes the same time, so the first to finish means they all have.
    <div className="confetti" aria-hidden="true" onAnimationEnd={onEnd}>
      {pieces.map((style, i) => (
        <span key={i} style={style as CSSProperties} />
      ))}
    </div>
  );
}
