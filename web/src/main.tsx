import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/inter';
import '@fontsource-variable/nunito';
import '@fontsource-variable/fraunces';
import { applyTheme, applyWallpaper, savedTheme, savedWallpaper } from './theme/applyTheme';
import { App } from './App';
import './styles.css';

// Apply the theme before React draws anything, so a reload (e.g. after a
// deploy) never flashes the default colours first.
applyTheme(savedTheme());
applyWallpaper(savedWallpaper());

createRoot(document.getElementById('root')!).render(
  // StrictMode only affects development: it runs effects twice to surface bugs,
  // so you'll see each request twice in the browser's network tab. That's expected.
  <StrictMode>
    <App />
  </StrictMode>,
);
