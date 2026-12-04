import { useState } from 'react';
import { useInterval } from '../../lib/useInterval';
import type { Photo } from './usePhotos';
import './photos.css';

/** How long each photo stays up. */
const SHOW_MS = 30_000;

/** One photo at a time, filling the card, moving on every 30 seconds. */
export function PhotosWidget({ photos }: { photos: Photo[] | null }) {
  // Start somewhere random, so a reload doesn't always show the same photo first.
  const [index, setIndex] = useState(() => Math.floor(Math.random() * 1000));
  useInterval(() => setIndex((i) => i + 1), SHOW_MS);

  if (!photos || photos.length === 0) {
    return (
      <section className="card photos photos-empty">
        <div className="photos-image photos-placeholder" aria-hidden="true" />
        <footer className="photos-caption">
          <span>{photos ? 'Add family photos in Settings' : ''}</span>
        </footer>
      </section>
    );
  }

  const photo = photos[index % photos.length];
  return (
    <section className="card photos">
      {/* A new key makes React replace the <img>, which replays the fade-in. */}
      <img key={photo.id} className="photos-image" src={photo.url} alt={photo.caption || 'Family photo'} />
      {photo.caption && (
        <footer className="photos-caption">
          <span>{photo.caption}</span>
        </footer>
      )}
    </section>
  );
}
