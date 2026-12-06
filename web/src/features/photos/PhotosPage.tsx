import { useState } from 'react';
import { Icon } from '../../components/Icon';
import { useInterval } from '../../lib/useInterval';
import { usePhotos, usePhotoUpload } from './usePhotos';
import './photos.css';

/** How long each photo stays up in the big view. */
const SHOW_MS = 30_000;

/**
 * Photos on their own page: one big photo at a time (with arrows), or all of
 * them as a collage. Anyone can add photos here; removing them is in Settings.
 */
export function PhotosPage() {
  const { photos, error, reload } = usePhotos(5 * 60_000);
  const upload = usePhotoUpload(reload);
  const [view, setView] = useState<'one' | 'collage'>('one');
  const [index, setIndex] = useState(0);
  useInterval(() => view === 'one' && setIndex((i) => i + 1), SHOW_MS);

  const count = photos?.length ?? 0;
  const photo = count > 0 ? photos![((index % count) + count) % count] : null; // index can go below zero with the left arrow

  return (
    <section className="photos-page">
      <header className="photos-page-header">
        <div className="segmented" role="group" aria-label="View">
          <button type="button" aria-pressed={view === 'one'} onClick={() => setView('one')}>
            One at a time
          </button>
          <button type="button" aria-pressed={view === 'collage'} onClick={() => setView('collage')}>
            Collage
          </button>
        </div>
        <div className="photos-page-status">
          {upload.report && upload.report.added.length > 0 && (
            <span>
              Added {upload.report.added.length} photo{upload.report.added.length > 1 ? 's' : ''}.
            </span>
          )}
          {upload.report && upload.report.refused.length > 0 && (
            <span className="photos-page-error">
              Couldn't add {upload.report.refused.map((r) => r.file).join(', ')}
            </span>
          )}
          {(upload.problem || error) && <span className="photos-page-error">{upload.problem || error}</span>}
        </div>
        <label className="photos-add">
          <Icon name="plus" size={40} />
          {upload.uploading ? `Adding ${upload.uploading}…` : 'Add photos'}
          <input
            type="file"
            accept="image/jpeg,image/png,image/webp"
            multiple
            disabled={upload.uploading !== null}
            onChange={upload.onPick}
            hidden
          />
        </label>
      </header>

      {photos?.length === 0 && <p className="photos-page-empty">No photos yet. Tap Add photos, or add them in Settings → Photos.</p>}

      {view === 'one' && photo && (
        <div className="card photos photos-big">
          <img key={photo.id} className="photos-image photos-whole" src={photo.url} alt={photo.caption || 'Family photo'} />
          {photo.caption && (
            <footer className="photos-caption">
              <span>{photo.caption}</span>
            </footer>
          )}
          {count > 1 && (
            <>
              <button type="button" className="photos-arrow photos-prev" aria-label="Previous photo" onClick={() => setIndex(index - 1)}>
                <Icon name="chevronLeft" size={64} />
              </button>
              <button type="button" className="photos-arrow photos-next" aria-label="Next photo" onClick={() => setIndex(index + 1)}>
                <Icon name="chevronRight" size={64} />
              </button>
            </>
          )}
        </div>
      )}

      {view === 'collage' && count > 0 && (
        <ul className="photos-collage">
          {photos!.map((p, i) => (
            <li key={p.id}>
              {/* Tap a photo to see it big. */}
              <button type="button" onClick={() => (setIndex(i), setView('one'))}>
                <img src={p.url} alt={p.caption || 'Family photo'} loading="lazy" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
