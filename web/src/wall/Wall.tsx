import { useEffect, useState } from 'react';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router';
import { Icon, type IconName } from '../components/Icon';
import { PinDialog } from '../features/auth/PinPad';
import { fetchAuthStatus, unlock } from '../features/auth/useAuth';
import { useInterval } from '../lib/useInterval';
import { useWallMenu } from './useWallMenu';
import './wall.css';

/**
 * The wall is designed on a fixed 2560×1440 stage (the 27" touchscreen) and
 * scaled to fit whatever window it's in, so a laptop browser shows exactly
 * what the wall will show. Change the size here if the screen changes.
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
  { id: 'points', path: '/points', label: 'Points', icon: 'hourglass' },
  { id: 'countdown', path: '/countdown', label: 'Countdown', icon: 'flag' },
];

/**
 * The frame every wall page shares: the scaled stage and the menu down the
 * left. The page itself appears where <Outlet /> is (Vue: a layout with its
 * own <router-view>).
 */
export function Wall() {
  const scale = useFitScale();
  const settings = useSettingsButton();
  const home = useLocation().pathname === '/';
  // Checked every minute, so hiding a page from a phone reaches the wall soon after.
  const { hidden } = useWallMenu(60_000);

  return (
    <div className="wall-viewport">
      <div
        className="wall"
        style={{
          width: WALL_WIDTH,
          height: WALL_HEIGHT,
          transform: `translate(-50%, -50%) scale(${scale})`,
        }}
      >
        <nav className="wall-nav">
          {/* Home has the big clock; every other page gets a small one here. */}
          {!home && <SmallClock />}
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
        <div className="wall-page">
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

function SmallClock() {
  const [now, setNow] = useState(() => new Date());
  useInterval(() => setNow(new Date()), 1000);
  return (
    <div className="wall-nav-clock">
      <span className="wall-nav-time">{now.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}</span>
      <span>
        {now.toLocaleDateString([], { weekday: 'short' })} {now.getDate()}
      </span>
    </div>
  );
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

/** How much to shrink (or grow) the stage so it fits the window. */
function useFitScale() {
  const [scale, setScale] = useState(fit);

  useEffect(() => {
    const onResize = () => setScale(fit());
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []); // [] = set up once when the wall appears, clean up when it goes

  return scale;
}

function fit() {
  return Math.min(window.innerWidth / WALL_WIDTH, window.innerHeight / WALL_HEIGHT);
}
