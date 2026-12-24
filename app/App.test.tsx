import { fireEvent, render, screen } from '@testing-library/react-native';

import App from './App';
import { ApiError } from './src/api';
import * as settings from './src/settings';

jest.mock('./src/settings', () => ({
  ...jest.requireActual('./src/settings'),
  loadSettings: jest.fn(),
  saveSettings: jest.fn(async () => {}),
  clearSettings: jest.fn(async () => {}),
  loadTopics: jest.fn(async () => []),
  saveTopics: jest.fn(async () => {}),
}));

const mockGetDigest = jest.fn();
jest.mock('./src/api', () => ({
  ...jest.requireActual('./src/api'),
  createClient: () => ({
    getDigest: mockGetDigest,
    getStory: jest.fn(),
    getTopics: async () => [
      { name: 'tech', stories: 1 },
      { name: 'world', stories: 1 },
    ],
  }),
}));

beforeEach(() => {
  mockGetDigest.mockReset();
});

const loadSettings = settings.loadSettings as jest.Mock;

test('asks to connect when nothing is saved', async () => {
  loadSettings.mockResolvedValue(null);
  await render(<App />);
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});

test('shows Today for the saved server, and disconnecting goes back to connect', async () => {
  loadSettings.mockResolvedValue({ serverUrl: 'https://h.example.com', token: 'wrong' });
  mockGetDigest.mockRejectedValue(new ApiError('unauthorized', 'unauthorized', 401));
  await render(<App />);

  expect(await screen.findByText(/token is wrong/)).toBeOnTheScreen();
  await fireEvent.press(screen.getByRole('button', { name: 'Disconnect' }));

  expect(settings.clearSettings).toHaveBeenCalled();
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});

test('opens a story from Today and goes back', async () => {
  loadSettings.mockResolvedValue({ serverUrl: 'https://h.example.com', token: 't' });
  mockGetDigest.mockResolvedValue({
    updatedAt: '2026-12-24T11:00:00Z',
    failedFeeds: [],
    stories: [
      {
        id: 'a',
        title: 'Quake hits coast',
        url: 'https://www.bbc.co.uk/news/1',
        source: 'BBC World',
        category: 'world',
        publishedAt: null,
        summary: 'A strong earthquake struck.',
        alsoReportedBy: [],
        confirmedBy: 1,
      },
    ],
  });
  await render(<App />);

  await fireEvent.press(await screen.findByText('Quake hits coast'));
  expect(await screen.findByText('A strong earthquake struck.')).toBeOnTheScreen();

  await fireEvent.press(screen.getByRole('button', { name: 'Back' }));
  expect(await screen.findByText('Today')).toBeOnTheScreen();
});

test('turning a topic off saves the choice and narrows Today', async () => {
  loadSettings.mockResolvedValue({ serverUrl: 'https://h.example.com', token: 't' });
  mockGetDigest.mockResolvedValue({ updatedAt: '2026-12-24T11:00:00Z', failedFeeds: [], stories: [] });
  await render(<App />);

  await fireEvent.press(await screen.findByRole('button', { name: 'Topics' }));
  await fireEvent(await screen.findByRole('switch', { name: 'Tech' }), 'valueChange', false);
  await fireEvent.press(screen.getByRole('button', { name: 'Done' }));

  expect(settings.saveTopics).toHaveBeenCalledWith(['world']);
  expect(await screen.findByText('Today')).toBeOnTheScreen();
  expect(mockGetDigest).toHaveBeenLastCalledWith(['world']);
});
