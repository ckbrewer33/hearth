import { useRef, useState, type FormEvent } from 'react';
import { ConfirmButton } from '../../settings/ConfirmButton';
import { useQuoteList, type Quote } from './useQuote';

/** Add, change and remove quotes. The server picks one of them for the wall's home page each day. */
export function QuoteSettings() {
  const { quotes, error, add, update, remove } = useQuoteList();
  // The quote being changed, or null when the form adds a new one.
  const [editing, setEditing] = useState<Quote | null>(null);
  const [text, setText] = useState('');
  const [source, setSource] = useState('');
  const form = useRef<HTMLFormElement>(null);

  function startEditing(quote: Quote) {
    setEditing(quote);
    setText(quote.text);
    setSource(quote.source);
    // On a phone, or with many quotes, the form is out of sight.
    form.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }

  function clearForm() {
    setEditing(null);
    setText('');
    setSource('');
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const input = { text, source };
    if (await (editing ? update(editing.id, input) : add(input))) clearForm();
  }

  return (
    <>
      <form ref={form} className="panel" onSubmit={onSubmit}>
        <h2>{editing ? 'Change a quote' : 'Add a quote'}</h2>
        <label className="field">
          Quote
          <input
            value={text}
            onChange={(e) => setText(e.target.value)}
            maxLength={200}
            placeholder="A scripture, a saying, something Grandpa says"
            required
          />
        </label>
        <label className="field">
          Who said it, or where it's from (optional)
          <input value={source} onChange={(e) => setSource(e.target.value)} maxLength={80} placeholder="e.g. Psalm 118:24" />
        </label>
        {error && <p className="form-error">{error}</p>}
        <div className="field-row">
          <button className="btn btn-primary" disabled={!text.trim()}>
            {editing ? 'Save' : 'Add'}
          </button>
          {editing && (
            <button type="button" className="btn" onClick={clearForm}>
              Cancel
            </button>
          )}
        </div>
      </form>

      <section className="panel">
        <h2>Quotes</h2>
        <p className="hint">The wall's home page shows a different one each day, starting with any it hasn't shown yet.</p>
        {quotes?.length === 0 && <p className="hint">None yet. Add one above.</p>}
        <ul className="rows">
          {quotes?.map((quote) => (
            <li key={quote.id} className="row">
              <div className="row-main">
                {quote.text}
                {quote.source && <div className="row-sub">{quote.source}</div>}
              </div>
              <button type="button" className="btn" onClick={() => startEditing(quote)}>
                Change
              </button>
              <ConfirmButton
                label="Remove"
                confirmLabel="Remove it?"
                onConfirm={async () => {
                  if ((await remove(quote.id)) && editing?.id === quote.id) clearForm();
                }}
              />
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}
