// Client for the feedbrief server's read-only API (see "Server" in the
// repository README). Server JSON uses snake_case; the app uses camelCase.

export type Ref = { source: string; url: string };

export type Story = {
  id: string;
  title: string;
  url: string;
  source: string;
  category: string | null;
  publishedAt: string | null;
  summary: string;
  imageUrl: string | null;
  alsoReportedBy: Ref[];
  confirmedBy: number;
};

export type Digest = { updatedAt: string; failedFeeds: string[]; stories: Story[] };

export type Topic = { name: string; stories: number };

export type ApiErrorKind = 'unauthorized' | 'not_ready' | 'not_found' | 'server' | 'network';

export class ApiError extends Error {
  constructor(
    readonly kind: ApiErrorKind,
    message: string,
    readonly status?: number,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

type FetchFn = (url: string, init?: { headers?: Record<string, string> }) => Promise<Response>;

export type ClientOptions = { baseUrl: string; token: string; fetch?: FetchFn };

type JSONStory = {
  id: string;
  title: string;
  url: string;
  source: string;
  category: string | null;
  published_at: string | null;
  summary: string;
  image_url?: string | null;
  also_reported_by: Ref[] | null;
  confirmed_by: number;
};

function toStory(s: JSONStory): Story {
  return {
    id: s.id,
    title: s.title,
    url: s.url,
    source: s.source,
    category: s.category,
    publishedAt: s.published_at,
    summary: s.summary,
    imageUrl: s.image_url ?? null,
    alsoReportedBy: s.also_reported_by ?? [],
    confirmedBy: s.confirmed_by,
  };
}

function kindFor(status: number): ApiErrorKind {
  switch (status) {
    case 401:
      return 'unauthorized';
    case 503:
      return 'not_ready';
    case 404:
      return 'not_found';
    default:
      return 'server';
  }
}

export function createClient({ baseUrl, token, fetch: fetchFn = fetch }: ClientOptions) {
  const base = baseUrl.replace(/\/+$/, '');

  async function get<T>(path: string): Promise<T> {
    let res: Response;
    try {
      res = await fetchFn(base + path, { headers: { Authorization: `Bearer ${token}` } });
    } catch (e) {
      throw new ApiError('network', e instanceof Error ? e.message : String(e));
    }
    if (!res.ok) {
      const body = (await res.json().catch(() => ({}))) as { error?: string };
      throw new ApiError(kindFor(res.status), body.error ?? `HTTP ${res.status}`, res.status);
    }
    return (await res.json()) as T;
  }

  return {
    async getDigest(topics: string[] = []): Promise<Digest> {
      const query = topics.length ? `?topics=${encodeURIComponent(topics.join(','))}` : '';
      const d = await get<{ updated_at: string; failed_feeds: string[]; stories: JSONStory[] }>(`/v1/digest${query}`);
      return { updatedAt: d.updated_at, failedFeeds: d.failed_feeds, stories: d.stories.map(toStory) };
    },
    async getStory(id: string): Promise<Story> {
      return toStory(await get<JSONStory>(`/v1/stories/${encodeURIComponent(id)}`));
    },
    async getTopics(): Promise<Topic[]> {
      return (await get<{ topics: Topic[] }>('/v1/topics')).topics;
    },
  };
}

export type Client = ReturnType<typeof createClient>;
