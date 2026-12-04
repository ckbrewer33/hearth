import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/inter';
import '@fontsource-variable/nunito';
import '@fontsource-variable/fraunces';
import { applyTheme, savedTheme } from './theme/applyTheme';
import { Wall } from './wall/Wall';
import './styles.css';

// Apply the theme before React draws anything, so a reload (e.g. after a
// deploy) never flashes the default colours first.
applyTheme(savedTheme());

createRoot(document.getElementById('root')!).render(
  // StrictMode only affects development: it runs effects twice to surface bugs,
  // so you'll see each request twice in the browser's network tab. That's expected.
  <StrictMode>
    <Wall />
  </StrictMode>,
);
