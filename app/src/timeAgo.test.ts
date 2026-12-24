import { timeAgo } from './timeAgo';

const now = new Date('2026-12-24T12:00:00Z');

test.each([
  ['2026-12-24T11:59:40Z', 'Just now'],
  ['2026-12-24T11:35:00Z', '25 min ago'],
  ['2026-12-24T09:00:00Z', '3 h ago'],
  ['2026-12-23T08:00:00Z', 'Yesterday'],
  ['2026-12-20T12:00:00Z', '4 days ago'],
  ['2026-12-24T12:05:00Z', 'Just now'],
])('%s is "%s"', (iso, want) => {
  expect(timeAgo(iso, now)).toBe(want);
});

test('null when there is no date', () => {
  expect(timeAgo(null, now)).toBeNull();
});
