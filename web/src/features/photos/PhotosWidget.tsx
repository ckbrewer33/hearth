import { SampleTag } from '../../components/SampleTag';
import './photos.css';

export type Photo = { id: string; url: string | null; caption: string };

/**
 * One photo at a time, filling the card. The real feature will rotate through
 * the family's photos; for now a drawn placeholder stands in (no images are fetched).
 */
export function PhotosWidget({ photo, sample = false }: { photo: Photo; sample?: boolean }) {
  return (
    <section className="card photos">
      {photo.url ? (
        <img className="photos-image" src={photo.url} alt={photo.caption} />
      ) : (
        <div className="photos-image photos-placeholder" aria-hidden="true" />
      )}
      <footer className="photos-caption">
        <span>{photo.caption}</span>
        {sample && <SampleTag />}
      </footer>
    </section>
  );
}
