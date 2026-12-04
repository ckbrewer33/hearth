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
