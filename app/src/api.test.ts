import { ApiError, createClient } from './api';

type Call = { url: string; headers: Record<string, string> };

function fakeFetch(status: number, body: unknown) {
  const calls: Call[] = [];
  const fetchFn = async (url: string, init?: { headers?: Record<string, string> }) => {
    calls.push({ url, headers: init?.headers ?? {} });
    return new Response(JSON.stringify(body), {
      status,
      headers: { 'Content-Type': 'application/json' },
    });
  };
  return { fetchFn, calls };
}

const story = {
  id: 'abc123',
  title: 'Quake hits coast',
  url: 'https://www.bbc.co.uk/news/1',
  source: 'BBC World',
  category: 'world',
  published_at: '2026-12-24T10:00:00Z',
  summary: 'A strong earthquake struck.',
  also_reported_by: [{ source: 'NPR World', url: 'https://www.npr.org/1' }],
  confirmed_by: 2,
};

test('getDigest sends the token and returns the stories', async () => {
  const { fetchFn, calls } = fakeFetch(200, {
    updated_at: '2026-12-24T11:00:00Z',
    failed_feeds: [],
    stories: [story],
  });
  const client = createClient({ baseUrl: 'https://feedbrief.example.com/', token: 's3cret', fetch: fetchFn });

  const digest = await client.getDigest();

  expect(calls[0].url).toBe('https://feedbrief.example.com/v1/digest');
  expect(calls[0].headers.Authorization).toBe('Bearer s3cret');
  expect(digest.stories[0].alsoReportedBy[0].source).toBe('NPR World');
  expect(digest.stories[0].confirmedBy).toBe(2);
  expect(digest.updatedAt).toBe('2026-12-24T11:00:00Z');
});

test('getDigest filters by topics', async () => {
  const { fetchFn, calls } = fakeFetch(200, { updated_at: 'x', failed_feeds: [], stories: [] });
  const client = createClient({ baseUrl: 'https://h', token: 't', fetch: fetchFn });

  await client.getDigest(['world', 'tech & science']);

  expect(calls[0].url).toBe('https://h/v1/digest?topics=world%2Ctech%20%26%20science');
});

test('getStory escapes the id', async () => {
  const { fetchFn, calls } = fakeFetch(200, story);
  const client = createClient({ baseUrl: 'https://h', token: 't', fetch: fetchFn });

  const got = await client.getStory('a/b');

  expect(calls[0].url).toBe('https://h/v1/stories/a%2Fb');
  expect(got.publishedAt).toBe('2026-12-24T10:00:00Z');
});

test('getTopics returns names and counts', async () => {
  const { fetchFn } = fakeFetch(200, { topics: [{ name: 'tech', stories: 4 }] });
  const client = createClient({ baseUrl: 'https://h', token: 't', fetch: fetchFn });

  expect(await client.getTopics()).toEqual([{ name: 'tech', stories: 4 }]);
});

test.each([
  [401, 'unauthorized'],
  [503, 'not_ready'],
  [404, 'not_found'],
  [500, 'server'],
] as const)('status %i becomes an ApiError of kind %s', async (status, kind) => {
  const { fetchFn } = fakeFetch(status, { error: 'the first refresh has not finished yet' });
  const client = createClient({ baseUrl: 'https://h', token: 't', fetch: fetchFn });

  const err = await client.getDigest().catch((e: unknown) => e);

  expect(err).toBeInstanceOf(ApiError);
  expect((err as ApiError).kind).toBe(kind);
  expect((err as ApiError).status).toBe(status);
});

test('a network failure becomes an ApiError of kind network', async () => {
  const client = createClient({
    baseUrl: 'https://h',
    token: 't',
    fetch: async () => {
      throw new TypeError('Network request failed');
    },
  });

  const err = await client.getTopics().catch((e: unknown) => e);

  expect((err as ApiError).kind).toBe('network');
});

test('stories carry the feed picture, or null when there is none', async () => {
  const { fetchFn } = fakeFetch(200, {
    updated_at: 'x',
    failed_feeds: [],
    stories: [{ ...story, image_url: 'https://ichef.example/1.jpg' }, story],
  });
  const client = createClient({ baseUrl: 'https://h', token: 't', fetch: fetchFn });

  const { stories } = await client.getDigest();

  expect(stories[0].imageUrl).toBe('https://ichef.example/1.jpg');
  expect(stories[1].imageUrl).toBeNull();
});
