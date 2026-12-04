import { useEffect, useState } from 'react';
import { Link } from 'react-router';
import { api, errorMessage } from '../../lib/api';
import { send, useApi } from '../../lib/useApi';

/** Matches googleStatus in internal/grocery/sync.go. */
type SyncStatus = {
  connected: boolean;
  listId?: string;
  listName?: string;
  syncedAt?: string;
  problem?: string;
};

type TaskList = { id: string; title: string };

/** Link the grocery list to a Google Tasks list, so it can be edited from a phone. */
export function GrocerySettings() {
  const { data: status, error, reload, run } = useApi<SyncStatus>('/api/grocery/google', 15_000);
  const [lists, setLists] = useState<TaskList[] | null>(null);
  const [listsError, setListsError] = useState<string | null>(null);
  const [choice, setChoice] = useState('');

  // Ask Google for the task lists once we know it's connected.
  // (Like a Vue watch on status.connected.)
  const connected = status?.connected ?? false;
  useEffect(() => {
    if (!connected) return;
    api<TaskList[]>('/api/grocery/google/lists').then(setLists, (err) => {
      setListsError(errorMessage(err));
      void reload(); // Google may have just withdrawn access; show that
    });
  }, [connected, reload]);

  useEffect(() => setChoice(status?.listId ?? ''), [status?.listId]);

  if (!status) return <section className="panel">{error ? <p className="form-error">{error}</p> : 'Loading…'}</section>;

  const link = (listId: string) =>
    run('/api/grocery/google', send('PUT', { listId, listName: lists?.find((l) => l.id === listId)?.title ?? '' }));

  return (
    <section className="panel">
      <h2>Groceries in Google Tasks</h2>
      <p className="hint">
        Link the grocery list to a Google Tasks list and they stay the same: add or tick things off in the Google Tasks
        app on your phone, and the wall follows within about half a minute.
      </p>
      {error && <p className="form-error">{error}</p>}
      {status.problem && <p className="form-error">{status.problem}</p>}

      {!status.connected ? (
        <>
          <p>Connect Google first.</p>
          <Link className="btn btn-primary" to="/settings/google">
            Google settings
          </Link>
        </>
      ) : (
        <>
          {status.listId && (
            <p>
              Linked to <strong>{status.listName}</strong>.{' '}
              {status.syncedAt && (
                <span className="row-sub">Last synced {new Date(status.syncedAt).toLocaleTimeString()}.</span>
              )}
            </p>
          )}
          {listsError && <p className="form-error">{listsError}</p>}
          <div className="field-row">
            <label className="field">
              {status.listId ? 'Change list' : 'Google Tasks list'}
              <select value={choice} onChange={(e) => setChoice(e.target.value)} disabled={!lists}>
                <option value="">{lists ? 'Choose a list…' : 'Loading lists…'}</option>
                {lists?.map((l) => (
                  <option key={l.id} value={l.id}>
                    {l.title}
                  </option>
                ))}
              </select>
            </label>
          </div>
          {!status.listId && (
            <p className="hint">
              No list for groceries yet? Make one called “Groceries” in the Google Tasks app, then come back and reload
              this page.
            </p>
          )}
          <div className="field-row">
            <button className="btn btn-primary" disabled={!choice || choice === status.listId} onClick={() => link(choice)}>
              Link this list
            </button>
            {status.listId && (
              <>
                <button className="btn" onClick={() => run('/api/grocery/sync', send('POST'))}>
                  Sync now
                </button>
                <button className="btn" onClick={() => run('/api/grocery/google', send('PUT', { listId: '', listName: '' }))}>
                  Stop syncing
                </button>
              </>
            )}
          </div>
        </>
      )}
    </section>
  );
}
