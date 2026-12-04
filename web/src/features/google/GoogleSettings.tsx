import { useState, type FormEvent } from 'react';
import { Link, useSearchParams } from 'react-router';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { onHearthMachine, useGoogle } from './useGoogle';

/**
 * Connecting a Google account, for the calendar and the grocery list.
 * The setup steps are long because Google makes every app register itself;
 * deploy/GOOGLE-SETUP.md has the same steps with more detail.
 */
export function GoogleSettings() {
  const { status, error, saveClient, forgetClient, disconnect } = useGoogle();
  // useSearchParams reads ?connected=1 or ?error=... left by the sign-in (Vue Router: route.query).
  const [params] = useSearchParams();

  if (!status) return <section className="panel">{error ? <p className="form-error">{error}</p> : 'Loading…'}</section>;

  return (
    <>
      <section className="panel">
        <h2>Google account</h2>
        {status.fake && (
          <p className="form-error">Testing mode: this Hearth talks to a pretend Google, not the real one.</p>
        )}
        {params.get('error') && <p className="form-error">{params.get('error')}</p>}
        {params.get('connected') && status.connected && <p className="form-ok">Connected. Now choose what to show.</p>}
        {status.problem && !status.connected && <p className="form-error">{status.problem}</p>}
        {error && <p className="form-error">{error}</p>}

        {status.connected ? (
          <>
            <p>Google is connected. Hearth reads your calendars and keeps the grocery list in Google Tasks.</p>
            <div className="field-row">
              <Link className="btn btn-primary" to="/settings/calendar">
                Choose calendars
              </Link>
              <Link className="btn" to="/settings/grocery">
                Choose a grocery list
              </Link>
              <ConfirmButton label="Disconnect" confirmLabel="Really disconnect?" onConfirm={disconnect} />
            </div>
          </>
        ) : status.hasClient ? (
          <ConnectStep />
        ) : (
          <p className="hint">Not connected. Follow the steps below, about ten minutes, once.</p>
        )}
      </section>

      {!status.hasClient && <ClientForm onSave={saveClient} />}
      {status.hasClient && !status.connected && (
        <section className="panel">
          <h2>Client</h2>
          <p className="row-sub">{status.clientId}</p>
          <div>
            <ConfirmButton label="Use a different client" confirmLabel="Really forget it?" onConfirm={forgetClient} />
          </div>
        </section>
      )}

      <SetupSteps open={!status.hasClient} />
    </>
  );
}

function ConnectStep() {
  if (onHearthMachine()) {
    return (
      <>
        <p>Last step: sign in to Google and allow Hearth to see your calendars and tasks.</p>
        {/* A plain link, not a fetch: the browser leaves for Google and comes back. */}
        <a className="btn btn-primary" href="/api/google/connect">
          Connect Google
        </a>
      </>
    );
  }
  const port = window.location.port || '80';
  return (
    <>
      <p>
        Google only finishes signing in on the Hearth machine itself. Either press Connect on the wall's own screen
        (Settings → Google), or connect from this computer through an SSH tunnel:
      </p>
      <ol className="steps">
        <li>
          In a terminal here, run <code>ssh -L 8081:localhost:{port} pi@hearth.local</code> (use your Pi's user and
          name) and leave it open.
        </li>
        <li>
          Open <code>http://localhost:8081/settings/google</code> in this browser and press Connect there.
        </li>
        <li>Close the terminal when it says Connected. Hearth keeps the connection from then on.</li>
      </ol>
    </>
  );
}

function ClientForm({ onSave }: { onSave: (id: string, secret: string) => Promise<boolean> }) {
  const [id, setId] = useState('');
  const [secret, setSecret] = useState('');

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await onSave(id, secret);
  }

  return (
    <form className="panel" onSubmit={submit}>
      <h2>Your Google client</h2>
      <p className="hint">From step 5 below.</p>
      <label className="field">
        Client ID
        <input value={id} onChange={(e) => setId(e.target.value)} placeholder="1234…apps.googleusercontent.com" autoComplete="off" />
      </label>
      <label className="field">
        Client secret
        <input value={secret} onChange={(e) => setSecret(e.target.value)} type="password" autoComplete="off" />
      </label>
      <button className="btn btn-primary" disabled={!id.trim() || !secret.trim()}>
        Save
      </button>
    </form>
  );
}

function SetupSteps({ open }: { open: boolean }) {
  return (
    <details className="panel" open={open}>
      <summary>
        <h2>Setting up Google (once)</h2>
      </summary>
      <p className="hint">
        Google needs every app that reads calendars to be registered. Hearth runs on your own machine, so you register
        your own copy, free, in your own Google account.
      </p>
      <ol className="steps">
        <li>
          Open <a href="https://console.cloud.google.com/projectcreate">console.cloud.google.com</a>, signed in as the
          Google account whose calendars you want, and create a project called <strong>Hearth</strong>.
        </li>
        <li>
          In <strong>APIs &amp; Services → Library</strong>, find and <strong>Enable</strong> both the{' '}
          <strong>Google Calendar API</strong> and the <strong>Google Tasks API</strong>.
        </li>
        <li>
          Open <strong>Google Auth Platform</strong> (the OAuth consent screen) and press <strong>Get started</strong>.
          App name: Hearth. Audience: <strong>External</strong>. Use your own email for the contact fields.
        </li>
        <li>
          Under <strong>Audience</strong>, press <strong>Publish app</strong> so its status is{' '}
          <strong>In production</strong>. While it says “Testing”, Google ends the connection every 7 days.
        </li>
        <li>
          Under <strong>Clients</strong>, press <strong>Create client</strong>, choose application type{' '}
          <strong>Desktop app</strong>, name it Hearth, and create it. Copy the <strong>Client ID</strong> and{' '}
          <strong>Client secret</strong> into the form above.
        </li>
        <li>
          Press <strong>Connect Google</strong>. Google will warn that it “hasn't verified this app”: that's expected,
          because you made it. Press <strong>Advanced</strong>, then <strong>Go to Hearth</strong>, and allow access.
        </li>
      </ol>
    </details>
  );
}
