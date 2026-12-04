import { useState } from 'react';
import { useInterval } from '../lib/useInterval';

export function Clock() {
  // useState returns the current value and a setter. Calling the setter
  // re-renders this component with the new value (Vue: a ref you assign to).
  const [now, setNow] = useState(() => new Date());
  useInterval(() => setNow(new Date()), 1000);

  return (
    <header className="clock">
      <span className="clock-time">
        {now.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}
      </span>
      <span className="clock-date">
        {now.toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' })}
      </span>
    </header>
  );
}
