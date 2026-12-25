import type { Digest } from './api';
import { loadCachedDigest, parseCachedDigest, storeCachedDigest } from './digestCache';

const digest: Digest = {
  updatedAt: '2026-12-25T08:00:00Z',
  failedFeeds: [],
  stories: [{ id: 'a', title: 'Quake', url: 'https://x/1', source: 'BBC', category: 'world', publishedAt: null, summary: '', imageUrl: null, alsoReportedBy: [], confirmedBy: 1 }],
};

test('keeps the last digest for the same topics', async () => {
  await storeCachedDigest(['tech', 'world'], digest);
  expect(await loadCachedDigest(['tech', 'world'])).toEqual(digest);
});

test('a digest for other topics is not shown', async () => {
  await storeCachedDigest(['tech'], digest);
  expect(await loadCachedDigest(['world'])).toBeNull();
});

test('ignores broken or old-format storage', () => {
  expect(parseCachedDigest(null, '')).toBeNull();
  expect(parseCachedDigest('not json', '')).toBeNull();
  expect(parseCachedDigest(JSON.stringify({ topics: '', digest: { stories: 'x' } }), '')).toBeNull();
});
