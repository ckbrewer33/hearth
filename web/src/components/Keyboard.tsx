import { useEffect, useState, type PointerEvent } from 'react';
import { onHearthMachine } from '../lib/hearthMachine';
import { Icon } from './Icon';
import './keyboard.css';

/**
 * The wall's own on-screen keyboard. The Pi's system keyboard can't be used:
 * the kiosk is a fullscreen window, and the Pi's desktop draws fullscreen
 * windows over it. This one appears whenever a text field is focused, on any
 * page, and types into that field as if it were a real keyboard, so features
 * need nothing special to use it.
 *
 * Only on the Hearth machine's touchscreen: phones and laptops have their own.
 */
export function Keyboard() {
  const field = useFocusedField();
  const [shift, setShift] = useState(false);
  const [layer, setLayer] = useState<Layer>('letters');

  // A new field starts on letters, with a capital if it's empty.
  useEffect(() => {
    if (!field) return;
    setLayer('letters');
    setShift(capitalDue(field));
    // Keep the field above the keyboard. Settings scrolls; the wall can while the keyboard shows (keyboard.css).
    if (field.getBoundingClientRect().bottom > window.innerHeight - KEYBOARD_HEIGHT) {
      field.scrollIntoView({ block: 'center' });
    }
  }, [field]);

  if (!field) return null;

  const press = (key: string) => {
    if (key === 'shift') return setShift(!shift);
    if (key === 'layer') return setLayer(layer === 'letters' ? 'symbols' : 'letters');
    if (key === 'hide') return field.blur();
    if (key === 'enter') {
      if (field instanceof HTMLTextAreaElement) typeInto(field, '\n');
      else if (field.form) field.form.requestSubmit();
      else field.blur();
    } else {
      typeInto(field, key === 'backspace' ? '' : key === 'space' ? ' ' : shift ? key.toUpperCase() : key);
    }
    setShift(capitalDue(field));
  };

  const [top, middle, bottom] = ROWS[layer];
  const key = (mark: string) => (
    <button key={mark} type="button" className="keyboard-key" onClick={() => press(mark)}>
      {shift && layer === 'letters' ? mark.toUpperCase() : mark}
    </button>
  );

  return (
    // Stopping the press itself (not the click) keeps the focus, and the caret, in the field.
    <div className="keyboard" role="group" aria-label="Keyboard" onPointerDown={keepFocus}>
      <div className="keyboard-row">{top.map(key)}</div>
      <div className="keyboard-row">{middle.map(key)}</div>
      <div className="keyboard-row">
        <button
          type="button"
          className={`keyboard-key keyboard-wide${shift ? ' is-on' : ''}`}
          aria-label="Shift"
          aria-pressed={shift}
          disabled={layer !== 'letters'}
          onClick={() => press('shift')}
        >
          <Icon name="shift" size={40} />
        </button>
        {bottom.map(key)}
        <button type="button" className="keyboard-key keyboard-wide" aria-label="Delete" onClick={() => press('backspace')}>
          <Icon name="backspace" size={40} />
        </button>
      </div>
      <div className="keyboard-row">
        <button type="button" className="keyboard-key keyboard-wide" onClick={() => press('layer')}>
          {layer === 'letters' ? '123' : 'ABC'}
        </button>
        {key(',')}
        <button type="button" className="keyboard-key keyboard-space" aria-label="Space" onClick={() => press('space')}>
          space
        </button>
        {key('.')}
        <button type="button" className="keyboard-key keyboard-wide keyboard-enter" aria-label="Enter" onClick={() => press('enter')}>
          <Icon name="enter" size={40} />
        </button>
        <button type="button" className="keyboard-key" aria-label="Hide the keyboard" onClick={() => press('hide')}>
          <Icon name="chevronDown" size={40} />
        </button>
      </div>
    </div>
  );
}

/** Height of the keyboard in px; keep in step with keyboard.css. */
const KEYBOARD_HEIGHT = 480;

/** How long after a field loses the focus the keyboard hides: longer than the end of a tap takes. */
const HIDE_DELAY_MS = 150;

type Layer = 'letters' | 'symbols';

const ROWS: Record<Layer, string[][]> = {
  letters: [[...'qwertyuiop'], [...'asdfghjkl'], [...'zxcvbnm']],
  symbols: [[...'1234567890'], [...'-/:;()&@"'], [...'?!\'#%+=']],
};

type Field = HTMLInputElement | HTMLTextAreaElement;

// Only types that support a caret (setRangeText); dates, colours and files keep the browser's own picker.
const TEXT_TYPES = ['text', 'search', 'url', 'tel', 'password'];

function isTextField(el: EventTarget | null): el is Field {
  const editable = el instanceof HTMLTextAreaElement || (el instanceof HTMLInputElement && TEXT_TYPES.includes(el.type));
  return editable && !el.readOnly && !el.disabled;
}

/** The text field that has the focus, or null; always null off the Hearth machine's touchscreen. */
function useFocusedField(): Field | null {
  const [field, setField] = useState<Field | null>(null);

  useEffect(() => {
    if (!onHearthMachine() || !matchMedia('(any-pointer: coarse)').matches) return;
    let leaving: number | undefined;
    const onFocusIn = (e: FocusEvent) => {
      if (!isTextField(e.target)) return;
      clearTimeout(leaving);
      setField(e.target);
    };
    // Hiding the keyboard moves the page back down. The focus goes a few
    // milliseconds before a tap's click, so wait, or the click would miss.
    const onFocusOut = () => {
      clearTimeout(leaving);
      leaving = window.setTimeout(() => setField(null), HIDE_DELAY_MS);
    };
    document.addEventListener('focusin', onFocusIn);
    document.addEventListener('focusout', onFocusOut);
    return () => {
      clearTimeout(leaving);
      document.removeEventListener('focusin', onFocusIn);
      document.removeEventListener('focusout', onFocusOut);
    };
  }, []);

  return field;
}

/**
 * Types text at the caret ('' deletes the letter before it), then fires the
 * input event a real key would. React notices the value changed and calls the
 * field's onChange, so controlled inputs work unchanged.
 */
function typeInto(field: Field, text: string) {
  const start = field.selectionStart ?? field.value.length;
  const end = field.selectionEnd ?? start;
  if (text === '') {
    if (start === end && start === 0) return;
    field.setRangeText('', start === end ? start - 1 : start, end, 'end');
  } else {
    const max = field.maxLength >= 0 ? field.maxLength : Infinity;
    if (field.value.length - (end - start) + text.length > max) return;
    field.setRangeText(text, start, end, 'end');
  }
  field.dispatchEvent(new Event('input', { bubbles: true }));
}

/** A capital at the start of an empty field; never in a password, web address or phone number. */
function capitalDue(field: Field): boolean {
  return field.value === '' && (field instanceof HTMLTextAreaElement || ['text', 'search'].includes(field.type));
}

function keepFocus(e: PointerEvent) {
  e.preventDefault();
}
