import { HISTORY_LIMIT, newSince, parseHistory, remember } from './history';

test('remembers ids once, newest last, up to the limit', () => {
  expect(remember(['a', 'b'], ['b', 'c'])).toEqual(['a', 'b', 'c']);
  const many = Array.from({ length: HISTORY_LIMIT + 5 }, (_, i) => `id${i}`);
  const kept = remember([], many);
  expect(kept).toHaveLength(HISTORY_LIMIT);
  expect(kept[kept.length - 1]).toBe(`id${HISTORY_LIMIT + 4}`);
});

test('marks nothing new on the first visit', () => {
  expect(newSince(null, ['a', 'b'])).toEqual(new Set());
});

test('marks stories not seen on earlier visits as new', () => {
  expect(newSince(['a'], ['a', 'b', 'c'])).toEqual(new Set(['b', 'c']));
});

test('reads saved history and survives bad data', () => {
  expect(parseHistory('{"seen":["a"],"read":["b"]}')).toEqual({ seen: ['a'], read: ['b'] });
  expect(parseHistory(null)).toEqual({ seen: null, read: [] });
  expect(parseHistory('not json')).toEqual({ seen: null, read: [] });
  expect(parseHistory('{"seen":[1,"a"],"read":"x"}')).toEqual({ seen: ['a'], read: [] });
});
