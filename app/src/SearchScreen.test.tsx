import { fireEvent, render, screen } from '@testing-library/react-native';

import type { Client, Digest, Story } from './api';
import { SearchScreen } from './SearchScreen';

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

const digest: Digest = {
  updatedAt: '2026-12-25T08:00:00Z',
  failedFeeds: [],
  stories: [
    story({ id: 'a', title: 'Quake hits Japan coast' }),
    story({ id: 'b', title: 'New chip announced', category: 'tech' }),
  ],
};

function client(): Client {
  return { getDigest: jest.fn(async () => digest), getStory: jest.fn(), getTopics: jest.fn() } as unknown as Client;
}

test('searches every topic and opens a result', async () => {
  const c = client();
  const onOpenStory = jest.fn();
  await render(<SearchScreen client={c} onOpenStory={onOpenStory} onBack={jest.fn()} />);

  expect(await screen.findByText('Search 2 stories from every topic.')).toBeOnTheScreen();
  expect(c.getDigest).toHaveBeenCalledWith([]);

  await fireEvent.changeText(screen.getByLabelText('Search stories'), 'japan');
  expect(screen.queryByText('New chip announced')).toBeNull();
  await fireEvent.press(screen.getByText('Quake hits Japan coast'));

  expect(onOpenStory).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }));
});

test('says so when nothing matches', async () => {
  await render(<SearchScreen client={client()} onOpenStory={jest.fn()} onBack={jest.fn()} />);
  await screen.findByText('Search 2 stories from every topic.');

  await fireEvent.changeText(screen.getByLabelText('Search stories'), 'volcano');

  expect(screen.getByText('No stories match "volcano".')).toBeOnTheScreen();
});

test('goes back', async () => {
  const onBack = jest.fn();
  await render(<SearchScreen client={client()} onOpenStory={jest.fn()} onBack={onBack} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Back' }));

  expect(onBack).toHaveBeenCalled();
});
