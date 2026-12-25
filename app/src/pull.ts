// Pull to refresh for the website, where React Native's RefreshControl
// renders nothing. These steps follow one finger from touch to release.

// How far, in points, the indicator must come down before letting go refreshes.
export const PULL_TRIGGER = 60;
// The indicator stops here however far the finger goes.
export const PULL_MAX = 100;

export type Pull = {
  // Where the finger first touched, or null when the list wasn't at the top.
  startY: number | null;
  // How far the indicator has come down.
  distance: number;
};

export function startPull(scrollTop: number, y: number): Pull {
  return { startY: scrollTop <= 0 ? y : null, distance: 0 };
}

// The indicator moves at half the finger's speed, which feels like pulling
// against a spring.
export function movePull(p: Pull, y: number): Pull {
  if (p.startY === null) return p;
  const dy = y - p.startY;
  return { ...p, distance: dy <= 0 ? 0 : Math.min(PULL_MAX, dy / 2) };
}

export function endPull(p: Pull): boolean {
  return p.distance >= PULL_TRIGGER;
}
