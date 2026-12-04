import { send, useApi } from '../../lib/useApi';

/** Matches status in internal/google/google.go. */
export type GoogleStatus = {
  hasClient: boolean;
  clientId?: string;
  connected: boolean;
  /** Why the connection was lost, if it was. */
  problem?: string;
  /** True when Hearth is pointed at the pretend Google used for testing. */
  fake?: boolean;
};

export function useGoogle() {
  const { data: status, error, run } = useApi<GoogleStatus>('/api/google/status');
  return {
    status,
    error,
    saveClient: (clientId: string, clientSecret: string) =>
      run('/api/google/client', send('PUT', { clientId, clientSecret })),
    forgetClient: () => run('/api/google/client', send('DELETE')),
    disconnect: () => run('/api/google/disconnect', send('POST')),
  };
}

/**
 * Google only finishes a sign-in in a browser on the Hearth machine itself
 * (see internal/google). This is true when this page was opened that way.
 */
export function onHearthMachine(): boolean {
  return ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname);
}
