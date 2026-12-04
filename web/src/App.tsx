import { BrowserRouter, Route, Routes } from 'react-router';
import { useAutoReload } from './lib/useAutoReload';
import { SettingsPage } from './settings/SettingsPage';
import { Wall } from './wall/Wall';

/** The app's pages. The Go server sends index.html for every path, so React decides which page to show. */
export function App() {
  useAutoReload();

  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Wall />} />
        <Route path="/settings/:section?" element={<SettingsPage />} />
      </Routes>
    </BrowserRouter>
  );
}
