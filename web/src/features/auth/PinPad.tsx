import { useEffect, useEffectEvent, useState } from 'react';
import { Icon } from '../../components/Icon';
import './auth.css';

const MAX_DIGITS = 8;
const MIN_DIGITS = 4;

/**
 * An on-screen number pad for PINs, big enough for the touchscreen (the
 * kiosk has no keyboard). A laptop's number keys, Backspace and Enter work too.
 *
 * onSubmit resolves to null when the PIN was accepted, or to a message to
 * show. Either way the digits are cleared, ready for the next step.
 */
export function PinPad({
  title,
  hint,
  submitLabel = 'Unlock',
  onSubmit,
  onCancel,
}: {
  title: string;
  hint?: string;
  submitLabel?: string;
  onSubmit: (pin: string) => Promise<string | null>;
  onCancel?: () => void;
}) {
  const [pin, setPin] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit() {
    if (busy || pin.length < MIN_DIGITS) return;
    setBusy(true);
    const message = await onSubmit(pin);
    setPin('');
    setError(message);
    setBusy(false);
  }

  function press(key: string) {
    setError(null);
    // An updater function, because two quick taps can land before React
    // re-renders (Vue would just mutate pin.value).
    setPin((p) => (key === 'back' ? p.slice(0, -1) : p.length < MAX_DIGITS ? p + key : p));
  }

  // Keyboard support. useEffectEvent gives a function that always sees the
  // latest pin and props, so the listener is added once rather than on
  // every keypress.
  const onKey = useEffectEvent((e: KeyboardEvent) => {
    if (/^[0-9]$/.test(e.key)) press(e.key);
    else if (e.key === 'Backspace') press('back');
    else if (e.key === 'Enter') void submit();
    else if (e.key === 'Escape') onCancel?.();
    else return;
    e.preventDefault();
  });
  useEffect(() => {
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  return (
    <div className="pin-pad" role="group" aria-label={title}>
      <h2>{title}</h2>
      {hint && <p className="pin-hint">{hint}</p>}
      <div className="pin-dots" aria-live="polite" aria-label={`${pin.length} digits entered`}>
        {Array.from({ length: Math.max(MIN_DIGITS, pin.length) }, (_, i) => (
          <span key={i} className={i < pin.length ? 'pin-dot filled' : 'pin-dot'} />
        ))}
      </div>
      <p className="pin-error" role="alert">
        {error}
      </p>
      <div className="pin-keys">
        {['1', '2', '3', '4', '5', '6', '7', '8', '9'].map((d) => (
          <button key={d} type="button" className="pin-key" onClick={() => press(d)}>
            {d}
          </button>
        ))}
        <button type="button" className="pin-key pin-key-small" onClick={() => press('back')} aria-label="Delete">
          <Icon name="backspace" size={36} />
        </button>
        <button type="button" className="pin-key" onClick={() => press('0')}>
          0
        </button>
        <button
          type="button"
          className="pin-key pin-key-small pin-key-go"
          onClick={() => void submit()}
          disabled={busy || pin.length < MIN_DIGITS}
        >
          {submitLabel}
        </button>
      </div>
      {onCancel && (
        <button type="button" className="pin-cancel" onClick={onCancel}>
          Cancel
        </button>
      )}
    </div>
  );
}

/**
 * A PinPad over whatever is on screen. It closes itself after a minute
 * without a tap, so a half-entered PIN isn't left on the wall.
 */
export function PinDialog(props: Parameters<typeof PinPad>[0] & { onCancel: () => void }) {
  const [lastTap, setLastTap] = useState(() => Date.now());
  const timedOut = useEffectEvent(() => props.onCancel());

  useEffect(() => {
    const id = setTimeout(timedOut, 60_000);
    return () => clearTimeout(id);
  }, [lastTap]);

  return (
    <div className="pin-dialog" onPointerDown={() => setLastTap(Date.now())}>
      <PinPad {...props} />
    </div>
  );
}
