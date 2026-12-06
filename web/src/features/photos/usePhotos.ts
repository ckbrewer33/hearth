import { useState, type ChangeEvent } from 'react';
import { api, errorMessage } from '../../lib/api';
import { send, useApi } from '../../lib/useApi';

/** Matches Photo in internal/photos/photos.go. */
export type Photo = {
  id: number;
  url: string;
  width: number;
  height: number;
  caption: string;
  createdAt: string;
};

export type UploadResult = {
  added: Photo[];
  refused: { file: string; reason: string }[];
};

export function usePhotos(refreshMs: number | null = null) {
  const { data, error, reload, run } = useApi<Photo[]>('/api/photos', refreshMs);
  return {
    photos: data,
    error,
    reload,
    setCaption: (id: number, caption: string) => run(`/api/photos/${id}`, send('PATCH', { caption })),
    remove: (id: number) => run(`/api/photos/${id}`, send('DELETE')),
  };
}

/** Uploads picked files, then calls `done` (usually the photo list's reload). Used by Settings and the Photos page. */
export function usePhotoUpload(done: () => Promise<void>) {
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
      await done();
    }
  }

  return { uploading, report, problem, onPick };
}
