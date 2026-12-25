import { useEffect, useState, type ReactNode } from 'react';

/**
 * A button that needs a second tap to act, for things that are hard to undo.
 * (Browser confirm() dialogs are clumsy on the touchscreen.)
 */
export function ConfirmButton({
  label,
  confirmLabel,
  ariaLabel,
  onConfirm,
}: {
  label: ReactNode;
  confirmLabel: string;
  /** Read aloud instead of the label, where that doesn't say what it acts on. */
  ariaLabel?: string;
  onConfirm: () => unknown;
}) {
  const [armed, setArmed] = useState(false);

  // Disarm after a few seconds, so a stray tap later doesn't delete anything.
  useEffect(() => {
    if (!armed) return;
    const id = setTimeout(() => setArmed(false), 4000);
    return () => clearTimeout(id);
  }, [armed]);

  return (
    <button
      type="button"
      aria-label={ariaLabel && (armed ? `${confirmLabel} ${ariaLabel}` : ariaLabel)}
      className={armed ? 'btn btn-danger' : 'btn'}
      onClick={() => {
        if (armed) {
          setArmed(false);
          void onConfirm();
        } else {
          setArmed(true);
        }
      }}
    >
      {armed ? confirmLabel : label}
    </button>
  );
}
