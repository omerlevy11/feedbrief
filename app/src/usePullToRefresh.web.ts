import { useEffect, useRef, useState } from 'react';

import { endPull, movePull, startPull, type Pull } from './pull';

// usePullToRefresh follows touches on the list's scrolling element and calls
// onRefresh when the user pulls down from the top and lets go. It returns how
// far the indicator should come down. ready says the list is on screen.
export function usePullToRefresh(getNode: () => unknown, onRefresh: () => void, ready: boolean): number {
  const [distance, setDistance] = useState(0);
  const refresh = useRef(onRefresh);
  const node = useRef(getNode);

  useEffect(() => {
    refresh.current = onRefresh;
    node.current = getNode;
  });

  useEffect(() => {
    const el = node.current() as HTMLElement | null;
    if (!ready || !el?.addEventListener) return;
    let pull: Pull = { startY: null, distance: 0 };

    const onStart = (e: TouchEvent) => {
      pull = startPull(el.scrollTop, e.touches[0].clientY);
    };
    const onMove = (e: TouchEvent) => {
      pull = movePull(pull, e.touches[0].clientY);
      if (pull.distance > 0) {
        // Hold the page still while the indicator comes down.
        e.preventDefault();
      }
      setDistance(pull.distance);
    };
    const onEnd = () => {
      if (endPull(pull)) refresh.current();
      pull = { startY: null, distance: 0 };
      setDistance(0);
    };

    el.addEventListener('touchstart', onStart, { passive: true });
    el.addEventListener('touchmove', onMove, { passive: false });
    el.addEventListener('touchend', onEnd);
    el.addEventListener('touchcancel', onEnd);
    return () => {
      el.removeEventListener('touchstart', onStart);
      el.removeEventListener('touchmove', onMove);
      el.removeEventListener('touchend', onEnd);
      el.removeEventListener('touchcancel', onEnd);
    };
  }, [ready]);

  return distance;
}
