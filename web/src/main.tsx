import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { Wall } from './wall/Wall';
import './styles.css';

createRoot(document.getElementById('root')!).render(
  // StrictMode only affects development: it runs effects twice to surface bugs,
  // so you'll see each request twice in the browser's network tab. That's expected.
  <StrictMode>
    <Wall />
  </StrictMode>,
);
