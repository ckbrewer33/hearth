import { BrowserRouter, Route, Routes } from 'react-router';
import { Keyboard } from './components/Keyboard';
import { CalendarPage } from './features/calendar/CalendarPage';
import { ChoresPage } from './features/chores/ChoresPage';
import { CountdownPage } from './features/countdown/CountdownPage';
import { DrawingPage } from './features/drawing/DrawingPage';
import { GroceryPage } from './features/grocery/GroceryPage';
import { MealsPage } from './features/meals/MealsPage';
import { PhotosPage } from './features/photos/PhotosPage';
import { PointsPage } from './features/points/PointsPage';
import { useAutoReload } from './lib/useAutoReload';
import { ThemePage } from './theme/ThemePage';
import { SettingsPage } from './settings/SettingsPage';
import { Home } from './wall/Home';
import { Wall } from './wall/Wall';

/** The app's pages. The Go server sends index.html for every path, so React decides which page to show. */
export function App() {
  useAutoReload();

  return (
    <BrowserRouter>
      <Routes>
        {/* The wall's pages share its frame (the menu); each one shows inside it. */}
        <Route element={<Wall />}>
          <Route index element={<Home />} />
          <Route path="calendar" element={<CalendarPage />} />
          <Route path="chores" element={<ChoresPage />} />
          <Route path="photos" element={<PhotosPage />} />
          <Route path="grocery" element={<GroceryPage />} />
          <Route path="meals" element={<MealsPage />} />
          <Route path="points" element={<PointsPage />} />
          <Route path="countdown" element={<CountdownPage />} />
          <Route path="drawing" element={<DrawingPage />} />
          <Route path="theme" element={<ThemePage />} />
        </Route>
        <Route path="/settings/:section?" element={<SettingsPage />} />
      </Routes>
      <Keyboard />
    </BrowserRouter>
  );
}
