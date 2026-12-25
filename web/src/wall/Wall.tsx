import { useEffect, useState } from 'react';
import { NavLink, Outlet, useMatch, useNavigate } from 'react-router';
import { Icon, type IconName } from '../components/Icon';
import { PinDialog } from '../features/auth/PinPad';
import { fetchAuthStatus, unlock } from '../features/auth/useAuth';
import { QuoteWidget } from '../features/quote/QuoteWidget';
import { useQuote } from '../features/quote/useQuote';
import { WeatherWidget } from '../features/weather/WeatherWidget';
import { useWeather } from '../features/weather/useWeather';
import { usePageEntrance } from '../lib/usePageEntrance';
import { Clock } from './Clock';
import { useWallMenu } from './useWallMenu';
import './wall.css';

/**
 * The wall is designed on a 2560×1440 stage (the 27" touchscreen) and scaled
 * to fit whatever window it's in. A window taller than 16:9 (a laptop browser)
 * makes the stage taller rather than leaving empty bands above and below, so
 * the cards get the extra room; on the wall itself it's exactly 2560×1440.
 * Change the size here if the screen changes.
 */
export const WALL_WIDTH = 2560;
export const WALL_HEIGHT = 1440;

/**
 * The wall's pages, in menu order. Each is a route under the wall (App.tsx).
 * Parents can hide any but Home from the menu (Settings → Menu); the id is
 * what the server stores.
 */
export const PAGES: { id: string; path: string; label: string; icon: IconName }[] = [
  { id: 'home', path: '/', label: 'Home', icon: 'home' },
  { id: 'calendar', path: '/calendar', label: 'Calendar', icon: 'calendar' },
  { id: 'chores', path: '/chores', label: 'Chores', icon: 'chores' },
  { id: 'photos', path: '/photos', label: 'Photos', icon: 'photo' },
  { id: 'grocery', path: '/grocery', label: 'Grocery', icon: 'cart' },
  { id: 'meals', path: '/meals', label: 'Meals', icon: 'meal' },
  { id: 'points', path: '/points', label: 'Points', icon: 'hourglass' },
  { id: 'countdown', path: '/countdown', label: 'Countdown', icon: 'flag' },
  { id: 'drawing', path: '/drawing', label: 'Draw', icon: 'pencil' },
  { id: 'theme', path: '/theme', label: 'Theme', icon: 'palette' },
];

/**
 * The frame every wall page shares: the scaled stage, the menu down the left
 * and the clock and weather across the top (with today's quote between them on
 * the home page). The page itself appears where
 * <Outlet /> is (Vue: a layout with its own <router-view>).
 */
export function Wall() {
  const { scale, height } = useFit();
  const settings = useSettingsButton();
  // Checked every minute, so hiding a page from a phone reaches the wall soon after.
  const { hidden } = useWallMenu(60_000);
  // Slides in from the side of the menu that was tapped (wall.css).
  const entrance = usePageEntrance(PAGES.map((page) => page.path));

  return (
    <div className="wall-viewport">
      <div
        className="wall"
        style={{
          width: WALL_WIDTH,
          height,
          transform: `translate(-50%, -50%) scale(${scale})`,
        }}
      >
        <nav className="wall-nav">
          {PAGES.filter((page) => page.id === 'home' || !hidden.includes(page.id)).map((page) => (
            // NavLink is a link that knows when its page is showing (Vue: <router-link> with its active class).
            <NavLink key={page.path} to={page.path} end className="wall-nav-item">
              <Icon name={page.icon} size={36} />
              <span>{page.label}</span>
            </NavLink>
          ))}
          <button type="button" className="wall-nav-item wall-nav-settings" onClick={settings.open}>
            <Icon name="settings" size={36} />
            <span>Settings</span>
          </button>
        </nav>
        <WallHeader />
        <div className="wall-page" key={entrance.key} {...entrance.props}>
          <Outlet />
        </div>
      </div>
      {/* Outside the scaled stage, so the keypad is the same size as in Settings. */}
      {settings.asking && (
        <PinDialog
          title="Settings are for parents"
          hint="Enter your PIN."
          onSubmit={settings.tryPin}
          onCancel={settings.cancel}
        />
      )}
    </div>
  );
}

/**
 * The clock and weather, on every page. Its own component so the weather it
 * fetches only re-renders this strip, not the whole wall.
 */
function WallHeader() {
  const weather = useWeather();
  // useMatch is null unless the URL matches this path.
  const home = useMatch('/');
  return (
    <header className="wall-header">
      <Clock />
      {home && <TodaysQuote />}
      <WeatherWidget forecast={weather.data} error={weather.error} />
    </header>
  );
}

/** Its own component so the quote is only fetched while it's on screen, on the home page. */
function TodaysQuote() {
  const { quote } = useQuote();
  return <QuoteWidget quote={quote} />;
}

/**
 * The gear: goes straight to Settings if they're open (no parent PIN yet, or
 * a parent unlocked them a moment ago), and otherwise asks for a PIN first.
 */
function useSettingsButton() {
  // useNavigate is Vue Router's router.push.
  const navigate = useNavigate();
  const [asking, setAsking] = useState(false);

  return {
    asking,
    open: async () => {
      const status = await fetchAuthStatus().catch(() => null);
      if (status?.unlocked) navigate('/settings');
      else setAsking(true);
    },
    tryPin: async (pin: string) => {
      const message = await unlock(pin);
      if (!message) navigate('/settings');
      return message;
    },
    cancel: () => setAsking(false),
  };
}

/**
 * How much to shrink (or grow) the stage so its width or height fits the
 * window, and how tall the stage must then be to fill the window's height.
 */
function useFit() {
  const [size, setSize] = useState(fit);

  useEffect(() => {
    const onResize = () => setSize(fit());
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []); // [] = set up once when the wall appears, clean up when it goes

  return size;
}

function fit() {
  const scale = Math.min(window.innerWidth / WALL_WIDTH, window.innerHeight / WALL_HEIGHT);
  // Never shorter than the design height; floor so rounding can't make it overflow the window.
  return { scale, height: Math.max(WALL_HEIGHT, Math.floor(window.innerHeight / scale)) };
}
