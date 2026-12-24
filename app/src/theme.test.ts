import { topicLook } from './theme';

test('known topics have their own color and icon', () => {
  expect(topicLook('world').icon).toBe('earth');
  expect(topicLook('tech').icon).not.toBe(topicLook('world').icon);
  expect(topicLook('World')).toEqual(topicLook('world'));
});

test('other topics get the default look', () => {
  expect(topicLook('gardening')).toEqual(topicLook(null));
});

test('every topic the server ships has its own look', () => {
  const names = ['world', 'tech', 'business', 'science', 'health', 'sport', 'entertainment', 'israel', 'cybersecurity', 'travel'];
  for (const n of names) expect(topicLook(n)).not.toEqual(topicLook(null));
  expect(new Set(names.map((n) => topicLook(n).icon)).size).toBe(names.length);
  expect(new Set(names.map((n) => topicLook(n).color)).size).toBe(names.length);
});
