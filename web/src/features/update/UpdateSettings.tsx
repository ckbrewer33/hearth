import { releaseNumber, useUpdate } from './useUpdate';

/** Settings → Updates: which version is running, and getting the newest one onto the wall. */
export function UpdateSettings() {
  const { status, error, busy, restarting, check, install, setAuto } = useUpdate();

  return (
    <section className="panel">
      <h2>Updates</h2>
      {status && <p>This is Hearth <strong>{releaseNumber(status.version)}</strong>.</p>}
      {error && <p className="form-error">{error}</p>}

      {status && !status.enabled && <p className="hint">{status.disabled}</p>}

      {status?.enabled && (
        <>
          {status.failing && (
            <p className="form-error">
              Hearth {releaseNumber(status.failing)} wouldn't start, so {releaseNumber(status.version)} is still
              running. Tonight's update skips it; "Update now" tries again.
            </p>
          )}
          {status.error && !error && <p className="form-error">{status.error}</p>}

          {restarting || status.installing ? (
            <p>
              Installing {releaseNumber(restarting ?? status.latest)}. Hearth restarts in a moment, and this page
              reloads by itself.
            </p>
          ) : status.available ? (
            <p>
              Hearth <strong>{releaseNumber(status.latest)}</strong> is available.{' '}
              {status.notesUrl && (
                <a href={status.notesUrl} target="_blank" rel="noreferrer">
                  What's new
                </a>
              )}
            </p>
          ) : (
            status.checkedAt && <p className="hint">Up to date. Last checked {when(status.checkedAt)}.</p>
          )}

          <div className="field-row">
            {status.available && !restarting && (
              <button className="btn btn-primary" onClick={install} disabled={busy !== null || status.installing}>
                {busy === 'installing' ? 'Downloading…' : 'Update now'}
              </button>
            )}
            <button className="btn" onClick={check} disabled={busy !== null || restarting !== null}>
              {busy === 'checking' ? 'Checking…' : 'Check now'}
            </button>
          </div>

          <label className="check-label">
            <input type="checkbox" checked={status.auto} onChange={(e) => void setAuto(e.target.checked)} />
            Install updates automatically, overnight between 3 and 5 AM
          </label>
        </>
      )}
    </section>
  );
}

/** "today at 3:04 AM", or the date for older checks. */
function when(iso: string): string {
  const t = new Date(iso);
  const time = t.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  return t.toDateString() === new Date().toDateString()
    ? `today at ${time}`
    : `${t.toLocaleDateString([], { month: 'short', day: 'numeric' })} at ${time}`;
}
