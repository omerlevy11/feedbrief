import { PULL_MAX, PULL_TRIGGER, endPull, movePull, startPull } from './pull';

test('a pull only starts when the list is at the top', () => {
  expect(startPull(0, 100).startY).toBe(100);
  expect(startPull(40, 100).startY).toBeNull();
});

test('pulling down moves the indicator at half the finger distance', () => {
  const p = movePull(startPull(0, 100), 160);
  expect(p.distance).toBe(30);
});

test('pulling up or scrolling from lower down does nothing', () => {
  expect(movePull(startPull(0, 100), 60).distance).toBe(0);
  expect(movePull(startPull(40, 100), 400).distance).toBe(0);
});

test('the indicator stops at its maximum', () => {
  expect(movePull(startPull(0, 0), 1000).distance).toBe(PULL_MAX);
});

test('letting go past the trigger refreshes, short of it does not', () => {
  expect(endPull(movePull(startPull(0, 0), PULL_TRIGGER * 2))).toBe(true);
  expect(endPull(movePull(startPull(0, 0), PULL_TRIGGER * 2 - 2))).toBe(false);
});
