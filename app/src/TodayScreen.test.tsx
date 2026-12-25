import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApiError, type Client, type Digest, type Story } from './api';
import { TodayScreen } from './TodayScreen';

function story(over: Partial<Story>): Story {
  return {
    id: 'id',
    title: 'Title',
    url: 'https://example.com/1',
    source: 'BBC World',
    category: 'world',
    publishedAt: null,
    summary: '',
    imageUrl: null,
    alsoReportedBy: [],
    confirmedBy: 1,
    ...over,
  };
}

function client(getDigest: () => Promise<Digest>): Client {
  return {
    getDigest: jest.fn(getDigest),
    getStory: jest.fn(),
    getTopics: jest.fn(),
  } as unknown as Client;
}

const digest: Digest = {
  updatedAt: '2026-12-24T11:00:00Z',
  failedFeeds: [],
  stories: [
    story({ id: 'a', title: 'Quake hits coast', category: 'world', confirmedBy: 3 }),
    story({ id: 'b', title: 'New chip announced', category: 'tech', source: 'BBC Technology' }),
    story({ id: 'c', title: 'Ceasefire talks', category: 'world', source: 'NPR World' }),
    story({ id: 'd', title: 'Odd one', category: null, source: 'Hacker News' }),
  ],
};

test('groups headlines by topic in the order the server ranked them', async () => {
  await render(<TodayScreen client={client(async () => digest)} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  expect(await screen.findByText('Quake hits coast')).toBeOnTheScreen();
  const headers = screen.getAllByRole('header').map((h) => h.props.children);
  expect(headers).toEqual(['World', 'Tech', 'Other']);
  expect(screen.getByText('Confirmed by 3 outlets')).toBeOnTheScreen();
  expect(screen.queryAllByText(/Confirmed by 1/)).toHaveLength(0);
});

test('opens a story when its headline is pressed', async () => {
  const onOpenStory = jest.fn();
  await render(<TodayScreen client={client(async () => digest)} onOpenStory={onOpenStory} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  await fireEvent.press(await screen.findByText('New chip announced'));

  expect(onOpenStory).toHaveBeenCalledWith(expect.objectContaining({ id: 'b' }));
});

test('names feeds that failed', async () => {
  await render(
    <TodayScreen
      client={client(async () => ({ ...digest, failedFeeds: ['NPR World'] }))}
      onOpenStory={jest.fn()}
      onDisconnect={jest.fn()}
      topics={[]}
      onOpenTopics={jest.fn()}
      onOpenSearch={jest.fn()}
      onOpenSaved={jest.fn()}
    />,
  );

  expect(await screen.findByText(/Couldn't fetch: NPR World/)).toBeOnTheScreen();
});

test('shows a message and retries after a failure', async () => {
  let calls = 0;
  const c = client(async () => {
    calls++;
    if (calls === 1) throw new ApiError('not_ready', 'the first refresh has not finished yet', 503);
    return digest;
  });
  await render(<TodayScreen client={c} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  expect(await screen.findByText(/just woke up/)).toBeOnTheScreen();
  await fireEvent.press(screen.getByRole('button', { name: 'Try again' }));

  expect(await screen.findByText('Quake hits coast')).toBeOnTheScreen();
});

test('offers to disconnect when the token is wrong', async () => {
  const onDisconnect = jest.fn();
  await render(
    <TodayScreen
      client={client(async () => {
        throw new ApiError('unauthorized', 'unauthorized', 401);
      })}
      onOpenStory={jest.fn()}
      onDisconnect={onDisconnect}
      topics={[]}
      onOpenTopics={jest.fn()}
      onOpenSearch={jest.fn()}
      onOpenSaved={jest.fn()}
    />,
  );

  await fireEvent.press(await screen.findByRole('button', { name: 'Disconnect' }));

  expect(onDisconnect).toHaveBeenCalled();
});

test('asks only for the chosen topics and opens the picker', async () => {
  const c = client(async () => digest);
  const onOpenTopics = jest.fn();
  await render(
    <TodayScreen client={c} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={['world']} onOpenTopics={onOpenTopics} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />,
  );

  await screen.findByText('Quake hits coast');
  expect(c.getDigest).toHaveBeenCalledWith(['world']);

  await fireEvent.press(screen.getByRole('button', { name: 'Topics' }));
  expect(onOpenTopics).toHaveBeenCalled();
});

test('leads with the top story and shows feed pictures', async () => {
  const withPictures: Digest = {
    ...digest,
    stories: [
      story({ id: 'a', title: 'Quake hits coast', category: 'world', imageUrl: 'https://img.example/a.jpg' }),
      story({ id: 'b', title: 'New chip announced', category: 'tech', imageUrl: 'https://img.example/b.jpg' }),
      story({ id: 'c', title: 'Ceasefire talks', category: 'world' }),
    ],
  };
  await render(<TodayScreen client={client(async () => withPictures)} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  expect(await screen.findByTestId('lead-picture')).toHaveProp('source', { uri: 'https://img.example/a.jpg' });
  expect(screen.getByTestId('picture-b')).toHaveProp('source', { uri: 'https://img.example/b.jpg' });
  expect(screen.queryByTestId('picture-c')).toBeNull();
  // The lead isn't listed twice.
  expect(screen.getAllByText('Quake hits coast')).toHaveLength(1);
});

test('opens search from the header', async () => {
  const onOpenSearch = jest.fn();
  await render(
    <TodayScreen client={client(async () => digest)} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={onOpenSearch} onOpenSaved={jest.fn()} />,
  );

  await fireEvent.press(await screen.findByRole('button', { name: 'Search' }));

  expect(onOpenSearch).toHaveBeenCalled();
});

test('shows five stories per topic until See all is pressed', async () => {
  const many: Digest = {
    ...digest,
    stories: [
      story({ id: 'lead', title: 'Lead story', category: 'tech' }),
      ...Array.from({ length: 7 }, (_, i) => story({ id: `w${i}`, title: `World story ${i + 1}`, category: 'world' })),
    ],
  };
  await render(<TodayScreen client={client(async () => many)} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  expect(await screen.findByText('World story 5')).toBeOnTheScreen();
  expect(screen.queryByText('World story 6')).toBeNull();

  await fireEvent.press(screen.getByRole('button', { name: 'See all 7 World stories' }));

  expect(screen.getByText('World story 7')).toBeOnTheScreen();
  await fireEvent.press(screen.getByRole('button', { name: 'Show fewer World stories' }));
  expect(screen.queryByText('World story 6')).toBeNull();
});

test('has no See all button for a topic with five stories or fewer', async () => {
  await render(<TodayScreen client={client(async () => digest)} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} />);

  await screen.findByText('Quake hits coast');
  expect(screen.queryByRole('button', { name: /See all/ })).toBeNull();
});

test('marks stories that are new since the last visit and dims read ones', async () => {
  const onShown = jest.fn();
  await render(
    <TodayScreen
      client={client(async () => digest)}
      onOpenStory={jest.fn()}
      onDisconnect={jest.fn()}
      topics={[]}
      onOpenTopics={jest.fn()}
      onOpenSearch={jest.fn()}
      onOpenSaved={jest.fn()}
      marks={{ seenBefore: ['a', 'b'], read: new Set(['b', 'c']), onShown }}
    />,
  );

  await screen.findByText('Quake hits coast');
  // c is new but already read, so only d counts.
  expect(screen.getByText('1 new since your last visit')).toBeOnTheScreen();
  expect(screen.getAllByText('New')).toHaveLength(1);
  expect(screen.getByTestId('row-d')).toHaveTextContent(/New/);
  expect(screen.getByTestId('row-b')).toHaveStyle({ opacity: 0.55 });
  expect(screen.getByTestId('row-d')).not.toHaveStyle({ opacity: 0.55 });
  expect(onShown).toHaveBeenCalledWith(['a', 'b', 'c', 'd']);
});

test('marks nothing new on the first visit', async () => {
  await render(
    <TodayScreen
      client={client(async () => digest)}
      onOpenStory={jest.fn()}
      onDisconnect={jest.fn()}
      topics={[]}
      onOpenTopics={jest.fn()}
      onOpenSearch={jest.fn()}
      onOpenSaved={jest.fn()}
      marks={{ seenBefore: null, read: new Set(), onShown: jest.fn() }}
    />,
  );

  await screen.findByText('Quake hits coast');
  expect(screen.queryByText('New')).toBeNull();
  expect(screen.queryByText(/new since your last visit/)).toBeNull();
});

test('opens saved stories from the header', async () => {
  const onOpenSaved = jest.fn();
  await render(
    <TodayScreen
      client={client(async () => digest)}
      onOpenStory={jest.fn()}
      onDisconnect={jest.fn()}
      topics={[]}
      onOpenTopics={jest.fn()}
      onOpenSearch={jest.fn()}
      onOpenSaved={onOpenSaved}
    />,
  );

  await fireEvent.press(await screen.findByRole('button', { name: 'Saved' }));

  expect(onOpenSaved).toHaveBeenCalled();
});

const today = (c: Client, extra: object = {}) => (
  <TodayScreen client={c} onOpenStory={jest.fn()} onDisconnect={jest.fn()} topics={[]} onOpenTopics={jest.fn()} onOpenSearch={jest.fn()} onOpenSaved={jest.fn()} {...extra} />
);

test('shows the last loaded stories at once while it fetches new ones', async () => {
  const c = client(() => new Promise<Digest>(() => {}));
  await render(today(c, { cached: digest }));

  expect(screen.getByText('Quake hits coast')).toBeOnTheScreen();
  expect(screen.getByText(/Checking for new stories/)).toBeOnTheScreen();
  expect(screen.queryByText(/Getting the news/)).toBeNull();
});

test('keeps the last loaded stories when the server cannot be reached', async () => {
  const c = client(async () => {
    throw new ApiError('network', 'offline');
  });
  await render(today(c, { cached: digest }));

  expect(await screen.findByText(/Can't reach the server/)).toBeOnTheScreen();
  expect(screen.getByText('Quake hits coast')).toBeOnTheScreen();
});

test('replaces them with the new stories and hands those on to be kept', async () => {
  const fresh: Digest = { ...digest, updatedAt: '2026-12-25T09:00:00Z', stories: [story({ id: 'z', title: 'Fresh headline' })] };
  const onLoaded = jest.fn();
  await render(today(client(async () => fresh), { cached: digest, onLoaded }));

  expect(await screen.findByText('Fresh headline')).toBeOnTheScreen();
  expect(screen.queryByText('Quake hits coast')).toBeNull();
  expect(screen.queryByText(/Checking for new stories/)).toBeNull();
  expect(onLoaded).toHaveBeenCalledWith(fresh);
});
