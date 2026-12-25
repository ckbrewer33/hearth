import { useLayoutEffect, useRef } from 'react';
import type { Quote } from './useQuote';
import './quote.css';

/**
 * Today's quote, in the wall's header between the clock and the weather,
 * straight on the background. `quote` is undefined while loading and null
 * when there are none.
 */
export function QuoteWidget({ quote }: { quote: Quote | null | undefined }) {
  const box = useRef<HTMLElement>(null);

  // The room is whatever the clock and weather leave, so the text is set as
  // large as fits: again whenever the box changes size (the weather arriving, say).
  // useLayoutEffect is useEffect that runs before the screen is painted, so the wrong size never shows.
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    const observer = new ResizeObserver(() => {
      let size = LARGEST;
      do el.style.fontSize = `${size}px`;
      while (el.scrollHeight > el.clientHeight && --size >= SMALLEST);
    });
    observer.observe(el); // also reports once straight away
    return () => observer.disconnect();
  }, [quote]);

  if (quote === undefined) return null;
  if (quote === null) return <p className="quote quote-empty">Add quotes in Settings → Quotes to see one here each day.</p>;
  return (
    <figure ref={box} className="quote">
      <blockquote>{quote.text}</blockquote>
      {quote.source && <figcaption>{quote.source}</figcaption>}
    </figure>
  );
}

/** Text sizes to try, in px on the stage. */
const LARGEST = 38;
const SMALLEST = 16;
