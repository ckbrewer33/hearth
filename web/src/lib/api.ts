/** An error response from the Go server, carrying its {"error": "..."} message. */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/**
 * Calls the Go API and returns the parsed JSON body.
 * Throws ApiError for error responses, and TypeError if the server can't be reached.
 */
export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  // JSON bodies are strings; uploads (FormData) set their own Content-Type.
  const json = typeof init.body === 'string';
  const res = await fetch(path, {
    ...init,
    headers: json ? { 'Content-Type': 'application/json', ...init.headers } : init.headers,
  });

  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    throw new ApiError(res.status, body?.error ?? `${res.status} ${res.statusText}`);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

/** A readable message for anything caught from api(). */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof TypeError) return "Can't reach the Hearth server";
  return String(err);
}
