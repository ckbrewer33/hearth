import { useState, type CSSProperties } from 'react';
import { useLocation } from 'react-router';

/**
 * The entrance a page plays when you pick it from a menu (the wall's, or the
 * Settings tabs). `order` is the menu's paths in order. Put the returned key
 * and props on the element the page shows in; its CSS does the moving:
 *
 * `--page-step` is 1 when the new page is further along the menu than the last
 * one, -1 when it's further back, and 0 on first load, so the slide can come
 * from the side of the menu the tap was on.
 */
export function usePageEntrance(order: string[]) {
  // useLocation is Vue Router's useRoute().
  const { pathname } = useLocation();
  // The page last shown is kept in state. When the path changes, it's updated
  // during render (React redoes the render at once), so the new direction is
  // in place before the new page draws.
  const [last, setLast] = useState({ path: pathname, step: 0 });
  if (last.path !== pathname) {
    const from = order.indexOf(last.path);
    const to = order.indexOf(pathname);
    setLast({ path: pathname, step: from < 0 || to < 0 ? 0 : Math.sign(to - from) });
  }

  return {
    // A new key makes a new element (Vue: :key on <router-view>), so the animation plays for each page.
    key: pathname,
    props: {
      style: { '--page-step': last.step } as CSSProperties,
    },
  };
}
