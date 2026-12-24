import { topicLook } from './theme';

test('known topics have their own color and icon', () => {
  expect(topicLook('world').icon).toBe('earth');
  expect(topicLook('tech').icon).not.toBe(topicLook('world').icon);
  expect(topicLook('World')).toEqual(topicLook('world'));
});

test('other topics get the default look', () => {
  expect(topicLook('gardening')).toEqual(topicLook(null));
});
