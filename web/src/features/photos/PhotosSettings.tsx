import { useState, type ChangeEvent } from 'react';
import { api, errorMessage } from '../../lib/api';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { usePhotos, type Photo, type UploadResult } from './usePhotos';

export function PhotosSettings() {
  const { photos, error, reload, setCaption, remove } = usePhotos();
  const [uploading, setUploading] = useState<number | null>(null);
  const [report, setReport] = useState<UploadResult | null>(null);
  const [problem, setProblem] = useState<string | null>(null);

  async function onPick(event: ChangeEvent<HTMLInputElement>) {
    // Copy what we need before awaiting: React may reuse the event object.
    const input = event.currentTarget;
    const files = [...(input.files ?? [])];
    if (files.length === 0) return;

    const form = new FormData();
    for (const file of files) form.append('photos', file);

    setUploading(files.length);
    setReport(null);
    setProblem(null);
    try {
      setReport(await api<UploadResult>('/api/photos', { method: 'POST', body: form }));
    } catch (err) {
      setProblem(errorMessage(err));
    } finally {
      setUploading(null);
      input.value = ''; // allow picking the same files again
      await reload();
    }
  }

  return (
    <>
      <section className="panel">
        <h2>Add photos</h2>
        <p className="hint">JPEG, PNG or WebP, up to 40 MB each. The wall shows a new one every 30 seconds.</p>
        <label className="btn btn-primary upload-button">
          {uploading ? `Uploading ${uploading} photo${uploading > 1 ? 's' : ''}…` : 'Choose photos'}
          <input
            type="file"
            accept="image/jpeg,image/png,image/webp"
            multiple
            disabled={uploading !== null}
            onChange={onPick}
            hidden
          />
        </label>
        {report && report.added.length > 0 && (
          <p className="form-ok">
            Added {report.added.length} photo{report.added.length > 1 ? 's' : ''}.
          </p>
        )}
        {report?.refused.map((r) => (
          <p key={r.file} className="form-error">
            {r.file}: {r.reason}
          </p>
        ))}
        {(problem || error) && <p className="form-error">{problem || error}</p>}
      </section>

      <section className="panel">
        <h2>On the wall {photos && `(${photos.length})`}</h2>
        {photos?.length === 0 && <p className="hint">No photos yet.</p>}
        <ul className="photo-grid">
          {photos?.map((photo) => (
            <PhotoTile key={photo.id} photo={photo} onCaption={setCaption} onRemove={remove} />
          ))}
        </ul>
      </section>
    </>
  );
}

function PhotoTile({
  photo,
  onCaption,
  onRemove,
}: {
  photo: Photo;
  onCaption: (id: number, caption: string) => Promise<boolean>;
  onRemove: (id: number) => Promise<boolean>;
}) {
  const [caption, setCaptionText] = useState(photo.caption);

  return (
    <li className="photo-tile">
      <img src={photo.url} alt={photo.caption || 'Family photo'} loading="lazy" />
      <input
        className="inline-input"
        value={caption}
        placeholder="Caption (optional)"
        maxLength={120}
        onChange={(e) => setCaptionText(e.target.value)}
        onBlur={() => caption.trim() !== photo.caption && void onCaption(photo.id, caption)}
        onKeyDown={(e) => e.key === 'Enter' && e.currentTarget.blur()}
        aria-label="Caption"
      />
      <ConfirmButton label="Remove" confirmLabel="Remove photo?" onConfirm={() => onRemove(photo.id)} />
    </li>
  );
}
