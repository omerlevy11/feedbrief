import { fireEvent, render, screen } from '@testing-library/react-native';
import * as Clipboard from 'expo-clipboard';
import { Linking } from 'react-native';

import type { Story } from './api';
import { StoryScreen } from './StoryScreen';

jest.mock('expo-clipboard', () => ({ setStringAsync: jest.fn(async () => true) }));

const story: Story = {
  id: 'a',
  title: 'Quake hits coast',
  url: 'https://www.bbc.co.uk/news/1',
  source: 'BBC World',
  category: 'world',
  publishedAt: '2026-12-24T10:00:00Z',
  summary: 'A strong earthquake struck the coast on Thursday.',
  imageUrl: null,
  alsoReportedBy: [
    { source: 'NPR World', url: 'https://www.npr.org/1' },
    { source: 'The Guardian World', url: 'https://www.theguardian.com/1' },
  ],
  confirmedBy: 3,
};

let openURL: jest.SpyInstance;
beforeEach(() => {
  openURL = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
});
afterEach(() => openURL.mockRestore());

test('shows the headline, snippet and confirmation', async () => {
  await render(<StoryScreen story={story} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);

  expect(screen.getByText('Quake hits coast')).toBeOnTheScreen();
  expect(screen.getByText('A strong earthquake struck the coast on Thursday.')).toBeOnTheScreen();
  expect(screen.getByText('Confirmed by 3 outlets')).toBeOnTheScreen();
});

test('opens the lead article and the other outlets', async () => {
  await render(<StoryScreen story={story} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);

  await fireEvent.press(screen.getByRole('link', { name: 'Read on BBC World' }));
  await fireEvent.press(screen.getByRole('link', { name: 'NPR World' }));

  expect(openURL).toHaveBeenNthCalledWith(1, 'https://www.bbc.co.uk/news/1');
  expect(openURL).toHaveBeenNthCalledWith(2, 'https://www.npr.org/1');
});

test('copies the article link and opens Ground News', async () => {
  await render(<StoryScreen story={story} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);

  await fireEvent.press(screen.getByRole('link', { name: 'Compare on Ground News' }));

  expect(Clipboard.setStringAsync).toHaveBeenCalledWith('https://www.bbc.co.uk/news/1');
  expect(openURL).toHaveBeenCalledWith('https://ground.news/');
  expect(await screen.findByText(/link is copied/)).toBeOnTheScreen();
});

test('hides the snippet and outlets sections when there are none', async () => {
  await render(<StoryScreen story={{ ...story, summary: '', alsoReportedBy: [], confirmedBy: 1 }} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);

  expect(screen.queryByText('Also reported by')).toBeNull();
  expect(screen.queryByText(/Confirmed by/)).toBeNull();
});

test('goes back', async () => {
  const onBack = jest.fn();
  await render(<StoryScreen story={story} onBack={onBack} saved={false} onToggleSave={jest.fn()} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Back' }));

  expect(onBack).toHaveBeenCalled();
});

test('shows the feed picture when there is one', async () => {
  await render(<StoryScreen story={{ ...story, imageUrl: 'https://img.example/a.jpg' }} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);
  expect(screen.getByTestId('story-picture')).toHaveProp('source', { uri: 'https://img.example/a.jpg' });
});

test('has no picture when the feed gave none', async () => {
  await render(<StoryScreen story={story} onBack={jest.fn()} saved={false} onToggleSave={jest.fn()} />);
  expect(screen.queryByTestId('story-picture')).toBeNull();
});

test('saves and unsaves the story', async () => {
  const onToggleSave = jest.fn();
  const { rerender } = await render(<StoryScreen story={story} onBack={jest.fn()} saved={false} onToggleSave={onToggleSave} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Save for later' }));
  expect(onToggleSave).toHaveBeenCalledTimes(1);

  await rerender(<StoryScreen story={story} onBack={jest.fn()} saved onToggleSave={onToggleSave} />);
  expect(screen.getByRole('button', { name: 'Remove from saved' })).toBeOnTheScreen();
});
