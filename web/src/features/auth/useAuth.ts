import { useEffect } from 'react';
import { api, errorMessage, LOCKED_EVENT } from '../../lib/api';
import { send, useApi } from '../../lib/useApi';

/** Matches status in internal/auth/auth.go. */
export type AuthStatus = {
  /** Whether any parent has a PIN. Until one does, Settings are open to anyone. */
  pinSet: boolean;
  /** Whether this browser may change settings right now. */
  unlocked: boolean;
  parentsWithPin: number[];
};

/** Asks the server whether this browser may change settings. */
export const fetchAuthStatus = () => api<AuthStatus>('/api/auth/status');

/** Tries a PIN. Resolves to null if it unlocked, or to a message saying why not. */
export async function unlock(pin: string): Promise<string | null> {
  try {
    await api('/api/auth/unlock', send('POST', { pin }));
    return null;
  } catch (err) {
    return errorMessage(err);
  }
}

/** Ends this browser's session. Settings stay locked until a PIN is entered again. */
export async function lock() {
  await api('/api/auth/lock', send('POST')).catch(() => {});
}

export function useAuth(refreshMs: number | null = null) {
  const { data: status, error, reload } = useApi<AuthStatus>('/api/auth/status', refreshMs);

  // Re-check whenever any request is refused for being locked, so the page
  // can ask for the PIN. (Like a Vue onMounted/onUnmounted pair: the
  // function returned here undoes the setup.)
  useEffect(() => {
    const onLocked = () => void reload();
    window.addEventListener(LOCKED_EVENT, onLocked);
    return () => window.removeEventListener(LOCKED_EVENT, onLocked);
  }, [reload]);

  /** Runs a PIN request, then re-checks. Resolves to null, or to an error message. */
  async function attempt(request: Promise<unknown>): Promise<string | null> {
    try {
      await request;
      return null;
    } catch (err) {
      return errorMessage(err);
    } finally {
      await reload();
    }
  }

  return {
    status,
    error,
    reload,
    unlock: (pin: string) => attempt(api('/api/auth/unlock', send('POST', { pin }))),
    setPin: (personId: number, pin: string) => attempt(api(`/api/auth/pins/${personId}`, send('PUT', { pin }))),
    removePin: (personId: number) => attempt(api(`/api/auth/pins/${personId}`, send('DELETE'))),
  };
}
